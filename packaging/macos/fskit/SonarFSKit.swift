import ExtensionFoundation
import Foundation
@preconcurrency import FSKit

@main
struct SonarFSKitExtension: UnaryFileSystemExtension {
    private static let shared = SonarFSKitFileSystem()
    var fileSystem: FSUnaryFileSystem & FSUnaryFileSystemOperations { Self.shared }
}

private let sonarContainerUUID = UUID(uuidString: "6F4B1D5A-3C9E-4D8A-A6B7-2E1F0D9C8B7A")!

struct SonarMountConfig: Decodable {
    let token: String
    let name: String
    let socket: String?
    let writable: Bool
}

final class SonarFSKitFileSystem: FSUnaryFileSystem, FSUnaryFileSystemOperations, @unchecked Sendable {
    private let lock = NSLock()
    private var volumes: [String: SonarFSKitVolume] = [:]

    func probeResource(resource: FSResource, replyHandler: @escaping (FSProbeResult?, (any Error)?) -> Void) {
        guard let pathResource = resource as? FSPathURLResource else {
            replyHandler(.notRecognized, nil)
            return
        }
        let url = pathResource.url
        guard url.isFileURL,
              url.path.hasPrefix("/"),
              url.lastPathComponent.hasPrefix("sm-") || url.lastPathComponent.hasPrefix("sonar-mount-") else {
            replyHandler(.notRecognized, nil)
            return
        }
        let containerID = FSContainerIdentifier(uuid: sonarContainerUUID)
        replyHandler(FSProbeResult.usable(name: "Sonar Mount", containerID: containerID), nil)
    }

    func loadResource(resource: FSResource, options: FSTaskOptions, replyHandler: @escaping (FSVolume?, (any Error)?) -> Void) {
        guard let pathResource = resource as? FSPathURLResource else {
            replyHandler(nil, POSIXError(.EINVAL))
            return
        }
        let resourceURL = pathResource.url
        let key = resourceURL.path
        let startedAccess = resourceURL.startAccessingSecurityScopedResource()
        do {
            let configData = try Data(contentsOf: resourceURL.appendingPathComponent("mount.json"))
            let config = try JSONDecoder().decode(SonarMountConfig.self, from: configData)
            guard !config.token.isEmpty else {
                throw POSIXError(.EACCES)
            }
            let socketPath = config.socket.flatMap { $0.isEmpty ? nil : $0 }
                ?? resourceURL.appendingPathComponent("ipc.sock").path
            let client = try SonarIPCClient(socketPath: socketPath, token: config.token)
            let volumeName = config.name.isEmpty ? "Sonar Mount" : config.name
            let volume = SonarFSKitVolume(
                client: client,
                name: volumeName,
                writable: config.writable,
                securityScopedURL: startedAccess ? resourceURL : nil
            )
            lock.lock()
            if volumes[key] != nil {
                lock.unlock()
                client.close()
                if startedAccess {
                    resourceURL.stopAccessingSecurityScopedResource()
                }
                replyHandler(nil, POSIXError(.EBUSY))
                return
            }
            volumes[key] = volume
            lock.unlock()
            containerStatus = .ready
            replyHandler(volume, nil)
        } catch {
            if startedAccess {
                resourceURL.stopAccessingSecurityScopedResource()
            }
            replyHandler(nil, sonarPosixError(error))
        }
    }

    func unloadResource(resource: FSResource, options: FSTaskOptions, replyHandler: @escaping ((any Error)?) -> Void) {
        var volume: SonarFSKitVolume?
        if let pathResource = resource as? FSPathURLResource {
            lock.lock()
            volume = volumes.removeValue(forKey: pathResource.url.path)
            lock.unlock()
        }
        volume?.shutdown()
        replyHandler(nil)
    }
}

struct SonarEntry {
    let name: String
    let isDir: Bool
    let size: Int64
    let modTime: Int64
    let modTimeNsec: Int64
}

final class SonarIPCClient: @unchecked Sendable {
    private var fd: Int32
    private let token: String
    private let lock = NSLock()

    init(socketPath: String, token: String) throws {
        let sock = socket(AF_UNIX, SOCK_STREAM, 0)
        guard sock >= 0 else { throw POSIXError(.EMFILE) }
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let pathBytes = Array(socketPath.utf8)
        let maxLen = MemoryLayout.size(ofValue: addr.sun_path) - 1
        guard pathBytes.count > 0 && pathBytes.count <= maxLen else {
            Darwin.close(sock)
            throw POSIXError(.ENAMETOOLONG)
        }
        withUnsafeMutableBytes(of: &addr.sun_path) { raw in
            raw.initializeMemory(as: UInt8.self, repeating: 0)
            raw.copyBytes(from: pathBytes)
        }
        let len = socklen_t(MemoryLayout<sockaddr_un>.size)
        let rc = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(sock, $0, len)
            }
        }
        guard rc == 0 else {
            let err = errno
            Darwin.close(sock)
            throw POSIXError(POSIXErrorCode(rawValue: err) ?? .EIO)
        }
        self.fd = sock
        self.token = token
    }

    deinit { close() }

    func close() {
        lock.lock()
        if fd >= 0 {
            _ = Darwin.close(fd)
            fd = -1
        }
        lock.unlock()
    }

    func request(_ fields: [String: Any]) throws -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        guard fd >= 0 else { throw POSIXError(.EBADF) }
        var payload = fields
        payload["token"] = token
        var data = try JSONSerialization.data(withJSONObject: payload)
        data.append(0x0A)
        var sent = 0
        try data.withUnsafeBytes { raw in
            while sent < raw.count {
                let n = Darwin.write(fd, raw.baseAddress!.advanced(by: sent), raw.count - sent)
                if n < 0 {
                    if errno == EINTR { continue }
                    throw POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
                }
                sent += n
            }
        }
        var buffer = Data()
        var byte: UInt8 = 0
        while true {
            let n = Darwin.read(fd, &byte, 1)
            if n < 0 {
                if errno == EINTR { continue }
                throw POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
            }
            if n == 0 { throw POSIXError(.ECONNRESET) }
            if byte == 0x0A { break }
            buffer.append(byte)
            if buffer.count > 32 * 1024 * 1024 { throw POSIXError(.E2BIG) }
        }
        guard let object = try JSONSerialization.jsonObject(with: buffer) as? [String: Any] else {
            throw POSIXError(.EIO)
        }
        if let ok = object["ok"] as? Bool, ok {
            return object
        }
        let code = (object["errno"] as? Int) ?? Int(EIO)
        throw POSIXError(POSIXErrorCode(rawValue: Int32(code)) ?? .EIO)
    }

    func stat(_ path: String) throws -> SonarEntry {
        let resp = try request(["op": "stat", "path": path])
        guard let raw = resp["entry"] as? [String: Any], let entry = parseEntry(raw) else {
            throw POSIXError(.EIO)
        }
        return entry
    }

    func statHandle(handle: UInt64) throws -> SonarEntry {
        let resp = try request(["op": "statHandle", "handle": handle])
        guard let raw = resp["entry"] as? [String: Any], let entry = parseEntry(raw) else {
            throw POSIXError(.EIO)
        }
        return entry
    }

    func list(_ path: String) throws -> [SonarEntry] {
        let resp = try request(["op": "list", "path": path])
        let rawEntries = resp["entries"] as? [[String: Any]] ?? []
        return rawEntries.compactMap(parseEntry)
    }

    func read(path: String, offset: Int64, length: Int) throws -> Data {
        let resp = try request(["op": "read", "path": path, "offset": offset, "length": length])
        guard let encoded = resp["data"] as? String, let data = Data(base64Encoded: encoded) else {
            return Data()
        }
        return data
    }

    func openWrite(path: String, create: Bool, exclusive: Bool, truncate: Bool) throws -> UInt64 {
        let resp = try request([
            "op": "openWrite", "path": path, "create": create,
            "exclusive": exclusive, "truncate": truncate,
        ])
        guard let handle = resp["handle"] as? NSNumber else { throw POSIXError(.EIO) }
        return handle.uint64Value
    }

    func write(handle: UInt64, offset: Int64, data: Data) throws -> Int {
        let resp = try request([
            "op": "write", "handle": handle, "offset": offset,
            "data": data.base64EncodedString(),
        ])
        return (resp["count"] as? Int) ?? data.count
    }

    func readHandle(handle: UInt64, offset: Int64, length: Int) throws -> Data {
        let resp = try request([
            "op": "readHandle", "handle": handle, "offset": offset, "length": length,
        ])
        guard let encoded = resp["data"] as? String, let data = Data(base64Encoded: encoded) else {
            return Data()
        }
        return data
    }

    func truncate(handle: UInt64, size: Int64) throws {
        _ = try request(["op": "truncate", "handle": handle, "size": size])
    }

    func truncatePath(_ path: String, size: Int64) throws {
        _ = try request(["op": "truncatePath", "path": path, "size": size])
    }

    func flush(handle: UInt64) throws {
        _ = try request(["op": "flush", "handle": handle])
    }

    func closeHandle(handle: UInt64) throws {
        _ = try request(["op": "close", "handle": handle])
    }

    func discardHandle(handle: UInt64) {
        _ = try? request(["op": "discard", "handle": handle])
    }

    func mkdir(_ path: String) throws {
        _ = try request(["op": "mkdir", "path": path])
    }

    func remove(_ path: String) throws {
        _ = try request(["op": "remove", "path": path])
    }

    func rename(_ oldPath: String, _ newPath: String) throws {
        _ = try request(["op": "rename", "path": oldPath, "newPath": newPath])
    }

    func flushAll() throws {
        _ = try request(["op": "flushAll"])
    }

    private func parseEntry(_ raw: [String: Any]) -> SonarEntry? {
        guard let name = raw["name"] as? String else { return nil }
        let isDir = (raw["isDir"] as? Bool) ?? false
        let size = (raw["size"] as? NSNumber)?.int64Value ?? 0
        let modTime = (raw["modTime"] as? NSNumber)?.int64Value ?? 0
        let modNsec = (raw["modTimeNsec"] as? NSNumber)?.int64Value ?? 0
        return SonarEntry(name: name, isDir: isDir, size: size, modTime: modTime, modTimeNsec: modNsec)
    }
}

final class SonarItem: FSItem, @unchecked Sendable {
    let virtualPath: String
    let name: String
    let itemType: FSItem.ItemType
    let identifier: FSItem.Identifier
    let parentIdentifier: FSItem.Identifier

    init(path: String, name: String, isDir: Bool, identifier: FSItem.Identifier, parentIdentifier: FSItem.Identifier) {
        self.virtualPath = path
        self.name = name
        self.itemType = isDir ? .directory : .file
        self.identifier = identifier
        self.parentIdentifier = parentIdentifier
        super.init()
    }
}

func sonarPathIdentifier(_ path: String) -> FSItem.Identifier {
    if path == "/" { return .rootDirectory }
    var hash: UInt64 = 1469598103934665603
    for byte in path.utf8 {
        hash ^= UInt64(byte)
        hash = hash &* 1099511628211
    }
    if hash < 2 { hash += 3 }
    return FSItem.Identifier(rawValue: hash) ?? .invalid
}

func sonarJoin(_ parent: String, _ name: String) -> String {
    if parent == "/" { return "/" + name }
    return parent + "/" + name
}

func sonarPosixError(_ error: Error) -> POSIXError {
    if let err = error as? POSIXError { return err }
    let ns = error as NSError
    return POSIXError(POSIXErrorCode(rawValue: Int32(ns.code)) ?? .EIO)
}

final class SonarFSKitVolume: FSVolume, @unchecked Sendable {
    let client: SonarIPCClient
    let writable: Bool
    private let securityScopedURL: URL?
    private let lock = NSLock()
    private var items: [String: SonarItem] = [:]
    private var writeHandles: [String: UInt64] = [:]
    private let rootItem: SonarItem

    init(client: SonarIPCClient, name: String, writable: Bool, securityScopedURL: URL?) {
        self.client = client
        self.writable = writable
        self.securityScopedURL = securityScopedURL
        self.rootItem = SonarItem(path: "/", name: "/", isDir: true, identifier: .rootDirectory, parentIdentifier: .parentOfRoot)
        super.init(volumeID: FSVolume.Identifier(uuid: UUID()), volumeName: FSFileName(string: name))
        items["/"] = rootItem
    }

    func shutdown() {
        lock.lock()
        let handles = Array(writeHandles.values)
        writeHandles.removeAll()
        lock.unlock()
        for handle in handles {
            try? client.closeHandle(handle: handle)
        }
        client.close()
        securityScopedURL?.stopAccessingSecurityScopedResource()
    }

    private func item(forPath path: String) -> SonarItem? {
        lock.lock()
        defer { lock.unlock() }
        return items[path]
    }

    private func itemFromEntry(path: String, entry: SonarEntry, parentPath: String) -> SonarItem {
        let parentID = parentPath == "/" ? FSItem.Identifier.rootDirectory : sonarPathIdentifier(parentPath)
        lock.lock()
        defer { lock.unlock() }
        if let existing = items[path] {
            if existing.itemType != (entry.isDir ? .directory : .file) {
                let replacement = SonarItem(path: path, name: entry.name, isDir: entry.isDir, identifier: sonarPathIdentifier(path), parentIdentifier: parentID)
                items[path] = replacement
                return replacement
            }
            return existing
        }
        let created = SonarItem(path: path, name: entry.name, isDir: entry.isDir, identifier: sonarPathIdentifier(path), parentIdentifier: parentID)
        items[path] = created
        return created
    }

    private func writeHandle(forPath path: String) -> UInt64? {
        lock.lock()
        defer { lock.unlock() }
        return writeHandles[path]
    }

    private func ensureWriteHandle(for item: SonarItem) throws -> UInt64 {
        if let handle = writeHandle(forPath: item.virtualPath) { return handle }
        let handle = try client.openWrite(path: item.virtualPath, create: false, exclusive: false, truncate: false)
        lock.lock()
        writeHandles[item.virtualPath] = handle
        lock.unlock()
        return handle
    }

    private func closeWriteHandle(forPath path: String) throws {
        guard let handle = writeHandle(forPath: path) else { return }
        do {
            try client.closeHandle(handle: handle)
            lock.lock()
            writeHandles.removeValue(forKey: path)
            lock.unlock()
        } catch {
            throw error
        }
    }

    private func discardWriteHandle(forPath path: String) {
        guard let handle = writeHandle(forPath: path) else { return }
        client.discardHandle(handle: handle)
        lock.lock()
        writeHandles.removeValue(forKey: path)
        lock.unlock()
    }

    private func attrs(for item: SonarItem, entry: SonarEntry) -> FSItem.Attributes {
        let attributes = FSItem.Attributes()
        attributes.uid = getuid()
        attributes.gid = getgid()
        attributes.mode = entry.isDir ? (writable ? 0o755 : 0o555) : (writable ? 0o644 : 0o444)
        attributes.type = entry.isDir ? .directory : .file
        attributes.linkCount = entry.isDir ? 2 : 1
        attributes.flags = 0
        attributes.size = UInt64(max(0, entry.size))
        attributes.allocSize = UInt64(max(0, entry.size))
        attributes.fileID = item.identifier
        attributes.parentID = item.parentIdentifier
        let ts = timespec(tv_sec: Int(entry.modTime), tv_nsec: Int(entry.modTimeNsec))
        attributes.modifyTime = ts
        attributes.accessTime = ts
        attributes.changeTime = ts
        attributes.birthTime = ts
        attributes.addedTime = ts
        attributes.backupTime = ts
        return attributes
    }
}

extension SonarFSKitVolume: FSVolume.Operations {
    func activate(options: FSTaskOptions, replyHandler: @escaping (FSItem?, (any Error)?) -> Void) {
        replyHandler(rootItem, nil)
    }

    func deactivate(options: FSDeactivateOptions, replyHandler: @escaping ((any Error)?) -> Void) {
        replyHandler(nil)
    }

    func mount(options: FSTaskOptions, replyHandler: @escaping (Error?) -> Void) {
        replyHandler(nil)
    }

    func unmount(replyHandler: @escaping () -> Void) {
        try? closeAllWrites()
        replyHandler()
    }

    private func closeAllWrites() throws {
        lock.lock()
        let paths = Array(writeHandles.keys)
        lock.unlock()
        var firstError: Error?
        for path in paths {
            do {
                try closeWriteHandle(forPath: path)
            } catch {
                if firstError == nil {
                    firstError = error
                }
            }
        }
        if let firstError {
            throw firstError
        }
    }

    func synchronize(flags: FSSyncFlags, replyHandler: @escaping ((any Error)?) -> Void) {
        do {
            try client.flushAll()
            replyHandler(nil)
        } catch {
            replyHandler(sonarPosixError(error))
        }
    }

    var volumeStatistics: FSStatFSResult {
        let result = FSStatFSResult(fileSystemTypeName: "sonarmount")
        result.blockSize = 4096
        result.ioSize = 4096
        result.totalBlocks = 1 << 20
        result.availableBlocks = 1 << 20
        result.freeBlocks = 1 << 20
        result.usedBlocks = 0
        result.totalFiles = 1 << 20
        result.freeFiles = 1 << 20
        result.fileSystemSubType = 0
        return result
    }

    var supportedVolumeCapabilities: FSVolume.SupportedCapabilities {
        let caps = FSVolume.SupportedCapabilities()
        caps.supportsSymbolicLinks = false
        caps.supportsHardLinks = false
        caps.supportsHiddenFiles = true
        caps.supportsPersistentObjectIDs = true
        caps.supportsFastStatFS = true
        caps.caseFormat = .sensitive
        return caps
    }

    func lookupItem(named name: FSFileName, inDirectory directory: FSItem, replyHandler: @escaping (FSItem?, FSFileName?, (any Error)?) -> Void) {
        guard let parent = directory as? SonarItem, let childName = name.string, !childName.isEmpty, childName != ".", childName != ".." else {
            replyHandler(nil, nil, POSIXError(.EINVAL))
            return
        }
        let childPath = sonarJoin(parent.virtualPath, childName)
        do {
            let entry = try client.stat(childPath)
            let child = itemFromEntry(path: childPath, entry: entry, parentPath: parent.virtualPath)
            replyHandler(child, FSFileName(string: childName), nil)
        } catch {
            replyHandler(nil, nil, sonarPosixError(error))
        }
    }

    func reclaimItem(_ item: FSItem, replyHandler: @escaping (Error?) -> Void) {
        if let sonarItem = item as? SonarItem {
            discardWriteHandle(forPath: sonarItem.virtualPath)
            lock.lock()
            items.removeValue(forKey: sonarItem.virtualPath)
            lock.unlock()
        }
        replyHandler(nil)
    }

    func getAttributes(_ desiredAttributes: FSItem.GetAttributesRequest, of item: FSItem, replyHandler: @escaping (FSItem.Attributes?, (any Error)?) -> Void) {
        guard let sonarItem = item as? SonarItem else {
            replyHandler(nil, POSIXError(.EINVAL))
            return
        }
        do {
            let entry: SonarEntry
            if let handle = writeHandle(forPath: sonarItem.virtualPath) {
                entry = try client.statHandle(handle: handle)
            } else {
                entry = try client.stat(sonarItem.virtualPath)
            }
            replyHandler(attrs(for: sonarItem, entry: entry), nil)
        } catch {
            replyHandler(nil, sonarPosixError(error))
        }
    }

    func setAttributes(_ newAttributes: FSItem.SetAttributesRequest, on item: FSItem, replyHandler: @escaping (FSItem.Attributes?, (any Error)?) -> Void) {
        guard let sonarItem = item as? SonarItem else {
            replyHandler(nil, POSIXError(.EINVAL))
            return
        }
        if newAttributes.isValid(.size) && !writable {
            replyHandler(nil, POSIXError(.EROFS))
            return
        }
        do {
            if newAttributes.isValid(.size) {
                if let handle = writeHandle(forPath: sonarItem.virtualPath) {
                    try client.truncate(handle: handle, size: Int64(newAttributes.size))
                } else {
                    try client.truncatePath(sonarItem.virtualPath, size: Int64(newAttributes.size))
                }
            }
            let entry: SonarEntry
            if let handle = writeHandle(forPath: sonarItem.virtualPath) {
                entry = try client.statHandle(handle: handle)
            } else {
                entry = try client.stat(sonarItem.virtualPath)
            }
            replyHandler(attrs(for: sonarItem, entry: entry), nil)
        } catch {
            replyHandler(nil, sonarPosixError(error))
        }
    }

    func createItem(named name: FSFileName, type: FSItem.ItemType, inDirectory directory: FSItem, attributes: FSItem.SetAttributesRequest, replyHandler: @escaping (FSItem?, FSFileName?, (any Error)?) -> Void) {
        guard writable else {
            replyHandler(nil, nil, POSIXError(.EROFS))
            return
        }
        guard let parent = directory as? SonarItem, let childName = name.string, !childName.isEmpty else {
            replyHandler(nil, nil, POSIXError(.EINVAL))
            return
        }
        let childPath = sonarJoin(parent.virtualPath, childName)
        do {
            switch type {
            case .directory:
                try client.mkdir(childPath)
            case .file:
                let handle = try client.openWrite(path: childPath, create: true, exclusive: true, truncate: true)
                try client.closeHandle(handle: handle)
            default:
                replyHandler(nil, nil, POSIXError(.ENOTSUP))
                return
            }
            let entry = try client.stat(childPath)
            let child = itemFromEntry(path: childPath, entry: entry, parentPath: parent.virtualPath)
            replyHandler(child, FSFileName(string: childName), nil)
        } catch {
            replyHandler(nil, nil, sonarPosixError(error))
        }
    }

    func createSymbolicLink(named name: FSFileName, inDirectory directory: FSItem, attributes: FSItem.SetAttributesRequest, linkContents: FSFileName, replyHandler: @escaping (FSItem?, FSFileName?, (any Error)?) -> Void) {
        replyHandler(nil, nil, POSIXError(.ENOTSUP))
    }

    func createLink(to item: FSItem, named name: FSFileName, inDirectory directory: FSItem, replyHandler: @escaping (FSFileName?, (any Error)?) -> Void) {
        replyHandler(nil, POSIXError(.ENOTSUP))
    }

    func removeItem(_ item: FSItem, named name: FSFileName, fromDirectory directory: FSItem, replyHandler: @escaping ((any Error)?) -> Void) {
        guard writable else {
            replyHandler(POSIXError(.EROFS))
            return
        }
        guard let sonarItem = item as? SonarItem else {
            replyHandler(POSIXError(.EINVAL))
            return
        }
        do {
            try closeWriteHandle(forPath: sonarItem.virtualPath)
            try client.remove(sonarItem.virtualPath)
            lock.lock()
            items.removeValue(forKey: sonarItem.virtualPath)
            lock.unlock()
            replyHandler(nil)
        } catch {
            replyHandler(sonarPosixError(error))
        }
    }

    func renameItem(_ item: FSItem, inDirectory sourceDirectory: FSItem, named sourceName: FSFileName, to destinationName: FSFileName, inDirectory destinationDirectory: FSItem, overItem: FSItem?, replyHandler: @escaping (FSFileName?, (any Error)?) -> Void) {
        guard writable else {
            replyHandler(nil, POSIXError(.EROFS))
            return
        }
        guard let sourceItem = item as? SonarItem,
              let sourceParent = sourceDirectory as? SonarItem,
              let destinationParent = destinationDirectory as? SonarItem,
              let newName = destinationName.string, !newName.isEmpty else {
            replyHandler(nil, POSIXError(.EINVAL))
            return
        }
        _ = sourceName
        let oldPath = sonarItemPath(item: sourceItem, parent: sourceParent)
        let newPath = sonarJoin(destinationParent.virtualPath, newName)
        do {
            try closeWriteHandle(forPath: oldPath)
            if let over = overItem as? SonarItem {
                discardWriteHandle(forPath: over.virtualPath)
            }
            try client.rename(oldPath, newPath)
            lock.lock()
            if let existing = items.removeValue(forKey: oldPath) {
                items[newPath] = SonarItem(path: newPath, name: newName, isDir: existing.itemType == .directory, identifier: sonarPathIdentifier(newPath), parentIdentifier: destinationParent.virtualPath == "/" ? .rootDirectory : sonarPathIdentifier(destinationParent.virtualPath))
            }
            lock.unlock()
            replyHandler(FSFileName(string: newName), nil)
        } catch {
            replyHandler(nil, sonarPosixError(error))
        }
    }

    private func sonarItemPath(item: SonarItem, parent: SonarItem) -> String {
        if item.virtualPath.hasPrefix(parent.virtualPath) { return item.virtualPath }
        return sonarJoin(parent.virtualPath, item.name)
    }

    func enumerateDirectory(_ directory: FSItem, startingAt cookie: FSDirectoryCookie, verifier: FSDirectoryVerifier, attributes: FSItem.GetAttributesRequest?, packer: FSDirectoryEntryPacker, replyHandler: @escaping (FSDirectoryVerifier, (any Error)?) -> Void) {
        guard let parent = directory as? SonarItem else {
            replyHandler(verifier, POSIXError(.EINVAL))
            return
        }
        do {
            let entries = try client.list(parent.virtualPath)
            let start = Int(cookie.rawValue)
            var index = start
            while index < entries.count {
                let entry = entries[index]
                let childPath = sonarJoin(parent.virtualPath, entry.name)
                let child = itemFromEntry(path: childPath, entry: entry, parentPath: parent.virtualPath)
                let nextCookie = FSDirectoryCookie(UInt64(index + 1))
                let packed = packer.packEntry(
                    name: FSFileName(string: entry.name),
                    itemType: entry.isDir ? .directory : .file,
                    itemID: child.identifier,
                    nextCookie: nextCookie,
                    attributes: attrs(for: child, entry: entry)
                )
                if !packed { break }
                index += 1
            }
            replyHandler(verifier, nil)
        } catch {
            replyHandler(verifier, sonarPosixError(error))
        }
    }

    func readSymbolicLink(_ item: FSItem, replyHandler: @escaping (FSFileName?, (any Error)?) -> Void) {
        replyHandler(nil, POSIXError(.ENOTSUP))
    }
}

extension SonarFSKitVolume: FSVolume.PathConfOperations {
    var maximumLinkCount: Int { 1 }
    var maximumNameLength: Int { 255 }
    var restrictsOwnershipChanges: Bool { true }
    var truncatesLongNames: Bool { false }
    var maximumFileSizeInBits: Int { 64 }
    var maximumXattrSizeInBits: Int { 0 }
}

extension SonarFSKitVolume: FSVolume.ReadWriteOperations {
    func read(from item: FSItem, at offset: off_t, length: Int, into buffer: FSMutableFileDataBuffer, replyHandler: @escaping (Int, (any Error)?) -> Void) {
        guard let sonarItem = item as? SonarItem else {
            replyHandler(0, POSIXError(.EINVAL))
            return
        }
        do {
            let data: Data
            if let handle = writeHandle(forPath: sonarItem.virtualPath) {
                data = try client.readHandle(handle: handle, offset: Int64(offset), length: length)
            } else {
                data = try client.read(path: sonarItem.virtualPath, offset: Int64(offset), length: length)
            }
            let count = min(data.count, length)
            buffer.withUnsafeMutableBytes { raw in
                if count > 0, let base = raw.baseAddress {
                    data.copyBytes(to: base.assumingMemoryBound(to: UInt8.self), count: count)
                }
            }
            replyHandler(count, nil)
        } catch {
            replyHandler(0, sonarPosixError(error))
        }
    }

    func write(contents: Data, to item: FSItem, at offset: off_t, replyHandler: @escaping (Int, (any Error)?) -> Void) {
        guard writable else {
            replyHandler(0, POSIXError(.EROFS))
            return
        }
        guard let sonarItem = item as? SonarItem else {
            replyHandler(0, POSIXError(.EINVAL))
            return
        }
        do {
            let handle = try ensureWriteHandle(for: sonarItem)
            let written = try client.write(handle: handle, offset: Int64(offset), data: contents)
            replyHandler(written, nil)
        } catch {
            replyHandler(0, sonarPosixError(error))
        }
    }
}

extension SonarFSKitVolume: FSVolume.OpenCloseOperations {
    func openItem(_ item: FSItem, modes: FSVolume.OpenModes, replyHandler: @escaping ((any Error)?) -> Void) {
        guard let sonarItem = item as? SonarItem else {
            replyHandler(POSIXError(.EINVAL))
            return
        }
        if modes.contains(.write) {
            guard writable else {
                replyHandler(POSIXError(.EROFS))
                return
            }
            do {
                _ = try ensureWriteHandle(for: sonarItem)
                replyHandler(nil)
            } catch {
                replyHandler(sonarPosixError(error))
            }
            return
        }
        replyHandler(nil)
    }

    func closeItem(_ item: FSItem, modes: FSVolume.OpenModes, replyHandler: @escaping ((any Error)?) -> Void) {
        guard let sonarItem = item as? SonarItem else {
            replyHandler(POSIXError(.EINVAL))
            return
        }
        do {
            try closeWriteHandle(forPath: sonarItem.virtualPath)
            replyHandler(nil)
        } catch {
            replyHandler(sonarPosixError(error))
        }
    }
}

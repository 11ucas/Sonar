import Foundation
import UniformTypeIdentifiers
import UIKit
import SonarCore

struct FolderRecord: Codable {
    var id: String
    var name: String
    var isBuiltIn: Bool
    var bookmark: Data?
    var shared: Bool
    var version: Int64
}

struct FolderItem: Identifiable, Equatable {
    let id: String
    let name: String
    let location: String
    let allowed: Bool
    let shared: Bool
    let isBuiltIn: Bool
}

private let foldersDefaultsKey = "sonar.folders.v1"
private let isoFormatter: ISO8601DateFormatter = {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime]
    return formatter
}()

private func validComponent(_ name: String) -> Bool {
    !name.isEmpty && name != "." && name != ".." && !name.contains("/") && !name.contains("\\") && !name.contains("\0")
}

private func documentError(_ message: String, code: Int = 1) -> NSError {
    NSError(domain: "SonarDocuments", code: code, userInfo: [NSLocalizedDescriptionKey: message])
}

final class DocumentsBridge: NSObject, MobileSharedDocumentsProtocol {
    private let defaults: UserDefaults
    private let lock = NSRecursiveLock()
    private let builtInURL: URL
    private var records: [FolderRecord] = []
    private var externalURLs: [String: URL] = [:]
    private var scopedIDs: Set<String> = []
    private var savingPaths: Set<String> = []

    init(defaults: UserDefaults = .standard, builtInURL: URL? = nil) {
        self.defaults = defaults
        if let builtInURL {
            self.builtInURL = builtInURL
        } else {
            let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first
                ?? URL(fileURLWithPath: NSTemporaryDirectory()).appendingPathComponent("Documents")
            self.builtInURL = docs
        }
        super.init()
        try? FileManager.default.createDirectory(at: self.builtInURL, withIntermediateDirectories: true)
        load()
    }

    deinit {
        for id in scopedIDs {
            if let url = externalURLs[id] {
                url.stopAccessingSecurityScopedResource()
            }
        }
    }

    private func load() {
        lock.lock()
        defer { lock.unlock() }
        if let data = defaults.data(forKey: foldersDefaultsKey),
           let decoded = try? JSONDecoder().decode([FolderRecord].self, from: data) {
            records = decoded
        } else {
            records = [FolderRecord(id: "built-in", name: "Sonar", isBuiltIn: true, bookmark: nil, shared: false, version: 1)]
        }
        if !records.contains(where: { $0.isBuiltIn }) {
            records.insert(FolderRecord(id: "built-in", name: "Sonar", isBuiltIn: true, bookmark: nil, shared: false, version: 1), at: 0)
        }
        for index in records.indices where !records[index].isBuiltIn {
            let record = records[index]
            guard let bookmark = record.bookmark else { continue }
            var stale = false
            guard let url = try? URL(resolvingBookmarkData: bookmark, options: .withoutUI, relativeTo: nil, bookmarkDataIsStale: &stale),
                  FileManager.default.fileExists(atPath: url.path) else {
                continue
            }
            let accessed = url.startAccessingSecurityScopedResource()
            if accessed { scopedIDs.insert(record.id) }
            externalURLs[record.id] = url
            if stale, let refreshed = try? url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) {
                records[index].bookmark = refreshed
            }
        }
        persistLocked()
    }

    private func persistLocked() {
        if let data = try? JSONEncoder().encode(records) {
            defaults.set(data, forKey: foldersDefaultsKey)
        }
    }

    private func allowedLocked(_ record: FolderRecord) -> Bool {
        if record.isBuiltIn {
            return (try? FileManager.default.createDirectory(at: builtInURL, withIntermediateDirectories: true)) != nil || FileManager.default.fileExists(atPath: builtInURL.path)
        }
        guard let url = externalURLs[record.id] else { return false }
        var isDirectory: ObjCBool = false
        return FileManager.default.fileExists(atPath: url.path, isDirectory: &isDirectory) && isDirectory.boolValue
    }

    private func locationLocked(_ record: FolderRecord) -> String {
        let device = UIDevice.current.userInterfaceIdiom == .pad ? "我的 iPad" : "我的 iPhone"
        if record.isBuiltIn {
            return "\(device) › Sonar"
        }
        guard let url = externalURLs[record.id] else { return "需要重新授权" }
        let path = url.path
        if let range = path.range(of: "/Mobile Documents/com~apple~CloudDocs/") {
            return "iCloud 云盘 › " + path[range.upperBound...]
        }
        if let range = path.range(of: "/Mobile Documents/") {
            let rest = path[range.upperBound...]
            if let slash = rest.firstIndex(of: "/") {
                return "iCloud 云盘 › " + rest[rest.index(after: slash)...]
            }
            return "iCloud 云盘 › " + rest
        }
        return "文件 › " + url.lastPathComponent
    }

    private func folderItemLocked(_ record: FolderRecord) -> FolderItem {
        FolderItem(
            id: record.id,
            name: record.name,
            location: locationLocked(record),
            allowed: allowedLocked(record),
            shared: record.shared,
            isBuiltIn: record.isBuiltIn
        )
    }

    func snapshot() -> [FolderItem] {
        lock.lock()
        defer { lock.unlock() }
        return records.map { folderItemLocked($0) }
    }

    private func baseAlias(_ raw: String) -> String {
        var name = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if name.isEmpty || !validComponent(name) {
            name = "Folder"
        }
        if name.count > 32 {
            name = String(name.prefix(32))
        }
        if name.isEmpty { name = "Folder" }
        return name
    }

    private func uniqueAliasLocked(_ raw: String) -> String {
        let base = baseAlias(raw)
        if records.allSatisfy({ $0.name != base }) {
            return base
        }
        var index = 2
        while true {
            let suffix = " (\(index))"
            let prefix = String(base.prefix(max(1, 32 - suffix.count)))
            let candidate = prefix + suffix
            if records.allSatisfy({ $0.name != candidate }) {
                return candidate
            }
            index += 1
        }
    }

    private func pathsOverlap(_ first: URL, _ second: URL) -> Bool {
        let a = first.standardizedFileURL.resolvingSymlinksInPath().path.lowercased()
        let b = second.standardizedFileURL.resolvingSymlinksInPath().path.lowercased()
        return a == b || a.hasPrefix(b + "/") || b.hasPrefix(a + "/")
    }

    func addFolder(at url: URL) throws -> FolderItem {
        lock.lock()
        defer { lock.unlock() }
        let values = try? url.resourceValues(forKeys: [.isDirectoryKey])
        guard values?.isDirectory == true else {
            throw documentError("请选择文件夹")
        }
        let normalized = url.standardizedFileURL.resolvingSymlinksInPath()
        if normalized.path == builtInURL.standardizedFileURL.resolvingSymlinksInPath().path {
            throw documentError("该目录已经是内置目录")
        }
        if let existing = records.first(where: { record in
            guard let existingURL = externalURLs[record.id] else { return false }
            return existingURL.standardizedFileURL.resolvingSymlinksInPath().path == normalized.path
        }) {
            return folderItemLocked(existing)
        }
        let id = UUID().uuidString
        let accessed = url.startAccessingSecurityScopedResource()
        guard let bookmark = try? url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) else {
            if accessed { url.stopAccessingSecurityScopedResource() }
            throw documentError("需要读写权限才能共享此目录")
        }
        if accessed { scopedIDs.insert(id) }
        externalURLs[id] = url
        let record = FolderRecord(
            id: id,
            name: uniqueAliasLocked(url.lastPathComponent),
            isBuiltIn: false,
            bookmark: bookmark,
            shared: false,
            version: 1
        )
        records.append(record)
        persistLocked()
        return folderItemLocked(record)
    }

    func reauthorizeFolder(id: String, at url: URL) throws -> FolderItem {
        lock.lock()
        defer { lock.unlock() }
        guard let index = records.firstIndex(where: { $0.id == id && !$0.isBuiltIn }) else {
            throw documentError("找不到该目录")
        }
        let values = try? url.resourceValues(forKeys: [.isDirectoryKey])
        guard values?.isDirectory == true else {
            throw documentError("请选择文件夹")
        }
        let accessed = url.startAccessingSecurityScopedResource()
        guard let bookmark = try? url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) else {
            if accessed { url.stopAccessingSecurityScopedResource() }
            throw documentError("需要读写权限才能共享此目录")
        }
        if let previous = externalURLs[id], scopedIDs.contains(id) {
            previous.stopAccessingSecurityScopedResource()
            scopedIDs.remove(id)
        }
        if accessed { scopedIDs.insert(id) }
        externalURLs[id] = url
        records[index].bookmark = bookmark
        records[index].version += 1
        persistLocked()
        return folderItemLocked(records[index])
    }

    func removeFolder(id: String) throws {
        lock.lock()
        defer { lock.unlock() }
        guard let index = records.firstIndex(where: { $0.id == id }) else {
            throw documentError("找不到该目录")
        }
        guard !records[index].isBuiltIn else {
            throw documentError("内置目录不能移除")
        }
        if scopedIDs.contains(id), let url = externalURLs[id] {
            url.stopAccessingSecurityScopedResource()
            scopedIDs.remove(id)
        }
        externalURLs.removeValue(forKey: id)
        records.remove(at: index)
        persistLocked()
    }

    func renameFolder(id: String, newName: String) throws {
        lock.lock()
        defer { lock.unlock() }
        guard let index = records.firstIndex(where: { $0.id == id }) else {
            throw documentError("找不到该目录")
        }
        let current = records[index].name
        let validation = validateFolderAlias(newName, currentName: current)
        if let message = validation.message {
            throw documentError(message)
        }
        let trimmed = validation.trimmed
        if trimmed == current {
            return
        }
        if records.contains(where: { $0.id != id && $0.name == trimmed }) {
            throw documentError("已存在同名目录")
        }
        records[index].name = trimmed
        records[index].version += 1
        persistLocked()
    }

    func setShared(id: String, enabled: Bool) throws {
        lock.lock()
        defer { lock.unlock() }
        guard let index = records.firstIndex(where: { $0.id == id }) else {
            throw documentError("找不到该目录")
        }
        if records[index].shared == enabled {
            return
        }
        if enabled {
            guard allowedLocked(records[index]), let root = rootURLLocked(records[index]) else {
                throw documentError("请重新授权此目录")
            }
            for other in records where other.id != id && other.shared && allowedLocked(other) {
                if let otherURL = rootURLLocked(other), pathsOverlap(root, otherURL) {
                    throw documentError("请先关闭与此目录重叠的共享")
                }
            }
        }
        records[index].shared = enabled
        records[index].version += 1
        persistLocked()
    }

    private func rootURLLocked(_ record: FolderRecord) -> URL? {
        if record.isBuiltIn { return builtInURL }
        return externalURLs[record.id]
    }

    private func componentsLocked(_ raw: String?) throws -> [String] {
        let path = raw ?? "/"
        guard path.hasPrefix("/") else {
            throw documentError("无效目录")
        }
        if path == "/" { return [] }
        let parts = path.dropFirst().split(separator: "/", omittingEmptySubsequences: false).map(String.init)
        for part in parts {
            guard validComponent(part) else {
                throw documentError("无效目录")
            }
        }
        return parts
    }

    private func resolveLocked(_ raw: String?, requireShared: Bool = true) throws -> (recordIndex: Int, record: FolderRecord, root: URL, target: URL, relative: [String]) {
        let parts = try componentsLocked(raw)
        guard let first = parts.first else {
            throw documentError("目录不可用或授权已撤销")
        }
        guard let index = records.firstIndex(where: { $0.name == first }) else {
            throw documentError("目录不可用或授权已撤销")
        }
        let record = records[index]
        guard allowedLocked(record), !requireShared || record.shared, let root = rootURLLocked(record) else {
            throw documentError("目录不可用或授权已撤销")
        }
        var target = root
        let relative = Array(parts.dropFirst())
        for part in relative {
            target.appendPathComponent(part)
        }
        let rootPath = root.standardizedFileURL.path
        let targetPath = target.standardizedFileURL.path
        guard targetPath == rootPath || targetPath.hasPrefix(rootPath + "/") else {
            throw documentError("无效目录")
        }
        return (index, record, root, target, relative)
    }

    private func isSymbolicLink(_ url: URL) -> Bool {
        let attrs = try? FileManager.default.attributesOfItem(atPath: url.path)
        return (attrs?[.type] as? FileAttributeType) == .typeSymbolicLink
    }

    private func entryJSON(path: String, name: String, url: URL?, isDirectory: Bool, isHidden: Bool) -> [String: Any] {
        var size: Int64 = 0
        var modified = Date()
        if let url, let attrs = try? FileManager.default.attributesOfItem(atPath: url.path) {
            if let number = attrs[.size] as? NSNumber {
                size = number.int64Value
            }
            if let date = attrs[.modificationDate] as? Date {
                modified = date
            }
        }
        let ext: String
        if isDirectory {
            ext = ""
        } else {
            let suffix = (name as NSString).pathExtension
            ext = suffix.isEmpty ? "" : "." + suffix.lowercased()
        }
        let mime: String
        if isDirectory {
            mime = "public.folder"
        } else {
            let suffix = (name as NSString).pathExtension
            mime = UTType(filenameExtension: suffix)?.preferredMIMEType ?? "application/octet-stream"
        }
        return [
            "path": path,
            "name": name,
            "isDir": isDirectory,
            "isHidden": isHidden,
            "size": size,
            "mimeType": mime,
            "modTime": isoFormatter.string(from: modified),
            "ext": ext
        ]
    }

    private func encodeJSON(_ value: Any) throws -> String {
        let data = try JSONSerialization.data(withJSONObject: value, options: [])
        return String(data: data, encoding: .utf8) ?? "[]"
    }

    // MARK: - MobileSharedDocuments

    func favoritesJSON(_ error: NSErrorPointer) -> String {
        "[]"
    }

    func listJSON(_ path: String?) throws -> String {
        try listJSONThrowing(path)
    }

    func listJSON(_ path: String?, error errorPointer: NSErrorPointer) -> String {
        do {
            return try listJSONThrowing(path)
        } catch {
            errorPointer?.pointee = error as NSError
            return "[]"
        }
    }

    private func listJSONThrowing(_ path: String?) throws -> String {
        lock.lock()
        defer { lock.unlock() }
        let raw = path ?? "/"
        if raw == "/" {
            var entries: [[String: Any]] = []
            for record in records where allowedLocked(record) && record.shared {
                guard let root = rootURLLocked(record) else { continue }
                entries.append(entryJSON(
                    path: "/\(record.name)",
                    name: record.name,
                    url: root,
                    isDirectory: true,
                    isHidden: false
                ))
            }
            return try encodeJSON(entries)
        }
        let resolved = try resolveLocked(raw)
        let target = resolved.target
        if isSymbolicLink(target) {
            throw documentError("目录不可用或授权已撤销")
        }
        var isDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: target.path, isDirectory: &isDirectory), isDirectory.boolValue else {
            throw documentError("此项目不是目录")
        }
        let keys: [URLResourceKey] = [.isDirectoryKey, .isSymbolicLinkKey]
        let children = try FileManager.default.contentsOfDirectory(at: target, includingPropertiesForKeys: keys, options: [])
        let parentPath = "/" + ([resolved.record.name] + resolved.relative).joined(separator: "/")
        var entries: [[String: Any]] = []
        for child in children {
            let name = child.lastPathComponent
            guard validComponent(name) else { continue }
            let childPath = parentPath + "/" + name
            if savingPaths.contains(childPath) { continue }
            if isSymbolicLink(child) { continue }
            let values = try? child.resourceValues(forKeys: Set(keys))
            let isDir = values?.isDirectory ?? false
            entries.append(entryJSON(
                path: childPath,
                name: name,
                url: child,
                isDirectory: isDir,
                isHidden: name.hasPrefix(".")
            ))
        }
        entries.sort { lhs, rhs in
            let a = lhs["name"] as? String ?? ""
            let b = rhs["name"] as? String ?? ""
            return a.localizedStandardCompare(b) == .orderedAscending
        }
        return try encodeJSON(entries)
    }

    func statJSON(_ path: String?) throws -> String {
        try statJSONThrowing(path)
    }

    func statJSON(_ path: String?, error errorPointer: NSErrorPointer) -> String {
        do {
            return try statJSONThrowing(path)
        } catch {
            errorPointer?.pointee = error as NSError
            return "{}"
        }
    }

    private func statJSONThrowing(_ path: String?) throws -> String {
        lock.lock()
        defer { lock.unlock() }
        let raw = path ?? "/"
        if raw == "/" {
            let entry = entryJSON(path: "/", name: "iOS", url: builtInURL, isDirectory: true, isHidden: false)
            return try encodeJSON(entry)
        }
        let resolved = try resolveLocked(raw)
        let target = resolved.target
        if isSymbolicLink(target) {
            throw documentError("目录不可用或授权已撤销")
        }
        var isDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: target.path, isDirectory: &isDirectory) else {
            throw documentError("找不到 \(target.lastPathComponent)")
        }
        let displayPath = "/" + ([resolved.record.name] + resolved.relative).joined(separator: "/")
        let entry = entryJSON(
            path: displayPath,
            name: target.lastPathComponent,
            url: target,
            isDirectory: isDirectory.boolValue,
            isHidden: target.lastPathComponent.hasPrefix(".")
        )
        return try encodeJSON(entry)
    }

    func accessVersion(_ path: String?) throws -> Int64 {
        try accessVersionValue(path)
    }

    func accessVersion(_ path: String?, ret0_: UnsafeMutablePointer<Int64>?) throws {
        ret0_?.pointee = try accessVersionValue(path)
    }

    private func accessVersionValue(_ path: String?) throws -> Int64 {
        lock.lock()
        defer { lock.unlock() }
        let resolved = try resolveLocked(path)
        return resolved.record.version
    }

    func openReadFD(_ path: String?) throws -> Int64 {
        try openReadFDValue(path)
    }

    func openReadFD(_ path: String?, ret0_: UnsafeMutablePointer<Int64>?) throws {
        ret0_?.pointee = try openReadFDValue(path)
    }

    private func openReadFDValue(_ path: String?) throws -> Int64 {
        lock.lock()
        defer { lock.unlock() }
        let resolved = try resolveLocked(path)
        let target = resolved.target
        if isSymbolicLink(target) {
            throw documentError("请选择文件")
        }
        var isDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: target.path, isDirectory: &isDirectory), !isDirectory.boolValue else {
            throw documentError("请选择文件")
        }
        let fd = Darwin.open(target.path, O_RDONLY | O_CLOEXEC)
        guard fd >= 0 else {
            throw documentError("无法打开文件")
        }
        return Int64(fd)
    }

    private func accessCancelled(_ access: MobileShareAccess?) -> Bool {
        guard let access else { return false }
        return access.cancelled()
    }

    private func writeAll(fd: Int32, data: Data) throws {
        try data.withUnsafeBytes { rawBuffer in
            guard let base = rawBuffer.bindMemory(to: UInt8.self).baseAddress else { return }
            var written = 0
            let total = rawBuffer.count
            while written < total {
                let count = Darwin.write(fd, base + written, total - written)
                if count < 0 {
                    if errno == EINTR { continue }
                    throw documentError("无法写入文件")
                }
                if count == 0 {
                    throw documentError("无法写入文件")
                }
                written += count
            }
        }
    }

    func saveNewFile(_ path: String?, stagingFile: String?, access: MobileShareAccess?) throws {
        lock.lock()
        let resolved: (recordIndex: Int, record: FolderRecord, root: URL, target: URL, relative: [String])
        do {
            resolved = try resolveLocked(path)
        } catch {
            lock.unlock()
            throw error
        }
        let target = resolved.target
        let parent = target.deletingLastPathComponent()
        let virtualPath = "/" + ([resolved.record.name] + resolved.relative).joined(separator: "/")
        var parentDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: parent.path, isDirectory: &parentDirectory), parentDirectory.boolValue else {
            lock.unlock()
            throw documentError("此项目不是目录")
        }
        if FileManager.default.fileExists(atPath: target.path) || savingPaths.contains(virtualPath) {
            lock.unlock()
            throw documentError("已存在同名项目，请更换名称")
        }
        guard let stagingFile, !stagingFile.isEmpty else {
            lock.unlock()
            throw documentError("无法打开新文件")
        }
        let destinationFD = Darwin.open(target.path, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0o600)
        guard destinationFD >= 0 else {
            lock.unlock()
            throw documentError(errno == EEXIST ? "已存在同名项目，请更换名称" : "无法创建文件")
        }
        savingPaths.insert(virtualPath)
        lock.unlock()

        var complete = false
        defer {
            lock.lock()
            savingPaths.remove(virtualPath)
            lock.unlock()
            Darwin.close(destinationFD)
            if !complete {
                try? FileManager.default.removeItem(at: target)
            }
        }
        let input = try FileHandle(forReadingFrom: URL(fileURLWithPath: stagingFile))
        defer { try? input.close() }
        while true {
            if accessCancelled(access) {
                throw documentError("传输已取消或目录授权已变更")
            }
            let data = try input.read(upToCount: 256 * 1024) ?? Data()
            if data.isEmpty { break }
            try writeAll(fd: destinationFD, data: data)
        }
        if accessCancelled(access) {
            throw documentError("传输已取消或目录授权已变更")
        }
        Darwin.fsync(destinationFD)
        complete = true
    }

    func makeDirectory(_ path: String?) throws {
        lock.lock()
        defer { lock.unlock() }
        let resolved = try resolveLocked(path)
        guard resolved.relative.count >= 1 else {
            throw documentError("请在已授权目录内操作")
        }
        let target = resolved.target
        let parent = target.deletingLastPathComponent()
        var parentDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: parent.path, isDirectory: &parentDirectory), parentDirectory.boolValue else {
            throw documentError("此项目不是目录")
        }
        if FileManager.default.fileExists(atPath: target.path) {
            throw documentError("已存在同名项目，请更换名称")
        }
        do {
            try FileManager.default.createDirectory(at: target, withIntermediateDirectories: false)
        } catch {
            throw documentError("无法新建文件夹")
        }
    }

    func renameDocument(_ oldPath: String?, newPath: String?) throws {
        lock.lock()
        defer { lock.unlock() }
        let oldResolved = try resolveLocked(oldPath)
        let newResolved = try resolveLocked(newPath)
        let oldVirtual = "/" + ([oldResolved.record.name] + oldResolved.relative).joined(separator: "/")
        let newVirtual = "/" + ([newResolved.record.name] + newResolved.relative).joined(separator: "/")
        if oldVirtual == newVirtual { return }
        guard oldResolved.record.id == newResolved.record.id else {
            throw documentError("只能在同一目录中重命名")
        }
        let oldParent = oldResolved.relative.dropLast().joined(separator: "/")
        let newParent = newResolved.relative.dropLast().joined(separator: "/")
        guard oldParent == newParent, !oldResolved.relative.isEmpty, !newResolved.relative.isEmpty else {
            throw documentError("只能在同一目录中重命名")
        }
        let source = oldResolved.target
        let destination = newResolved.target
        var sourceDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: source.path, isDirectory: &sourceDirectory), !isSymbolicLink(source) else {
            throw documentError("找不到 \(source.lastPathComponent)")
        }
        if FileManager.default.fileExists(atPath: destination.path) || savingPaths.contains(newVirtual) {
            throw documentError("已存在同名项目，请更换名称")
        }
        do {
            try FileManager.default.moveItem(at: source, to: destination)
        } catch {
            throw documentError("系统使用了不同的名称，请刷新")
        }
        if destination.lastPathComponent != newResolved.target.lastPathComponent {
            throw documentError("系统使用了不同的名称，请刷新")
        }
    }

    func deleteFile(_ path: String?) throws {
        lock.lock()
        defer { lock.unlock() }
        let resolved = try resolveLocked(path)
        guard !resolved.relative.isEmpty else {
            throw documentError("请在已授权目录内操作")
        }
        let target = resolved.target
        var isDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: target.path, isDirectory: &isDirectory) else {
            throw documentError("找不到 \(target.lastPathComponent)")
        }
        guard !isDirectory.boolValue else {
            throw documentError("手机共享区只能删除文件")
        }
        if isSymbolicLink(target) {
            throw documentError("请选择文件")
        }
        do {
            try FileManager.default.removeItem(at: target)
        } catch {
            throw documentError("删除失败")
        }
    }
}

import Foundation
import Darwin
import SonarCore

final class CoreService: @unchecked Sendable {
    private let client: MobileClient
    private let queue = DispatchQueue(label: "io.github.sonarapp.core")

    init(dataDir: String) throws {
        try FileManager.default.createDirectory(atPath: dataDir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        guard let client = MobileClient(dataDir) else {
            throw NSError(domain: "SonarCore", code: 1, userInfo: [NSLocalizedDescriptionKey: "无法初始化 Sonar 核心"])
        }
        self.client = client
    }

    private func run<T>(_ work: @escaping () throws -> T) async throws -> T {
        try await withCheckedThrowingContinuation { continuation in
            queue.async {
                do {
                    continuation.resume(returning: try work())
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }

    func setLANAddresses(_ addressesJSON: String) async throws {
        try await run { _ = try self.client.setLANAddresses(addressesJSON) }
    }

    func startSharing(relay: String, secret: String, deviceName: String, documents: MobileSharedDocumentsProtocol) async throws {
        try await run {
            _ = try self.client.startSharing(relay, secret: secret, deviceName: deviceName, documents: documents)
        }
    }

    func stopSharing() async {
        await withCheckedContinuation { continuation in
            queue.async {
                self.client.stopSharing()
                continuation.resume()
            }
        }
    }

    func shareStatusJSON() async throws -> String {
        try await run {
            var error: NSError?
            let value = self.client.shareStatusJSON(&error)
            if let error { throw error }
            return value
        }
    }

    func createInvite() async throws {
        try await run { _ = try self.client.createInvite() }
    }

    func retrySharing() async throws {
        try await run { _ = try self.client.retrySharing() }
    }

    func resetShareRoom() async throws {
        try await run { _ = try self.client.resetShareRoom() }
    }

    func listPeersJSON() async throws -> String {
        try await run {
            var error: NSError?
            let value = self.client.listPeersJSON(&error)
            if let error { throw error }
            return value
        }
    }

    func parsePairingQR(_ raw: String) async throws -> String {
        try await run {
            var error: NSError?
            let value = self.client.parsePairingQR(raw, error: &error)
            if let error { throw error }
            return value
        }
    }

    func claimPairing(raw: String, inviteURL: String) async throws {
        try await run { _ = try self.client.claimPairing(raw, inviteURL: inviteURL) }
    }

    func revokePeer(_ fingerprint: String) async throws {
        try await run { _ = try self.client.revokePeer(fingerprint) }
    }
}

func currentLANAddresses() -> [String] {
    var addresses: [String] = []
    var interfacePointer: UnsafeMutablePointer<ifaddrs>?
    guard getifaddrs(&interfacePointer) == 0, let first = interfacePointer else {
        return addresses
    }
    defer { freeifaddrs(interfacePointer) }
    var cursor: UnsafeMutablePointer<ifaddrs>? = first
    while let current = cursor {
        let flags = Int32(current.pointee.ifa_flags)
        if (flags & IFF_UP) != 0, (flags & IFF_LOOPBACK) == 0, let address = current.pointee.ifa_addr {
            let family = address.pointee.sa_family
            if family == sa_family_t(AF_INET) || family == sa_family_t(AF_INET6) {
                var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
                let length = socklen_t(address.pointee.sa_len)
                if getnameinfo(address, length, &host, socklen_t(host.count), nil, 0, NI_NUMERICHOST) == 0 {
                    let value = String(cString: host)
                    if !value.isEmpty, !value.hasPrefix("fe80:"), !value.hasPrefix("169.254."), !addresses.contains(value) {
                        addresses.append(value)
                    }
                }
            }
        }
        cursor = current.pointee.ifa_next
    }
    return addresses
}

func currentLANAddressesJSON() -> String {
    let addresses = currentLANAddresses()
    guard let data = try? JSONSerialization.data(withJSONObject: addresses),
          let string = String(data: data, encoding: .utf8) else {
        return "[]"
    }
    return string
}

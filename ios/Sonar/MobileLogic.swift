import Foundation

enum QrKind {
    case pairing
    case computerInvite
    case other
}

func qrKindFor(_ raw: String) -> QrKind {
    let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    guard let components = URLComponents(string: trimmed),
          let scheme = components.scheme?.lowercased(),
          scheme == "https" || scheme == "http" else {
        return .other
    }
    if scheme == "http" {
        let host = components.host?.lowercased() ?? ""
        if host != "localhost" && host != "127.0.0.1" && host != "::1" && !host.hasSuffix(".localhost") {
            return .other
        }
    }
    let parts = components.path.trimmingCharacters(in: CharacterSet(charactersIn: "/")).split(separator: "/").map(String.init)
    guard parts.count == 2 else { return .other }
    switch parts[0] {
    case "p": return .pairing
    case "c": return .computerInvite
    default: return .other
    }
}

struct FolderChoice {
    let id: String
    let allowed: Bool
    let shared: Bool
}

func defaultFolderSelection(_ items: [FolderChoice]) -> Set<String> {
    let allowed = items.filter { $0.allowed }
    let shared = allowed.filter { $0.shared }
    return Set((shared.isEmpty ? allowed : shared).map { $0.id })
}

struct PairingDetails {
    let relayUrl: String
    let sessionId: String
    let deviceName: String
    let platform: String
}

func parsePairingDetails(_ json: String) -> PairingDetails {
    guard let data = json.data(using: .utf8),
          let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
        return PairingDetails(relayUrl: "", sessionId: "", deviceName: "", platform: "")
    }
    return PairingDetails(
        relayUrl: object["relayUrl"] as? String ?? "",
        sessionId: object["sessionId"] as? String ?? "",
        deviceName: object["deviceName"] as? String ?? "",
        platform: object["platform"] as? String ?? ""
    )
}

func friendlyPairingError(_ raw: String) -> String {
    let message = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    let lower = message.lowercased()
    if lower.contains("expired") || lower.contains("410") || message.contains("过期") {
        return "二维码已过期，请在电脑上重新生成二维码后再试"
    }
    if lower.contains("invalid claim token") || lower.contains("403") || lower.contains("not found") || lower.contains("404") || message.contains("失效") {
        return "二维码已失效，请在电脑上重新生成二维码后再试"
    }
    if lower.contains("timeout") || lower.contains("deadline") || message.contains("超时") {
        return "无法连接中转服务，请检查网络后重试"
    }
    if lower.contains("connect") || lower.contains("network") || lower.contains("dial") || lower.contains("refused") || lower.contains("no such host") {
        return "无法连接中转服务，请检查网络后重试"
    }
    if message.isEmpty {
        return "连接失败，请重试"
    }
    if message.unicodeScalars.contains(where: { $0.value > 127 }) {
        return message
    }
    return "连接失败：\(message)"
}

struct FolderAliasValidation {
    let trimmed: String
    let valid: Bool
    let message: String?
}

func validateFolderAlias(_ input: String, currentName: String) -> FolderAliasValidation {
    let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
    let message: String?
    if trimmed.isEmpty {
        message = "名称不能为空"
    } else if trimmed.count > 32 {
        message = "名称不能超过 32 个字符"
    } else if trimmed.contains("/") || trimmed.contains("\\") {
        message = "名称不能包含 / 或 \\"
    } else if trimmed == "." || trimmed == ".." {
        message = "名称不能为 . 或 .."
    } else {
        message = nil
    }
    return FolderAliasValidation(
        trimmed: trimmed,
        valid: message == nil && trimmed != currentName,
        message: message
    )
}

func friendlyFolderError(_ raw: String) -> String {
    let message = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    if message.isEmpty {
        return "操作失败，请重试"
    }
    let lower = message.lowercased()
    if lower.contains("storage root") || message.contains("子目录") {
        return "请选择内部存储下的子目录"
    }
    if lower.contains("tree uri") || message.contains("本地子目录") {
        return "请选择设备存储中的本地目录"
    }
    if message.contains("读写授权") {
        return "需要读写权限才能共享此目录"
    }
    if message.unicodeScalars.contains(where: { $0.value > 127 }) {
        return message
    }
    if lower.contains("permission") || lower.contains("not permitted") || lower.contains("operation not permitted") {
        return "需要读写权限才能共享此目录"
    }
    return message
}

func platformLabel(_ platform: String) -> String {
    switch platform.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
    case "macos", "darwin", "osx": return "macOS"
    case "windows", "win32", "windows_amd64", "windows_arm64": return "Windows"
    case "linux": return "Linux"
    case "android": return "Android"
    case "ios": return "iOS"
    default: return "电脑"
    }
}

func platformIcon(_ platform: String) -> String {
    switch platform.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
    case "macos", "darwin", "osx": return SonarIcons.laptop
    case "windows", "win32", "windows_amd64", "windows_arm64": return SonarIcons.computer
    case "linux": return SonarIcons.computer
    case "android", "ios": return SonarIcons.phone
    default: return SonarIcons.computer
    }
}

func peerPathLabel(_ path: String) -> String {
    switch path {
    case "lan": return "局域网直连"
    case "relay": return "经中转"
    default: return "未连接"
    }
}

private let pairedDateFormatter: DateFormatter = {
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    formatter.dateFormat = "yyyy-MM-dd"
    formatter.timeZone = .current
    return formatter
}()

func formatPairedDate(_ epochSeconds: Int64) -> String {
    if epochSeconds <= 0 { return "未知" }
    return pairedDateFormatter.string(from: Date(timeIntervalSince1970: TimeInterval(epochSeconds)))
}

struct Peer: Identifiable, Equatable {
    let id: String
    let name: String
    let platform: String
    let pairedAt: Int64
    let path: String
    let address: String
}

func parsePeers(_ json: String) -> [Peer] {
    guard let data = json.data(using: .utf8),
          let array = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else {
        return []
    }
    let peers: [Peer] = array.compactMap { object in
        guard let fingerprint = object["fingerprint"] as? String, !fingerprint.isEmpty else { return nil }
        return Peer(
            id: fingerprint,
            name: object["name"] as? String ?? "",
            platform: object["platform"] as? String ?? "",
            pairedAt: (object["pairedAt"] as? NSNumber)?.int64Value ?? 0,
            path: object["path"] as? String ?? "",
            address: object["address"] as? String ?? ""
        )
    }
    return peers.sorted { lhs, rhs in
        if lhs.pairedAt != rhs.pairedAt { return lhs.pairedAt > rhs.pairedAt }
        return lhs.name.lowercased() < rhs.name.lowercased()
    }
}

struct CoreShareStatus: Equatable {
    var state: String = ""
    var error: String = ""
    var inviteURL: String = ""
    var needsReset: Bool = false
    var lanAvailable: Bool = false
    var lanAddr: String = ""
    var lanError: String = ""

    static func parse(_ json: String) -> CoreShareStatus {
        guard let data = json.data(using: .utf8),
              let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return CoreShareStatus()
        }
        return CoreShareStatus(
            state: object["State"] as? String ?? "",
            error: object["Error"] as? String ?? "",
            inviteURL: object["InviteURL"] as? String ?? "",
            needsReset: object["NeedsReset"] as? Bool ?? false,
            lanAvailable: object["LANAvailable"] as? Bool ?? false,
            lanAddr: object["LANAddr"] as? String ?? "",
            lanError: object["LANError"] as? String ?? ""
        )
    }
}

struct ScanNotice: Identifiable, Equatable {
    let id = UUID()
    let message: String
    let transient: Bool
}

struct ShareState: Equatable {
    var intent: Bool = false
    var running: Bool = false
    var state: String = ""
    var error: String = ""
    var url: String = ""
    var needsReset: Bool = false
    var lanAvailable: Bool = false
    var lanAddr: String = ""
    var lanError: String = ""

    var online: Bool { running && state == "online" }
    var reconnecting: Bool { running && !online && state != "error" }
}

struct PairingRequest: Equatable {
    let raw: String
    let deviceName: String
    let platform: String
    let relayUrl: String
    let sessionId: String
}

enum PairingPhase: Equatable {
    case choosing
    case starting
    case waiting
    case connected
    case failed
}

struct PendingPairing: Identifiable {
    let id = UUID()
    let request: PairingRequest
    var selected: Set<String>
    var phase: PairingPhase = .choosing
    var error: String = ""
    var expired: Bool = false
}

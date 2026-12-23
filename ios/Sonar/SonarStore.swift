import Foundation
import SwiftUI
import UIKit

@MainActor
final class SonarStore: ObservableObject {
    private let defaults: UserDefaults
    private let core: CoreService?
    let documents: DocumentsBridge

    private let intentKey = "sonar.sharingIntent"
    private let deviceNameKey = "sonar.deviceName"
    private let themeModeKey = "sonar.themeMode"
    private let foldersKey = "sonar.folders.v1"

    @Published var tab = 0
    @Published var folders: [FolderItem] = []
    @Published var peers: [Peer] = []
    @Published var pendingPairing: PendingPairing? = nil
    @Published var pairingNotice = ""
    @Published var scanNotice: ScanNotice? = nil
    @Published var scanBusy = false
    @Published var message: String? = nil
    @Published var deviceName: String = ""
    @Published var themeMode: String = "system"
    @Published var share: ShareState = ShareState()
    @Published var scannerPresented = false

    private var deferredPairing: PendingPairing?
    private var shouldRescanAfterPairing = false
    private var sharingIntent: Bool
    private var isForeground = false
    private var sharingSession: Task<Void, Never>?
    private var sessionGeneration = 0
    private var pairingTask: Task<Void, Never>?
    private var startedSharingForPairing = false
    private var activeRelay = ""
    private var messageClearTask: Task<Void, Never>?

    static var defaultDeviceName: String {
        let name = UIDevice.current.name.trimmingCharacters(in: .whitespacesAndNewlines)
        return name.isEmpty ? "Sonar iPhone" : name
    }

    static func defaultDataRoot() -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? URL(fileURLWithPath: NSTemporaryDirectory())
        return base.appendingPathComponent("SonarCore", isDirectory: true)
    }

    init(
        defaults: UserDefaults = .standard,
        dataRoot: URL? = nil,
        builtInDocumentsURL: URL? = nil,
        core: CoreService? = nil
    ) {
        let args = ProcessInfo.processInfo.arguments
        if args.contains("-uiTestingReset") {
            defaults.removeObject(forKey: "sonar.folders.v1")
            defaults.removeObject(forKey: "sonar.sharingIntent")
            defaults.removeObject(forKey: "sonar.deviceName")
            defaults.removeObject(forKey: "sonar.themeMode")
        }
        let bridge = DocumentsBridge(defaults: defaults, builtInURL: builtInDocumentsURL)
        let service: CoreService?
        if let core {
            service = core
        } else {
            let root = dataRoot ?? SonarStore.defaultDataRoot()
            service = try? CoreService(dataDir: root.path)
        }
        let storedName = defaults.string(forKey: "sonar.deviceName")?.trimmingCharacters(in: .whitespacesAndNewlines)
        let storedTheme = defaults.string(forKey: "sonar.themeMode") ?? "system"
        let intent = defaults.bool(forKey: "sonar.sharingIntent")

        self.defaults = defaults
        self.documents = bridge
        self.core = service
        self.deviceName = (storedName?.isEmpty == false) ? storedName! : SonarStore.defaultDeviceName
        self.themeMode = ["system", "dark", "light"].contains(storedTheme) ? storedTheme : "system"
        self.sharingIntent = intent
        self.share = ShareState(intent: intent)
        self.folders = bridge.snapshot()
    }

    var preferredColorScheme: ColorScheme? {
        switch themeMode {
        case "dark": return .dark
        case "light": return .light
        default: return nil
        }
    }

    var themeLabel: String {
        switch themeMode {
        case "dark": return "深色"
        case "light": return "浅色"
        default: return "跟随系统"
        }
    }

    var hasSharedAllowedFolders: Bool {
        folders.contains { $0.allowed && $0.shared }
    }

    func bootstrap() async {
        refreshFolders()
        isForeground = true
        reconcileSharing()
        await refreshPeers()
    }

    func handleScenePhase(_ phase: ScenePhase) {
        switch phase {
        case .active:
            isForeground = true
            reconcileSharing()
            Task { await refreshPeers() }
        case .background:
            isForeground = false
            reconcileSharing()
        default:
            break
        }
    }

    func refreshFolders() {
        folders = documents.snapshot()
    }

    func refreshPeers() async {
        guard let core else { return }
        if let json = try? await core.listPeersJSON() {
            peers = parsePeers(json)
        }
    }

    func showMessage(_ text: String) {
        message = text
        messageClearTask?.cancel()
        messageClearTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_200_000_000)
            guard !Task.isCancelled else { return }
            if self?.message == text {
                self?.message = nil
            }
        }
    }

    // MARK: - Folders

    func addFolder(url: URL, selectForPairing: Bool) {
        do {
            let added = try documents.addFolder(at: url)
            refreshFolders()
            if selectForPairing, var pending = pendingPairing {
                pairingNotice = ""
                pending.selected.insert(added.id)
                pending.phase = .choosing
                pending.error = ""
                pendingPairing = pending
            } else {
                showMessage("已添加目录")
            }
        } catch {
            let text = friendlyFolderError(error.localizedDescription)
            if pendingPairing != nil {
                pairingNotice = text
            } else {
                showMessage(text)
            }
        }
    }

    func reauthorizeFolder(_ folder: FolderItem, url: URL) {
        do {
            _ = try documents.reauthorizeFolder(id: folder.id, at: url)
            refreshFolders()
            showMessage("已重新授权「\(folder.name)」")
        } catch {
            showMessage(friendlyFolderError(error.localizedDescription))
        }
    }

    func removeFolder(_ folder: FolderItem) {
        do {
            try documents.removeFolder(id: folder.id)
            refreshFolders()
            if var pending = pendingPairing {
                pending.selected.remove(folder.id)
                pendingPairing = pending
            }
            showMessage("已移除目录「\(folder.name)」")
            Task { await refreshPeers() }
            if sharingIntent && !hasSharedAllowedFolders {
                stopSharing()
            }
        } catch {
            showMessage(friendlyFolderError(error.localizedDescription))
        }
    }

    func setFolderShared(_ folder: FolderItem, enabled: Bool) {
        do {
            try documents.setShared(id: folder.id, enabled: enabled)
            refreshFolders()
            if sharingIntent && !hasSharedAllowedFolders {
                stopSharing()
            }
        } catch {
            showMessage(friendlyFolderError(error.localizedDescription))
        }
    }

    func renameFolder(_ folder: FolderItem, newName: String) {
        do {
            try documents.renameFolder(id: folder.id, newName: newName)
            refreshFolders()
            let trimmed = newName.trimmingCharacters(in: .whitespacesAndNewlines)
            showMessage("已重命名为「\(trimmed)」")
        } catch {
            showMessage(friendlyFolderError(error.localizedDescription))
        }
    }

    // MARK: - Scanner and pairing

    func openScanner() {
        scanNotice = nil
        scanBusy = false
        scannerPresented = true
    }

    func clearScanNotice() {
        scanNotice = nil
    }

    func scannerDidDismiss() {
        if let deferred = deferredPairing {
            deferredPairing = nil
            pendingPairing = deferred
        }
    }

    func handleScannedQr(_ raw: String) {
        if scanBusy { return }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        scanNotice = nil
        switch qrKindFor(trimmed) {
        case .computerInvite:
            scanNotice = ScanNotice(
                message: "这是 Sonar 电脑端的连接码。请在电脑的「添加设备」中选择「用手机扫码」。",
                transient: false
            )
            return
        case .other:
            scanNotice = ScanNotice(message: "这不是 Sonar 的配对二维码", transient: true)
            return
        case .pairing:
            break
        }
        guard let core else {
            scanNotice = ScanNotice(message: "不是有效的 Sonar 配对二维码，请重新扫描", transient: true)
            return
        }
        scanBusy = true
        Task {
            defer { scanBusy = false }
            do {
                let json = try await core.parsePairingQR(trimmed)
                let details = parsePairingDetails(json)
                let device = details.deviceName.trimmingCharacters(in: .whitespacesAndNewlines)
                let platform = details.platform.trimmingCharacters(in: .whitespacesAndNewlines)
                let selection = defaultFolderSelection(
                    folders.map { FolderChoice(id: $0.id, allowed: $0.allowed, shared: $0.shared) }
                )
                let request = PairingRequest(
                    raw: trimmed,
                    deviceName: device.isEmpty ? "电脑" : device,
                    platform: platform,
                    relayUrl: details.relayUrl,
                    sessionId: details.sessionId
                )
                deferredPairing = PendingPairing(request: request, selected: selection)
                pairingNotice = ""
                scanNotice = nil
                scannerPresented = false
            } catch {
                scanNotice = ScanNotice(message: "不是有效的 Sonar 配对二维码，请重新扫描", transient: true)
            }
        }
    }

    func togglePairingFolder(_ folder: FolderItem, selected: Bool) {
        guard var pending = pendingPairing else { return }
        pairingNotice = ""
        if selected {
            pending.selected.insert(folder.id)
        } else {
            pending.selected.remove(folder.id)
        }
        pending.error = ""
        pendingPairing = pending
    }

    func editPendingPairing() {
        pairingTask?.cancel()
        pairingTask = nil
        pairingNotice = ""
        guard var pending = pendingPairing else { return }
        pending.phase = .choosing
        pending.error = ""
        pending.expired = false
        pendingPairing = pending
    }

    func cancelPendingPairing() {
        pairingTask?.cancel()
        pairingTask = nil
        if startedSharingForPairing {
            startedSharingForPairing = false
            stopSharing()
        }
        pendingPairing = nil
        pairingNotice = ""
    }

    func rescanAfterPairing() {
        shouldRescanAfterPairing = true
        cancelPendingPairing()
    }

    func pairingSheetDismissed() {
        cancelPendingPairing()
        if shouldRescanAfterPairing {
            shouldRescanAfterPairing = false
            openScanner()
        }
    }

    func dismissPairing() {
        pairingTask = nil
        startedSharingForPairing = false
        pendingPairing = nil
        pairingNotice = ""
    }

    func confirmPairing() {
        guard let pending = pendingPairing else { return }
        if pending.phase == .starting || pending.phase == .waiting { return }
        if pending.selected.isEmpty {
            pairingNotice = "至少选择一个目录"
            return
        }
        pairingNotice = ""
        pairingTask?.cancel()
        guard let core else {
            pairingNotice = "无法初始化 Sonar 核心"
            return
        }
        let pendingID = pending.id
        pairingTask = Task {
            do {
                for item in folders {
                    let want = item.allowed && pending.selected.contains(item.id)
                    if item.allowed && item.shared != want {
                        try documents.setShared(id: item.id, enabled: want)
                    }
                }
                refreshFolders()
                guard var current = pendingPairing, current.id == pendingID else { return }
                current.phase = .starting
                current.error = ""
                current.expired = false
                pendingPairing = current

                if sharingSession == nil {
                    startedSharingForPairing = true
                    sharingIntent = true
                    defaults.set(true, forKey: intentKey)
                    activeRelay = pending.request.relayUrl
                    reconcileSharing()
                }

                guard var waiting = pendingPairing, waiting.id == pendingID else { return }
                waiting.phase = .waiting
                pendingPairing = waiting

                let deadline = Date().addingTimeInterval(20)
                var status: CoreShareStatus?
                while !Task.isCancelled && Date() < deadline {
                    let parsed = CoreShareStatus.parse((try? await core.shareStatusJSON()) ?? "{}")
                    if !parsed.inviteURL.isEmpty || parsed.state == "error" || parsed.needsReset {
                        status = parsed
                        break
                    }
                    if sharingSession == nil && !share.error.isEmpty {
                        break
                    }
                    if sharingSession == nil && share.intent == false {
                        break
                    }
                    do {
                        try await Task.sleep(nanoseconds: 250_000_000)
                    } catch {
                        return
                    }
                }
                if Task.isCancelled { return }
                guard let status else {
                    let reason = share.error.isEmpty ? "等待中转连接超时" : share.error
                    throw NSError(domain: "SonarPairing", code: 1, userInfo: [NSLocalizedDescriptionKey: reason])
                }
                if status.state == "error" || status.needsReset {
                    let reason = status.error.isEmpty ? "中转服务暂时不可用" : status.error
                    throw NSError(domain: "SonarPairing", code: 2, userInfo: [NSLocalizedDescriptionKey: reason])
                }
                try await core.claimPairing(raw: pending.request.raw, inviteURL: status.inviteURL)
                startedSharingForPairing = false
                guard var connected = pendingPairing, connected.id == pendingID else { return }
                connected.phase = .connected
                connected.error = ""
                pendingPairing = connected
                await refreshPeers()
                try? await Task.sleep(nanoseconds: 1_200_000_000)
                if let current = pendingPairing, current.id == pendingID, current.phase == .connected {
                    pendingPairing = nil
                }
            } catch is CancellationError {
                return
            } catch {
                if Task.isCancelled { return }
                let message = friendlyPairingError(error.localizedDescription)
                let expired = message.contains("过期") || message.contains("失效")
                if var updated = pendingPairing, updated.id == pendingID {
                    updated.phase = .failed
                    updated.error = message
                    updated.expired = expired
                    pendingPairing = updated
                }
                if startedSharingForPairing {
                    startedSharingForPairing = false
                    stopSharing()
                }
            }
        }
    }

    // MARK: - Sharing lifecycle

    private func updateIdleTimer() {
        UIApplication.shared.isIdleTimerDisabled = isForeground && sharingIntent && hasSharedAllowedFolders
    }

    private func reconcileSharing() {
        if sharingIntent && !hasSharedAllowedFolders {
            sharingIntent = false
            defaults.set(false, forKey: intentKey)
        }
        let shouldShare = isForeground && sharingIntent && hasSharedAllowedFolders && core != nil
        if shouldShare {
            if sharingSession == nil {
                launchSharingSession(relay: activeRelay)
            }
        } else if let session = sharingSession {
            session.cancel()
        }
        updateIdleTimer()
    }

    private func launchSharingSession(relay: String) {
        guard let core, sharingSession == nil else { return }
        sessionGeneration += 1
        let generation = sessionGeneration
        share.intent = true
        share.running = true
        share.state = "reconnecting"
        share.error = ""
        share.url = ""
        share.needsReset = false
        updateIdleTimer()
        sharingSession = Task { [weak self] in
            await self?.runSharingSession(core: core, relay: relay, generation: generation)
        }
    }

    private func runSharingSession(core: CoreService, relay: String, generation: Int) async {
        do {
            try await core.setLANAddresses(currentLANAddressesJSON())
            try await core.startSharing(relay: relay, secret: "", deviceName: deviceName, documents: documents)
        } catch {
            guard generation == sessionGeneration else { return }
            sharingSession = nil
            sharingIntent = false
            defaults.set(false, forKey: intentKey)
            let reason = friendlyPairingError(error.localizedDescription)
            share = ShareState(intent: false, running: false, state: "error", error: reason)
            if startedSharingForPairing {
                startedSharingForPairing = false
            }
            updateIdleTimer()
            return
        }
        var lastPeerRefresh = Date.distantPast
        while !Task.isCancelled {
            do {
                try await core.setLANAddresses(currentLANAddressesJSON())
                let json = try await core.shareStatusJSON()
                if Task.isCancelled { break }
                let status = CoreShareStatus.parse(json)
                if generation == sessionGeneration {
                    share.running = true
                    share.state = status.state
                    share.error = status.error
                    share.url = status.inviteURL
                    share.needsReset = status.needsReset
                    share.lanAvailable = status.lanAvailable
                    share.lanAddr = status.lanAddr
                    share.lanError = status.lanError
                }
            } catch {
                // Keep polling; transient status errors recover on the next tick.
            }
            if Date().timeIntervalSince(lastPeerRefresh) >= 2 {
                lastPeerRefresh = Date()
                await refreshPeers()
            }
            do {
                try await Task.sleep(nanoseconds: 1_000_000_000)
            } catch {
                break
            }
        }
        await core.stopSharing()
        guard generation == sessionGeneration else { return }
        sharingSession = nil
        share = ShareState(intent: sharingIntent)
        updateIdleTimer()
        reconcileSharing()
    }

    func startSharing(relay: String = "") async {
        guard hasSharedAllowedFolders else {
            showMessage("先在「目录」中开启至少一个目录的共享")
            return
        }
        guard core != nil else {
            showMessage("无法初始化 Sonar 核心")
            return
        }
        sharingIntent = true
        defaults.set(true, forKey: intentKey)
        activeRelay = relay
        share.error = ""
        reconcileSharing()
    }

    func stopSharing() {
        sharingIntent = false
        defaults.set(false, forKey: intentKey)
        share = ShareState()
        if let session = sharingSession {
            session.cancel()
        } else {
            reconcileSharing()
        }
        updateIdleTimer()
    }

    func restartSharing() {
        guard hasSharedAllowedFolders else {
            showMessage("先在「目录」中开启至少一个目录的共享")
            return
        }
        sharingIntent = true
        defaults.set(true, forKey: intentKey)
        activeRelay = ""
        share.intent = true
        share.running = true
        share.state = "reconnecting"
        share.error = ""
        if let session = sharingSession {
            session.cancel()
        } else {
            reconcileSharing()
        }
        updateIdleTimer()
    }

    func createInvite() {
        Task {
            guard let core else { return }
            do {
                try await core.createInvite()
            } catch {
                showMessage("无法重新生成邀请，请稍后重试")
            }
        }
    }

    func resetShareRoom() {
        Task {
            guard let core else { return }
            do {
                try await core.resetShareRoom()
                await refreshPeers()
                showMessage("已重置共享房间")
            } catch {
                showMessage(friendlyPairingError(error.localizedDescription))
            }
        }
    }

    func revokePeer(_ peer: Peer) {
        Task {
            guard let core else { return }
            do {
                try await core.revokePeer(peer.id)
                await refreshPeers()
                let name = peer.name.isEmpty ? "电脑" : peer.name
                showMessage("已断开与「\(name)」的连接")
            } catch {
                showMessage(friendlyPairingError(error.localizedDescription))
            }
        }
    }

    // MARK: - Settings

    func updateDeviceName(_ raw: String) {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty {
            showMessage("设备名称不能为空")
            return
        }
        if trimmed.count > 32 {
            showMessage("设备名称不能超过 32 个字符")
            return
        }
        defaults.set(trimmed, forKey: deviceNameKey)
        deviceName = trimmed
        showMessage(share.running ? "设备名称已保存，重新连接后生效" : "设备名称已保存")
    }

    func updateThemeMode(_ mode: String) {
        guard ["system", "dark", "light"].contains(mode) else { return }
        defaults.set(mode, forKey: themeModeKey)
        themeMode = mode
    }
}

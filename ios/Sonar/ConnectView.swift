import SwiftUI
import UIKit
import CoreImage

struct ConnectView: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @State private var inviteOpen = false
    @State private var detailPeer: Peer? = nil
    @State private var confirm: ConfirmRequest? = nil

    private var sharedFolders: [FolderItem] {
        store.folders.filter { $0.allowed && $0.shared }
    }

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 12) {
                Text("连接")
                    .font(SonarFont.headlineLarge)
                    .foregroundStyle(palette.text)
                    .padding(.horizontal, 4)
                    .padding(.vertical, 4)
                    .frame(maxWidth: .infinity, alignment: .leading)

                if store.share.needsReset {
                    HStack(spacing: 10) {
                        StatusDot(color: palette.warning)
                        Text("连接信息已失效，需要重置共享房间")
                            .font(SonarFont.bodyMedium)
                            .foregroundStyle(palette.text)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        TextAction(title: "重置连接", color: palette.text) {
                            confirm = resetRequest()
                        }
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 12)
                    .background(RoundedRectangle(cornerRadius: 16, style: .continuous).fill(palette.card))
                    .overlay(
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .strokeBorder(palette.warning.opacity(0.45), lineWidth: 1)
                    )
                }

                if !store.share.running {
                    offlineHero
                } else {
                    activeHero
                }

                if store.share.online && !sharedFolders.isEmpty {
                    SectionLabel("已开放目录")
                        .padding(.top, 4)
                    sharedFoldersCard
                }
            }
            .padding(.leading, 20)
            .padding(.trailing, 20)
            .padding(.top, 14)
            .padding(.bottom, 24)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
        }
        .background(palette.background.ignoresSafeArea())
        .sheet(isPresented: $inviteOpen) {
            InviteSheet(onOpenFolders: {
                inviteOpen = false
                store.tab = 1
            })
            .environmentObject(store)
        }
        .sheet(item: $detailPeer) { peer in
            PeerDetailSheet(peer: peer)
                .environmentObject(store)
        }
        .confirmAlert($confirm)
    }

    private func resetRequest() -> ConfirmRequest {
        ConfirmRequest(
            title: "重置共享房间？",
            body: "所有已配对的电脑都会被断开并需要重新配对。目录授权和共享开关会保留。",
            confirmLabel: "重置"
        ) {
            store.resetShareRoom()
        }
    }

    private var offlineHero: some View {
        SonarCard(padding: EdgeInsets(top: 22, leading: 20, bottom: 22, trailing: 20)) {
            VStack(spacing: 0) {
                HeroArtwork(active: false)
                Text("扫描电脑二维码")
                    .font(SonarFont.headlineSmall)
                    .foregroundStyle(palette.text)
                    .multilineTextAlignment(.center)
                Spacer().frame(height: 8)
                Text(store.folders.isEmpty
                     ? "在电脑 Sonar 的「添加设备」中选择「用手机扫码」"
                     : "\(store.folders.count) 个目录已授权，扫码后选择开放哪些目录")
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.secondaryText)
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 8)
                Spacer().frame(height: 18)
                PrimaryButton(
                    title: "扫描电脑二维码",
                    icon: SonarIcons.qrCodeScanner,
                    action: { store.openScanner() }
                )
                .accessibilityIdentifier("scanButton")

                if store.folders.isEmpty {
                    Spacer().frame(height: 12)
                    Button {
                        store.tab = 1
                    } label: {
                        HStack(spacing: 10) {
                            Image(systemName: SonarIcons.folder)
                                .font(.system(size: 17, weight: .medium))
                                .foregroundStyle(palette.secondaryText)
                            Text("还没有授权目录")
                                .font(SonarFont.bodyMedium)
                                .foregroundStyle(palette.secondaryText)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            Text("去添加 ›")
                                .font(SonarFont.labelMedium)
                                .foregroundStyle(palette.text)
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)
                        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(palette.high))
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .strokeBorder(palette.borderSubtle, lineWidth: 1)
                        )
                    }
                    .buttonStyle(.plain)
                }

                if !store.share.error.isEmpty {
                    Spacer().frame(height: 12)
                    Text(store.share.error)
                        .font(SonarFont.bodySmall)
                        .foregroundStyle(palette.danger)
                        .multilineTextAlignment(.center)
                }

                Spacer().frame(height: 6)
                TextAction(title: "让电脑连接这台手机", color: palette.secondaryText) {
                    inviteOpen = true
                }
                .accessibilityIdentifier("inviteButton")
            }
            .frame(maxWidth: .infinity)
        }
    }

    private var activeHero: some View {
        let share = store.share
        let online = share.online
        let reconnecting = share.reconnecting
        let statusColor = online ? palette.success : (reconnecting ? palette.warning : palette.danger)
        let title = online ? "正在共享" : (reconnecting ? "连接中断，正在重连…" : "连接异常")
        return SonarCard(padding: EdgeInsets(top: 18, leading: 18, bottom: 18, trailing: 18)) {
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 10) {
                    if reconnecting {
                        SonarLoadingIndicator(size: 18, color: palette.warning)
                    } else {
                        StatusDot(color: statusColor, size: 9, pulsing: online)
                    }
                    Text(title)
                        .font(SonarFont.titleLarge)
                        .foregroundStyle(palette.text)
                }
                Spacer().frame(height: 6)
                Text(shareSummary(online: online, reconnecting: reconnecting))
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(online ? palette.secondaryText : statusColor)
                    .padding(.leading, 19)
                if online {
                    Text(lanSummary)
                        .font(SonarFont.bodySmall)
                        .foregroundStyle(share.lanAvailable ? palette.success : palette.secondaryText)
                        .padding(.leading, 19)
                        .padding(.top, 2)
                    if store.peers.isEmpty {
                        Spacer().frame(height: 10)
                        Text("暂无电脑接入，扫描二维码让电脑连接")
                            .font(SonarFont.bodySmall)
                            .foregroundStyle(palette.secondaryText)
                            .padding(.leading, 19)
                    } else {
                        Spacer().frame(height: 8)
                        ForEach(store.peers) { peer in
                            Button {
                                detailPeer = peer
                            } label: {
                                peerRow(peer)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                Spacer().frame(height: 14)
                actionButtons(online: online, reconnecting: reconnecting)
                Spacer().frame(height: 4)
                HStack {
                    Spacer()
                    TextAction(title: "让电脑连接这台手机", color: palette.secondaryText) {
                        inviteOpen = true
                    }
                    Spacer()
                }
            }
        }
    }

    private func shareSummary(online: Bool, reconnecting: Bool) -> String {
        if online {
            return "\(store.peers.count) 台电脑已配对 · \(sharedFolders.count) 个目录已开放"
        }
        if reconnecting {
            return "正在重新连接中转服务，请稍候"
        }
        return store.share.error.isEmpty ? "无法连接中转服务" : store.share.error
    }

    private var lanSummary: String {
        if store.share.lanAvailable {
            if store.share.lanAddr.isEmpty {
                return "局域网直连已开启"
            }
            return "局域网直连已开启 · \(store.share.lanAddr)"
        }
        return "局域网直连不可用，已配对电脑将经中转连接"
    }

    private func peerRow(_ peer: Peer) -> some View {
        HStack(spacing: 12) {
            IconBadge(icon: platformIcon(peer.platform), size: 38, iconSize: 19)
            VStack(alignment: .leading, spacing: 2) {
                Text(peer.name.isEmpty ? "电脑" : peer.name)
                    .font(SonarFont.titleSmall)
                    .foregroundStyle(palette.text)
                    .lineLimit(1)
                Text("\(platformLabel(peer.platform)) · 配对于 \(formatPairedDate(peer.pairedAt))")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.secondaryText)
                    .lineLimit(1)
                Text(peerPathLabel(peer.path))
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(peer.path == "lan" ? palette.success : (peer.path == "relay" ? palette.warning : palette.secondaryText))
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Image(systemName: SonarIcons.chevronRight)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(palette.textMuted)
        }
        .padding(.vertical, 8)
        .contentShape(Rectangle())
    }

    @ViewBuilder
    private func actionButtons(online: Bool, reconnecting: Bool) -> some View {
        if reconnecting {
            SecondaryButton(title: "停止共享") {
                showStopConfirm()
            }
            .accessibilityIdentifier("stopSharingButton")
        } else if online {
            HStack(spacing: 10) {
                SecondaryButton(title: "停止共享") {
                    showStopConfirm()
                }
                .accessibilityIdentifier("stopSharingButton")
                PrimaryButton(
                    title: "扫描新电脑",
                    icon: SonarIcons.qrCodeScanner,
                    height: 52,
                    action: { store.openScanner() }
                )
            }
        } else {
            HStack(spacing: 10) {
                PrimaryButton(title: "重试", height: 52, action: { store.restartSharing() })
                SecondaryButton(title: "停止共享") {
                    showStopConfirm()
                }
            }
        }
    }

    private func showStopConfirm() {
        confirm = ConfirmRequest(
            title: "停止共享？",
            body: "已连接的电脑将立即无法访问。已配对关系和目录授权会保留。",
            confirmLabel: "停止"
        ) {
            store.stopSharing()
        }
    }

    private var sharedFoldersCard: some View {
        let shown = Array(sharedFolders.prefix(4))
        return SonarCard(padding: EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0)) {
            VStack(spacing: 0) {
                ForEach(Array(shown.enumerated()), id: \.element.id) { index, item in
                    HStack(spacing: 12) {
                        Image(systemName: SonarIcons.folder)
                            .font(.system(size: 18, weight: .regular))
                            .foregroundStyle(palette.secondaryText)
                            .frame(width: 20, height: 20)
                        Text(item.name)
                            .font(SonarFont.bodyLarge)
                            .foregroundStyle(palette.text)
                            .lineLimit(1)
                        Spacer(minLength: 8)
                        Text("电脑可读写")
                            .font(SonarFont.bodySmall)
                            .foregroundStyle(palette.secondaryText)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 11)
                    if index < shown.count - 1 || sharedFolders.count > 4 {
                        Divider()
                            .background(palette.borderSubtle)
                            .padding(.leading, 46)
                    }
                }
                Button {
                    store.tab = 1
                } label: {
                    Text(sharedFolders.count > 4 ? "查看全部 \(sharedFolders.count) 个目录" : "管理目录")
                        .font(SonarFont.labelLarge)
                        .foregroundStyle(palette.text)
                        .frame(maxWidth: .infinity)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
    }
}

struct InviteSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @Environment(\.dismiss) private var dismiss
    @State private var confirmRegenerate: ConfirmRequest? = nil
    @State private var linkCopied = false
    let onOpenFolders: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text("让电脑连接这台手机")
                    .font(SonarFont.titleLarge)
                    .foregroundStyle(palette.text)
                Text("在电脑 Sonar 的「添加设备」中粘贴链接，或扫描二维码。")
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.secondaryText)

                if store.share.running && !store.share.url.isEmpty {
                    qrContent
                } else if store.share.running {
                    HStack(spacing: 12) {
                        SonarLoadingIndicator(size: 24, color: palette.text)
                        Text("正在连接中转服务…")
                            .font(SonarFont.bodyMedium)
                            .foregroundStyle(palette.secondaryText)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 28)
                } else {
                    idleContent
                }
            }
            .padding(.horizontal, 24)
            .padding(.top, 24)
            .padding(.bottom, 28)
        }
        .scrollBounceBehavior(.basedOnSize)
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        .confirmAlert($confirmRegenerate)
    }

    private var qrContent: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Spacer()
                QRCodeView(text: store.share.url)
                    .frame(width: 192, height: 192)
                    .padding(14)
                    .background(RoundedRectangle(cornerRadius: 20, style: .continuous).fill(Color.white))
                    .accessibilityLabel("Sonar Connect 配对二维码")
                Spacer()
            }
            .padding(.vertical, 6)

            HStack(spacing: 4) {
                Text(store.share.url)
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(palette.secondaryText)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .frame(maxWidth: .infinity, alignment: .leading)
                CopyIconButton(text: store.share.url, label: "复制链接")
            }
            .padding(.leading, 14)
            .padding(.trailing, 4)
            .padding(.vertical, 4)
            .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(palette.high))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .strokeBorder(palette.borderSubtle, lineWidth: 1)
            )

            HStack(spacing: 10) {
                PrimaryButton(title: linkCopied ? "已复制" : "复制链接", icon: linkCopied ? SonarIcons.check : nil, height: 52) {
                    copyLink()
                }
                .accessibilityIdentifier("copyInviteLinkButton")
                SecondaryButton(title: "重新生成", icon: SonarIcons.refresh, height: 52) {
                    confirmRegenerate = ConfirmRequest(
                        title: "重新生成邀请？",
                        body: "旧链接会立即失效，已配对的电脑不受影响。",
                        confirmLabel: "重新生成"
                    ) {
                        store.createInvite()
                    }
                }
            }

            HStack(spacing: 5) {
                Image(systemName: SonarIcons.lock)
                    .font(.system(size: 11))
                    .foregroundStyle(palette.secondaryText)
                Text("端到端加密 · 链接在重新生成前持续有效")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.secondaryText)
            }
            .frame(maxWidth: .infinity)
            .padding(.top, 2)
        }
    }

    private var idleContent: some View {
        VStack(alignment: .leading, spacing: 12) {
            if !store.share.error.isEmpty {
                Text(store.share.error)
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.danger)
            }
            let hasSharedFolder = store.folders.contains { $0.allowed && $0.shared }
            if !hasSharedFolder {
                Text("还没有开启共享的目录，请先在「目录」中添加目录并打开共享开关。")
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.warning)
                PrimaryButton(title: "去目录开启") {
                    dismiss()
                    onOpenFolders()
                }
            } else {
                Text("开启共享后，手机会生成二维码和链接，供电脑粘贴或扫描。")
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.secondaryText)
                PrimaryButton(title: "开启并显示二维码") {
                    Task { await store.startSharing() }
                }
            }
        }
    }

    private func copyLink() {
        UIPasteboard.general.string = store.share.url
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        linkCopied = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.4) {
            linkCopied = false
        }
    }
}

struct QRCodeView: View {
    let text: String

    var body: some View {
        if let image = makeQRImage() {
            Image(uiImage: image)
                .interpolation(.none)
                .resizable()
                .scaledToFit()
        } else {
            Image(systemName: SonarIcons.qrCodeScanner)
                .resizable()
                .scaledToFit()
                .foregroundStyle(Color.black)
        }
    }

    private func makeQRImage() -> UIImage? {
        let data = Data(text.utf8)
        guard let filter = CIFilter(name: "CIQRCodeGenerator") else { return nil }
        filter.setValue(data, forKey: "inputMessage")
        filter.setValue("M", forKey: "inputCorrectionLevel")
        guard let output = filter.outputImage else { return nil }
        let transformed = output.transformed(by: CGAffineTransform(scaleX: 8, y: 8))
        let context = CIContext(options: nil)
        guard let cgImage = context.createCGImage(transformed, from: transformed.extent) else { return nil }
        return UIImage(cgImage: cgImage)
    }
}

struct PeerDetailSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @Environment(\.dismiss) private var dismiss
    @State private var confirmRevoke: ConfirmRequest? = nil
    let peer: Peer

    private var displayName: String {
        peer.name.isEmpty ? "电脑" : peer.name
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack(spacing: 14) {
                    IconBadge(icon: platformIcon(peer.platform), size: 52, iconSize: 24)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(displayName)
                            .font(SonarFont.titleLarge)
                            .foregroundStyle(palette.text)
                            .lineLimit(1)
                        Text(platformLabel(peer.platform))
                            .font(SonarFont.bodyMedium)
                            .foregroundStyle(palette.secondaryText)
                    }
                }

                SonarCard(padding: EdgeInsets(top: 14, leading: 14, bottom: 14, trailing: 14)) {
                    VStack(spacing: 0) {
                        infoRow("平台", platformLabel(peer.platform))
                        Divider().background(palette.borderSubtle).padding(.vertical, 10)
                        infoRow("配对于", formatPairedDate(peer.pairedAt))
                        Divider().background(palette.borderSubtle).padding(.vertical, 10)
                        infoRow("连接方式", connectionLabel)
                        Divider().background(palette.borderSubtle).padding(.vertical, 10)
                        HStack(alignment: .center) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("设备指纹")
                                    .font(SonarFont.bodySmall)
                                    .foregroundStyle(palette.textMuted)
                                Text(peer.id)
                                    .font(.system(size: 12, design: .monospaced))
                                    .foregroundStyle(palette.secondaryText)
                                    .textSelection(.enabled)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            CopyIconButton(text: peer.id, label: "复制指纹")
                        }
                    }
                }

                Button {
                    confirmRevoke = ConfirmRequest(
                        title: "断开与「\(displayName)」的连接？",
                        body: "之后该电脑需要重新扫码或粘贴链接才能再次访问。",
                        confirmLabel: "断开连接"
                    ) {
                        store.revokePeer(peer)
                        dismiss()
                    }
                } label: {
                    Text("断开连接")
                        .font(SonarFont.labelLarge)
                        .foregroundStyle(palette.onDanger)
                        .frame(maxWidth: .infinity)
                        .frame(height: 52)
                        .background(Capsule(style: .continuous).fill(palette.danger))
                }
                .buttonStyle(.plain)

                Text("断开后，该电脑需要重新扫码或粘贴链接才能访问这台手机。")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.secondaryText)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity)
            }
            .padding(.horizontal, 24)
            .padding(.top, 24)
            .padding(.bottom, 28)
        }
        .scrollBounceBehavior(.basedOnSize)
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        .confirmAlert($confirmRevoke)
    }

    private var connectionLabel: String {
        let base = peerPathLabel(peer.path)
        if peer.path == "lan" && !peer.address.isEmpty {
            return base + " · " + peer.address
        }
        return base
    }

    private func infoRow(_ label: String, _ value: String) -> some View {
        HStack {
            Text(label)
                .font(SonarFont.bodyMedium)
                .foregroundStyle(palette.secondaryText)
            Spacer(minLength: 12)
            Text(value)
                .font(SonarFont.bodyMedium)
                .foregroundStyle(palette.text)
                .multilineTextAlignment(.trailing)
        }
    }
}

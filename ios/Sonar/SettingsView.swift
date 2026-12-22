import SwiftUI
import UIKit

struct SettingsView: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @State private var deviceNameOpen = false
    @State private var themeOpen = false
    @State private var detailPeer: Peer? = nil
    @State private var confirm: ConfirmRequest? = nil
    @State private var copiedVersion = false

    private var versionName: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0.4.0"
    }

    private var versionBuild: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "1"
    }

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 12) {
                Text("设置")
                    .font(SonarFont.headlineLarge)
                    .foregroundStyle(palette.text)
                    .padding(.horizontal, 4)
                    .padding(.vertical, 4)
                    .frame(maxWidth: .infinity, alignment: .leading)

                SectionLabel("设备")
                SonarCard(padding: EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0)) {
                    SettingRow(title: "设备名称", value: store.deviceName) {
                        deviceNameOpen = true
                    }
                }

                SectionLabel("已配对电脑（\(store.peers.count)）")
                if store.peers.isEmpty {
                    SonarCard {
                        Text("还没有已配对的电脑。在电脑上添加设备并扫码后，这里会出现它。")
                            .font(SonarFont.bodyMedium)
                            .foregroundStyle(palette.secondaryText)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                } else {
                    SonarCard(padding: EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0)) {
                        VStack(spacing: 0) {
                            ForEach(Array(store.peers.enumerated()), id: \.element.id) { index, peer in
                                Button {
                                    detailPeer = peer
                                } label: {
                                    peerRow(peer)
                                }
                                .buttonStyle(.plain)
                                if index < store.peers.count - 1 {
                                    Divider()
                                        .background(palette.borderSubtle)
                                        .padding(.leading, 64)
                                }
                            }
                        }
                    }
                }

                SectionLabel("Sonar Connect")
                SonarCard(padding: EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0)) {
                    VStack(spacing: 0) {
                        SettingRow(title: "中转服务", value: "connect.mysonar.app")
                        Divider().background(palette.borderSubtle)
                        SettingRow(title: "重置共享房间", titleColor: palette.danger) {
                            confirm = ConfirmRequest(
                                title: "重置共享房间？",
                                body: "所有已配对的电脑都会被断开并需要重新配对。目录授权和共享开关会保留。",
                                confirmLabel: "重置"
                            ) {
                                store.resetShareRoom()
                            }
                        }
                    }
                }
                Text("重置后所有已配对的电脑都会被断开并需要重新配对，目录授权和共享开关会保留。")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.textMuted)
                    .padding(.horizontal, 4)
                    .frame(maxWidth: .infinity, alignment: .leading)

                SectionLabel("外观")
                SonarCard(padding: EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0)) {
                    SettingRow(title: "外观", value: store.themeLabel) {
                        themeOpen = true
                    }
                }

                SectionLabel("关于")
                SonarCard(padding: EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0)) {
                    VStack(spacing: 0) {
                        SettingRow(title: "版本", value: copiedVersion ? "已复制" : versionName) {
                            UIPasteboard.general.string = "Sonar iOS \(versionName) (\(versionBuild))"
                            UINotificationFeedbackGenerator().notificationOccurred(.success)
                            copiedVersion = true
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.4) {
                                copiedVersion = false
                            }
                        }
                        Divider().background(palette.borderSubtle)
                        SettingRow(title: "隐私政策") {
                            guard let url = URL(string: "https://github.com/11ucas/Sonar/blob/main/docs/privacy.md") else {
                                return
                            }
                            UIApplication.shared.open(url, options: [:]) { success in
                                if !success {
                                    Task { @MainActor in
                                        store.showMessage("无法打开浏览器")
                                    }
                                }
                            }
                        }
                    }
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
        .sheet(isPresented: $deviceNameOpen) {
            DeviceNameSheet()
                .environmentObject(store)
        }
        .sheet(isPresented: $themeOpen) {
            ThemeModeSheet()
                .environmentObject(store)
        }
        .sheet(item: $detailPeer) { peer in
            PeerDetailSheet(peer: peer)
                .environmentObject(store)
        }
        .confirmAlert($confirm)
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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .contentShape(Rectangle())
    }
}

private struct SettingRow: View {
    @Environment(\.sonarPalette) private var palette
    let title: String
    var value: String? = nil
    var titleColor: Color? = nil
    var action: (() -> Void)? = nil

    var body: some View {
        if let action {
            Button(action: action) {
                row
            }
            .buttonStyle(.plain)
        } else {
            row
        }
    }

    private var row: some View {
        HStack(spacing: 12) {
            Text(title)
                .font(SonarFont.bodyLarge)
                .foregroundStyle(titleColor ?? palette.text)
                .frame(maxWidth: .infinity, alignment: .leading)
            if let value {
                Text(value)
                    .font(SonarFont.bodyMedium)
                    .foregroundStyle(palette.secondaryText)
                    .lineLimit(1)
                    .padding(.leading, 8)
            }
            if action != nil {
                Image(systemName: SonarIcons.chevronRight)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(palette.textMuted)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 15)
        .contentShape(Rectangle())
    }
}

struct DeviceNameSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @Environment(\.dismiss) private var dismiss
    @State private var value: String = ""
    @FocusState private var focused: Bool

    private var trimmed: String {
        value.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var valid: Bool {
        !trimmed.isEmpty && trimmed.count <= 32
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("设备名称")
                .font(SonarFont.titleLarge)
                .foregroundStyle(palette.text)
            VStack(alignment: .leading, spacing: 6) {
                TextField("名称", text: $value)
                    .font(SonarFont.bodyLarge)
                    .foregroundStyle(palette.text)
                    .focused($focused)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 13)
                    .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(palette.input))
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .strokeBorder(palette.border, lineWidth: 1)
                    )
                    .onChange(of: value) { _, newValue in
                        if newValue.count > 32 {
                            value = String(newValue.prefix(32))
                        }
                    }
                Text("电脑上会显示这个名称 · 默认「\(SonarStore.defaultDeviceName)」")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.secondaryText)
            }
            PrimaryButton(title: "保存", enabled: valid) {
                store.updateDeviceName(trimmed)
                dismiss()
            }
            .padding(.top, 4)
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.medium])
        .presentationDragIndicator(.visible)
        .onAppear {
            value = store.deviceName
            focused = true
        }
    }
}

struct ThemeModeSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @Environment(\.dismiss) private var dismiss

    private let options: [(String, String)] = [
        ("system", "跟随系统"),
        ("dark", "深色"),
        ("light", "浅色")
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("外观")
                .font(SonarFont.titleLarge)
                .foregroundStyle(palette.text)
                .padding(.bottom, 6)
            ForEach(Array(options.enumerated()), id: \.offset) { _, option in
                let mode = option.0
                let label = option.1
                let selected = store.themeMode == mode
                Button {
                    store.updateThemeMode(mode)
                    dismiss()
                } label: {
                    HStack(spacing: 8) {
                        Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                            .font(.system(size: 20, weight: .regular))
                            .foregroundStyle(selected ? palette.text : palette.textMuted)
                        Text(label)
                            .font(SonarFont.bodyLarge)
                            .foregroundStyle(palette.text)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        if selected {
                            Image(systemName: SonarIcons.check)
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundStyle(palette.text)
                        }
                    }
                    .padding(.horizontal, 6)
                    .padding(.vertical, 10)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 24)
        .padding(.top, 24)
        .padding(.bottom, 28)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.medium])
        .presentationDragIndicator(.visible)
    }
}

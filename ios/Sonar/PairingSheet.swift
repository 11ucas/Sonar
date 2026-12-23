import SwiftUI
import UniformTypeIdentifiers

struct PairingSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @State private var showPicker = false

    var body: some View {
        Group {
            if let pending = store.pendingPairing {
                content(pending)
                    .interactiveDismissDisabled(pending.phase == .starting || pending.phase == .waiting || pending.phase == .connected)
            } else {
                Color.clear
            }
        }
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        .fileImporter(
            isPresented: $showPicker,
            allowedContentTypes: [.folder],
            allowsMultipleSelection: false
        ) { result in
            switch result {
            case .success(let urls):
                if let url = urls.first {
                    store.addFolder(url: url, selectForPairing: true)
                }
            case .failure(let error):
                if (error as NSError).code != NSUserCancelledError {
                    let text = friendlyFolderError(error.localizedDescription)
                    if store.pendingPairing != nil {
                        store.pairingNotice = text
                    } else {
                        store.showMessage(text)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func content(_ pending: PendingPairing) -> some View {
        switch pending.phase {
        case .choosing:
            choosingContent(pending)
        case .starting:
            progressContent(title: "正在开启共享…", subtitle: "正在准备可共享的目录")
        case .waiting:
            progressContent(title: "等待电脑接入…", subtitle: "邀请已加密发送给电脑")
        case .connected:
            connectedContent(pending)
        case .failed:
            failedContent(pending)
        }
    }

    private var allowedFolders: [FolderItem] {
        store.folders.filter { $0.allowed }
    }

    private func choosingContent(_ pending: PendingPairing) -> some View {
        let selectedCount = pending.selected.count
        let notice = store.pairingNotice.isEmpty ? pending.error : store.pairingNotice
        return ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 12) {
                    IconBadge(icon: platformIcon(pending.request.platform), size: 48, iconSize: 24)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("允许「\(pending.request.deviceName)」访问这台手机？")
                            .font(SonarFont.titleLarge)
                            .foregroundStyle(palette.text)
                            .lineLimit(2)
                        HStack(spacing: 4) {
                            Image(systemName: SonarIcons.lock)
                                .font(.system(size: 11))
                                .foregroundStyle(palette.secondaryText)
                            Text("\(platformLabel(pending.request.platform)) · 端到端加密")
                                .font(SonarFont.bodySmall)
                                .foregroundStyle(palette.secondaryText)
                        }
                    }
                }

                HStack {
                    SectionLabel("允许访问的目录")
                    Spacer()
                    Text("\(selectedCount) 个已选")
                        .font(SonarFont.bodySmall)
                        .foregroundStyle(palette.secondaryText)
                        .padding(.horizontal, 4)
                }
                .padding(.top, 4)

                VStack(spacing: 0) {
                    if allowedFolders.isEmpty {
                        VStack(spacing: 10) {
                            Text("还没有可共享的目录")
                                .font(SonarFont.titleSmall)
                                .foregroundStyle(palette.text)
                            Text("选择手机上的文件夹，授权后再允许电脑访问。")
                                .font(SonarFont.bodySmall)
                                .foregroundStyle(palette.secondaryText)
                                .multilineTextAlignment(.center)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(20)
                    } else {
                        ForEach(Array(allowedFolders.enumerated()), id: \.element.id) { index, item in
                            HStack(spacing: 12) {
                                Image(systemName: SonarIcons.folder)
                                    .font(.system(size: 19, weight: .regular))
                                    .foregroundStyle(palette.secondaryText)
                                    .frame(width: 22, height: 22)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(item.name)
                                        .font(.system(size: 16, weight: .medium))
                                        .foregroundStyle(palette.text)
                                        .lineLimit(1)
                                    Text(item.location)
                                        .font(SonarFont.bodySmall)
                                        .foregroundStyle(palette.secondaryText)
                                        .lineLimit(1)
                                }
                                .frame(maxWidth: .infinity, alignment: .leading)
                                Toggle("", isOn: Binding(
                                    get: { store.pendingPairing?.selected.contains(item.id) ?? false },
                                    set: { store.togglePairingFolder(item, selected: $0) }
                                ))
                                .labelsHidden()
                                .tint(palette.text)
                                .accessibilityLabel("允许电脑访问 \(item.name)")
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 10)
                            if index < allowedFolders.count - 1 {
                                Divider()
                                    .background(palette.borderSubtle)
                                    .padding(.leading, 48)
                            }
                        }
                    }
                    Divider().background(palette.borderSubtle)
                    Button {
                        showPicker = true
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: SonarIcons.add)
                                .font(.system(size: 18, weight: .medium))
                                .foregroundStyle(palette.secondaryText)
                                .frame(width: 22, height: 22)
                            Text(allowedFolders.isEmpty ? "选择手机目录" : "添加其他目录")
                                .font(SonarFont.bodyLarge)
                                .foregroundStyle(palette.text)
                            Spacer()
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 13)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
                .background(RoundedRectangle(cornerRadius: 18, style: .continuous).fill(palette.high))
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .strokeBorder(palette.borderSubtle, lineWidth: 1)
                )

                Text("电脑只能访问此处开启的目录，可随时在设置中断开。")
                    .font(SonarFont.bodySmall)
                    .foregroundStyle(palette.secondaryText)
                    .padding(.horizontal, 4)

                if !notice.isEmpty {
                    Text(notice)
                        .font(SonarFont.bodyMedium)
                        .foregroundStyle(palette.danger)
                        .padding(.horizontal, 4)
                }

                PrimaryButton(title: "允许访问", enabled: selectedCount > 0) {
                    store.confirmPairing()
                }
                .accessibilityIdentifier("allowAccessButton")

                TextAction(title: "取消", color: palette.text) {
                    store.cancelPendingPairing()
                }
                .frame(maxWidth: .infinity)
            }
            .padding(.horizontal, 24)
            .padding(.top, 24)
            .padding(.bottom, 28)
        }
        .scrollBounceBehavior(.basedOnSize)
    }

    private func progressContent(title: String, subtitle: String) -> some View {
        VStack(spacing: 10) {
            SonarLoadingIndicator(size: 48, color: palette.text)
            Text(title)
                .font(SonarFont.titleMedium)
                .foregroundStyle(palette.text)
                .multilineTextAlignment(.center)
            Text(subtitle)
                .font(SonarFont.bodySmall)
                .foregroundStyle(palette.secondaryText)
                .multilineTextAlignment(.center)
            Spacer().frame(height: 4)
            TextAction(title: "取消", color: palette.text) {
                store.cancelPendingPairing()
            }
        }
        .padding(.vertical, 34)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        .padding(.horizontal, 24)
    }

    private func connectedContent(_ pending: PendingPairing) -> some View {
        let count = pending.selected.count
        let label = count == 1 ? "1 个目录" : "\(count) 个目录"
        return VStack(spacing: 10) {
            Circle()
                .fill(palette.success.opacity(0.16))
                .frame(width: 64, height: 64)
                .overlay(
                    Image(systemName: SonarIcons.check)
                        .font(.system(size: 30, weight: .semibold))
                        .foregroundStyle(palette.success)
                )
            Text("已连接「\(pending.request.deviceName)」")
                .font(SonarFont.titleLarge)
                .foregroundStyle(palette.text)
                .multilineTextAlignment(.center)
            Text("电脑现在可以访问 \(label)")
                .font(SonarFont.bodyMedium)
                .foregroundStyle(palette.secondaryText)
                .multilineTextAlignment(.center)
        }
        .padding(.vertical, 44)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        .padding(.horizontal, 24)
    }

    private func failedContent(_ pending: PendingPairing) -> some View {
        VStack(spacing: 10) {
            Circle()
                .fill(palette.danger.opacity(0.16))
                .frame(width: 56, height: 56)
                .overlay(
                    Image(systemName: SonarIcons.errorOutline)
                        .font(.system(size: 28, weight: .regular))
                        .foregroundStyle(palette.danger)
                )
            Text(pending.expired ? "二维码已过期" : "连接失败")
                .font(SonarFont.titleLarge)
                .foregroundStyle(palette.text)
                .multilineTextAlignment(.center)
            Text(pending.error.isEmpty ? "请稍后重试" : pending.error)
                .font(SonarFont.bodyMedium)
                .foregroundStyle(palette.secondaryText)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 6)
            Spacer().frame(height: 2)
            if pending.expired {
                PrimaryButton(title: "重新扫描") {
                    store.rescanAfterPairing()
                }
                TextAction(title: "取消", color: palette.text) {
                    store.cancelPendingPairing()
                }
                .frame(maxWidth: .infinity)
            } else {
                PrimaryButton(title: "重试") {
                    store.confirmPairing()
                }
                TextAction(title: "返回修改", color: palette.text) {
                    store.editPendingPairing()
                }
                TextAction(title: "取消", color: palette.text) {
                    store.cancelPendingPairing()
                }
            }
        }
        .padding(.horizontal, 24)
        .padding(.top, 44)
        .padding(.bottom, 28)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
    }
}

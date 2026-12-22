import SwiftUI
import UniformTypeIdentifiers

struct FoldersView: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @State private var showPicker = false
    @State private var reauthTarget: FolderItem? = nil
    @State private var renameTarget: FolderItem? = nil
    @State private var confirm: ConfirmRequest? = nil

    private var allowedCount: Int {
        store.folders.filter { $0.allowed }.count
    }

    private var sharedCount: Int {
        store.folders.filter { $0.allowed && $0.shared }.count
    }

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 12) {
                HStack(alignment: .center) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("目录")
                            .font(SonarFont.headlineLarge)
                            .foregroundStyle(palette.text)
                        Text("已授权 \(allowedCount) 个 · 已共享 \(sharedCount) 个")
                            .font(SonarFont.bodyMedium)
                            .foregroundStyle(palette.secondaryText)
                    }
                    Spacer()
                    Button {
                        reauthTarget = nil
                        showPicker = true
                    } label: {
                        Image(systemName: SonarIcons.add)
                            .font(.system(size: 20, weight: .medium))
                            .foregroundStyle(palette.text)
                            .frame(width: 44, height: 44)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("添加目录")
                    .accessibilityIdentifier("addFolderButton")
                }

                if store.folders.isEmpty {
                    SonarCard {
                        VStack(spacing: 10) {
                            IconBadge(icon: SonarIcons.folderOpen, size: 56, iconSize: 26, tint: palette.secondaryText)
                            Text("还没有授权目录")
                                .font(SonarFont.titleMedium)
                                .foregroundStyle(palette.text)
                            Text("选择手机上的文件夹，授权后可按需共享给已连接的电脑。")
                                .font(SonarFont.bodyMedium)
                                .foregroundStyle(palette.secondaryText)
                                .multilineTextAlignment(.center)
                            Button {
                                reauthTarget = nil
                                showPicker = true
                            } label: {
                                Text("选择目录")
                                    .font(SonarFont.labelLarge)
                                    .foregroundStyle(palette.onPrimary)
                                    .padding(.horizontal, 24)
                                    .padding(.vertical, 10)
                                    .background(Capsule().fill(palette.primary))
                            }
                            .buttonStyle(.plain)
                            .padding(.top, 6)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.horizontal, 24)
                        .padding(.vertical, 32)
                    }
                } else {
                    ForEach(store.folders) { item in
                        FolderCard(
                            item: item,
                            onShareChange: { enabled in
                                store.setFolderShared(item, enabled: enabled)
                            },
                            onReauthorize: {
                                reauthTarget = item
                                showPicker = true
                            },
                            onRename: {
                                renameTarget = item
                            },
                            onRemove: {
                                confirm = ConfirmRequest(
                                    title: "移除「\(item.name)」？",
                                    body: "电脑将立即无法访问该目录，系统授权会一并释放。",
                                    confirmLabel: "移除"
                                ) {
                                    store.removeFolder(item)
                                }
                            }
                        )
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
        .scrollDismissesKeyboard(.interactively)
        .background(palette.background.ignoresSafeArea())
        .fileImporter(
            isPresented: $showPicker,
            allowedContentTypes: [.folder],
            allowsMultipleSelection: false
        ) { result in
            let target = reauthTarget
            reauthTarget = nil
            switch result {
            case .success(let urls):
                guard let url = urls.first else { return }
                if let target {
                    store.reauthorizeFolder(target, url: url)
                } else {
                    store.addFolder(url: url, selectForPairing: false)
                }
            case .failure(let error):
                if (error as NSError).code != NSUserCancelledError {
                    store.showMessage(friendlyFolderError(error.localizedDescription))
                }
            }
        }
        .sheet(item: $renameTarget) { folder in
            RenameFolderSheet(folder: folder)
                .environmentObject(store)
        }
        .confirmAlert($confirm)
    }
}

private struct FolderCard: View {
    @Environment(\.sonarPalette) private var palette
    let item: FolderItem
    let onShareChange: (Bool) -> Void
    let onReauthorize: () -> Void
    let onRename: () -> Void
    let onRemove: () -> Void

    private var statusColor: Color {
        if !item.allowed { return palette.warning }
        return item.shared ? palette.success : palette.textMuted
    }

    private var statusText: String {
        if !item.allowed { return "授权已失效 · 点此重新授权" }
        return item.shared ? "电脑可读写" : "未共享"
    }

    var body: some View {
        SonarCard(
            padding: EdgeInsets(top: 10, leading: 14, bottom: 10, trailing: 4),
            action: item.allowed ? nil : onReauthorize
        ) {
            HStack(spacing: 12) {
                IconBadge(
                    icon: SonarIcons.folder,
                    size: 42,
                    iconSize: 20,
                    tint: item.allowed ? palette.text : palette.textMuted
                )
                VStack(alignment: .leading, spacing: 2) {
                    Text(item.name)
                        .font(.system(size: 16, weight: .medium))
                        .foregroundStyle(palette.text)
                        .lineLimit(1)
                    HStack(spacing: 5) {
                        StatusDot(color: statusColor, size: 6)
                        Text(statusText)
                            .font(SonarFont.bodySmall)
                            .foregroundStyle(palette.secondaryText)
                            .lineLimit(1)
                    }
                    Text(item.location)
                        .font(SonarFont.bodySmall)
                        .foregroundStyle(palette.textMuted)
                        .lineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                if item.allowed {
                    Toggle("", isOn: Binding(get: { item.shared }, set: onShareChange))
                        .labelsHidden()
                        .tint(palette.text)
                        .accessibilityLabel("允许电脑访问 \(item.name)")
                    Menu {
                        Button("重命名") { onRename() }
                        if !item.isBuiltIn {
                            Button("移除目录", role: .destructive) { onRemove() }
                        }
                    } label: {
                        Image(systemName: SonarIcons.more)
                            .font(.system(size: 18, weight: .medium))
                            .foregroundStyle(palette.text)
                            .frame(width: 40, height: 44)
                            .contentShape(Rectangle())
                    }
                    .accessibilityLabel("更多操作")
                } else {
                    Image(systemName: SonarIcons.chevronRight)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(palette.textMuted)
                        .padding(.trailing, 10)
                }
            }
        }
    }
}

struct RenameFolderSheet: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.sonarPalette) private var palette
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focused: Bool
    let folder: FolderItem
    @State private var value: String

    init(folder: FolderItem) {
        self.folder = folder
        _value = State(initialValue: folder.name)
    }

    private var validation: FolderAliasValidation {
        validateFolderAlias(value, currentName: folder.name)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("重命名目录")
                .font(SonarFont.titleLarge)
                .foregroundStyle(palette.text)
            VStack(alignment: .leading, spacing: 6) {
                TextField("目录名称", text: $value)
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
                if let message = validation.message {
                    Text(message)
                        .font(SonarFont.bodySmall)
                        .foregroundStyle(palette.danger)
                }
            }
            HStack {
                TextAction(title: "取消", color: palette.secondaryText) {
                    dismiss()
                }
                Spacer()
                TextAction(
                    title: "保存",
                    color: validation.valid ? palette.text : palette.textMuted,
                    enabled: validation.valid
                ) {
                    store.renameFolder(folder, newName: validation.trimmed)
                    dismiss()
                }
            }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(palette.background.ignoresSafeArea())
        .presentationDetents([.medium])
        .presentationDragIndicator(.visible)
        .onAppear {
            focused = true
        }
    }
}

import SwiftUI

@main
struct SonarApp: App {
    @StateObject private var store = SonarStore()

    init() {
        SonarUI.configureAppearance()
    }

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(store)
        }
    }
}

struct RootView: View {
    @EnvironmentObject private var store: SonarStore
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.colorScheme) private var colorScheme

    private var palette: SonarPalette {
        switch store.themeMode {
        case "dark": return SonarPalette.forScheme(.dark)
        case "light": return SonarPalette.forScheme(.light)
        default: return SonarPalette.forScheme(colorScheme)
        }
    }

    var body: some View {
        TabView(selection: $store.tab) {
            ConnectView()
                .tabItem {
                    Label("连接", systemImage: SonarIcons.qrCodeScanner)
                }
                .tag(0)
            FoldersView()
                .tabItem {
                    Label("目录", systemImage: SonarIcons.folder)
                }
                .tag(1)
            SettingsView()
                .tabItem {
                    Label("设置", systemImage: SonarIcons.settings)
                }
                .tag(2)
        }
        .tint(palette.text)
        .environment(\.sonarPalette, palette)
        .background(palette.background.ignoresSafeArea())
        .overlay(alignment: .bottom) {
            if let message = store.message {
                Text(message)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(palette.background)
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(Capsule(style: .continuous).fill(palette.text))
                    .shadow(color: Color.black.opacity(0.18), radius: 10, y: 3)
                    .padding(.horizontal, 24)
                    .padding(.bottom, 72)
                    .allowsHitTesting(false)
                    .transition(.opacity.combined(with: .move(edge: .bottom)))
                    .accessibilityIdentifier("toastMessage")
            }
        }
        .animation(.easeInOut(duration: 0.2), value: store.message)
        .sheet(item: $store.pendingPairing, onDismiss: {
            store.pairingSheetDismissed()
        }) { _ in
            PairingSheet()
                .environmentObject(store)
                .environment(\.sonarPalette, palette)
        }
        .fullScreenCover(isPresented: $store.scannerPresented, onDismiss: {
            store.scannerDidDismiss()
        }) {
            ScannerScreen()
                .environmentObject(store)
        }
        .onChange(of: scenePhase) { _, phase in
            store.handleScenePhase(phase)
        }
        .task {
            await store.bootstrap()
        }
        .preferredColorScheme(store.preferredColorScheme)
    }
}

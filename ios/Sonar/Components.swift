import SwiftUI
import UIKit

struct SonarCard<Content: View>: View {
    @Environment(\.sonarPalette) private var palette
    private let padding: EdgeInsets
    private let action: (() -> Void)?
    private let content: Content

    init(
        padding: EdgeInsets = EdgeInsets(top: 16, leading: 16, bottom: 16, trailing: 16),
        action: (() -> Void)? = nil,
        @ViewBuilder content: () -> Content
    ) {
        self.padding = padding
        self.action = action
        self.content = content()
    }

    var body: some View {
        if let action {
            Button(action: action) { card }
                .buttonStyle(.plain)
                .accessibilityAddTraits(.isButton)
        } else {
            card
        }
    }

    private var card: some View {
        content
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .padding(padding)
            .background(RoundedRectangle(cornerRadius: 20, style: .continuous).fill(palette.card))
            .overlay(
                RoundedRectangle(cornerRadius: 20, style: .continuous)
                    .strokeBorder(palette.borderSubtle, lineWidth: 1)
            )
    }
}

struct SectionLabel: View {
    @Environment(\.sonarPalette) private var palette
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text)
            .font(SonarFont.labelSmall)
            .tracking(0.6)
            .foregroundStyle(palette.textMuted)
            .padding(.horizontal, 4)
    }
}

struct StatusDot: View {
    let color: Color
    var size: CGFloat = 8
    var pulsing: Bool = false

    var body: some View {
        if pulsing {
            TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { context in
                let phase = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 2.2) / 2.2
                let alpha = 0.35 + 0.65 * (0.5 - 0.5 * cos(phase * .pi * 2))
                Circle()
                    .fill(color.opacity(alpha))
                    .frame(width: size, height: size)
            }
            .frame(width: size, height: size)
        } else {
            Circle()
                .fill(color)
                .frame(width: size, height: size)
        }
    }
}

struct SonarLoadingIndicator: View {
    var size: CGFloat = 24
    var color: Color

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 60.0)) { context in
            let t = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 0.98) / 0.98
            let lineWidth = max(size * 0.12, 1.6)
            ZStack {
                Circle()
                    .stroke(color.opacity(0.2), lineWidth: lineWidth)
                Circle()
                    .trim(from: 0, to: 0.78)
                    .stroke(color, style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))
                    .rotationEffect(.degrees(t * 360))
            }
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

struct PrimaryButton: View {
    @Environment(\.sonarPalette) private var palette
    let title: String
    var icon: String? = nil
    var loading: Bool = false
    var enabled: Bool = true
    var height: CGFloat = 56
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 10) {
                if loading {
                    SonarLoadingIndicator(size: 20, color: palette.onPrimary)
                } else if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 19, weight: .medium))
                        .frame(width: 20, height: 20)
                }
                Text(title)
                    .font(SonarFont.labelLarge)
                    .lineLimit(1)
            }
            .foregroundStyle(enabled && !loading ? palette.onPrimary : palette.textMuted)
            .frame(maxWidth: .infinity)
            .frame(height: height)
            .background(
                Capsule(style: .continuous)
                    .fill(enabled && !loading ? palette.primary : palette.highest)
            )
        }
        .buttonStyle(.plain)
        .disabled(!enabled || loading)
        .accessibilityAddTraits(.isButton)
    }
}

struct SecondaryButton: View {
    @Environment(\.sonarPalette) private var palette
    let title: String
    var icon: String? = nil
    var enabled: Bool = true
    var height: CGFloat = 52
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 17, weight: .medium))
                }
                Text(title)
                    .font(SonarFont.labelLarge)
                    .lineLimit(1)
            }
            .foregroundStyle(enabled ? palette.text : palette.textMuted)
            .frame(maxWidth: .infinity)
            .frame(height: height)
            .background(
                Capsule(style: .continuous)
                    .strokeBorder(palette.border, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .accessibilityAddTraits(.isButton)
    }
}

struct TextAction: View {
    @Environment(\.sonarPalette) private var palette
    let title: String
    var color: Color? = nil
    var enabled: Bool = true
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(SonarFont.labelLarge)
                .foregroundStyle(enabled ? (color ?? palette.text) : palette.textMuted)
                .padding(.horizontal, 8)
                .padding(.vertical, 10)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .accessibilityAddTraits(.isButton)
    }
}

struct IconBadge: View {
    @Environment(\.sonarPalette) private var palette
    let icon: String
    var size: CGFloat = 44
    var iconSize: CGFloat = 22
    var tint: Color? = nil

    var body: some View {
        RoundedRectangle(cornerRadius: 14, style: .continuous)
            .fill(palette.high)
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .strokeBorder(palette.borderSubtle, lineWidth: 1)
            )
            .frame(width: size, height: size)
            .overlay(
                Image(systemName: icon)
                    .font(.system(size: iconSize * 0.86, weight: .medium))
                    .foregroundStyle(tint ?? palette.text)
            )
            .accessibilityHidden(true)
    }
}

struct HeroArtwork: View {
    @Environment(\.sonarPalette) private var palette
    let active: Bool
    var size: CGFloat = 188

    var body: some View {
        ZStack {
            TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { context in
                let progress = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 3.4) / 3.4
                Canvas { canvas, canvasSize in
                    let center = CGPoint(x: canvasSize.width / 2, y: canvasSize.height / 2)
                    let maxRadius = min(canvasSize.width, canvasSize.height) / 2
                    let ringColor = active ? palette.success : palette.secondaryText
                    for index in 0..<3 {
                        let fraction = (progress + Double(index) / 3.0).truncatingRemainder(dividingBy: 1.0)
                        let radius = maxRadius * (0.32 + 0.68 * fraction)
                        let alpha = (1 - fraction) * (active ? 0.34 : 0.16)
                        let rect = CGRect(
                            x: center.x - radius,
                            y: center.y - radius,
                            width: radius * 2,
                            height: radius * 2
                        )
                        canvas.stroke(
                            Path(ellipseIn: rect),
                            with: .color(ringColor.opacity(alpha)),
                            lineWidth: 1.2
                        )
                    }
                }
            }
            .frame(width: size, height: size)

            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .fill(palette.high)
                .overlay(
                    RoundedRectangle(cornerRadius: 24, style: .continuous)
                        .strokeBorder(palette.border, lineWidth: 1)
                )
                .frame(width: 72, height: 72)
                .overlay(
                    Image(systemName: active ? SonarIcons.devices : SonarIcons.qrCodeScanner)
                        .font(.system(size: 28, weight: .medium))
                        .foregroundStyle(active ? palette.success : palette.text)
                )
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

struct CopyIconButton: View {
    @Environment(\.sonarPalette) private var palette
    let text: String
    let label: String
    var iconSize: CGFloat = 18
    @State private var copied = false

    var body: some View {
        Button {
            UIPasteboard.general.string = text
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            copied = true
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.4) {
                copied = false
            }
        } label: {
            Image(systemName: copied ? SonarIcons.check : SonarIcons.copy)
                .font(.system(size: iconSize, weight: .medium))
                .foregroundStyle(palette.text)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }
}

struct ConfirmRequest: Identifiable {
    let id = UUID()
    let title: String
    let body: String
    let confirmLabel: String
    let action: () -> Void
}

extension View {
    func confirmAlert(_ request: Binding<ConfirmRequest?>) -> some View {
        alert(
            request.wrappedValue?.title ?? "",
            isPresented: Binding(
                get: { request.wrappedValue != nil },
                set: { if !$0 { request.wrappedValue = nil } }
            ),
            presenting: request.wrappedValue
        ) { item in
            Button(item.confirmLabel, role: .destructive) {
                request.wrappedValue = nil
                item.action()
            }
            Button("取消", role: .cancel) {
                request.wrappedValue = nil
            }
        } message: { item in
            Text(item.body)
        }
    }
}

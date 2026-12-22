import SwiftUI
import UIKit

struct SonarPalette {
    let background: Color
    let card: Color
    let surfaceLow: Color
    let high: Color
    let highest: Color
    let input: Color
    let border: Color
    let borderSubtle: Color
    let borderStrong: Color
    let primary: Color
    let onPrimary: Color
    let text: Color
    let secondaryText: Color
    let textMuted: Color
    let success: Color
    let warning: Color
    let info: Color
    let danger: Color
    let onDanger: Color

    init(
        background: Color,
        card: Color,
        surfaceLow: Color,
        high: Color,
        highest: Color,
        input: Color,
        border: Color,
        borderSubtle: Color,
        borderStrong: Color,
        primary: Color,
        onPrimary: Color,
        text: Color,
        secondaryText: Color,
        textMuted: Color,
        success: Color,
        warning: Color,
        info: Color,
        danger: Color,
        onDanger: Color
    ) {
        self.background = background
        self.card = card
        self.surfaceLow = surfaceLow
        self.high = high
        self.highest = highest
        self.input = input
        self.border = border
        self.borderSubtle = borderSubtle
        self.borderStrong = borderStrong
        self.primary = primary
        self.onPrimary = onPrimary
        self.text = text
        self.secondaryText = secondaryText
        self.textMuted = textMuted
        self.success = success
        self.warning = warning
        self.info = info
        self.danger = danger
        self.onDanger = onDanger
    }

    static func forScheme(_ scheme: ColorScheme) -> SonarPalette {
        if scheme == .dark {
            return SonarPalette(
                background: Color(hex: 0x0D0E10),
                card: Color(hex: 0x1A1B1E),
                surfaceLow: Color(hex: 0x141517),
                high: Color(hex: 0x1F2125),
                highest: Color(hex: 0x26282D),
                input: Color(hex: 0x121316),
                border: Color(hex: 0x2A2C32),
                borderSubtle: Color(hex: 0x1F2125),
                borderStrong: Color(hex: 0x3B3E46),
                primary: Color(hex: 0xECEEF1),
                onPrimary: Color(hex: 0x0D0E10),
                text: Color(hex: 0xECEEF1),
                secondaryText: Color(hex: 0x9A9EA8),
                textMuted: Color(hex: 0x666A73),
                success: Color(hex: 0x3FB978),
                warning: Color(hex: 0xD4A72C),
                info: Color(hex: 0x4C7BF0),
                danger: Color(hex: 0xE04F5F),
                onDanger: Color(hex: 0x0D0E10)
            )
        }
        return SonarPalette(
            background: Color(hex: 0xFFFFFF),
            card: Color(hex: 0xF6F7F8),
            surfaceLow: Color(hex: 0xF6F7F8),
            high: Color(hex: 0xF0F1F3),
            highest: Color(hex: 0xE6E8EC),
            input: Color(hex: 0xF3F4F6),
            border: Color(hex: 0xDCDFE4),
            borderSubtle: Color(hex: 0xEBECEF),
            borderStrong: Color(hex: 0xC2C6CE),
            primary: Color(hex: 0x141518),
            onPrimary: Color(hex: 0xFFFFFF),
            text: Color(hex: 0x141518),
            secondaryText: Color(hex: 0x5A5E68),
            textMuted: Color(hex: 0x8C919C),
            success: Color(hex: 0x2A9D68),
            warning: Color(hex: 0xB58412),
            info: Color(hex: 0x335FD6),
            danger: Color(hex: 0xD43C4C),
            onDanger: Color(hex: 0x0D0E10)
        )
    }
}

extension Color {
    init(hex: UInt32, alpha: Double = 1) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255.0,
            green: Double((hex >> 8) & 0xFF) / 255.0,
            blue: Double(hex & 0xFF) / 255.0,
            opacity: alpha
        )
    }
}

private struct SonarPaletteKey: EnvironmentKey {
    static let defaultValue = SonarPalette.forScheme(.light)
}

extension EnvironmentValues {
    var sonarPalette: SonarPalette {
        get { self[SonarPaletteKey.self] }
        set { self[SonarPaletteKey.self] = newValue }
    }
}

enum SonarFont {
    static let headlineLarge = Font.system(size: 32, weight: .semibold)
    static let headlineSmall = Font.system(size: 24, weight: .semibold)
    static let titleLarge = Font.system(size: 20, weight: .semibold)
    static let titleMedium = Font.system(size: 16, weight: .semibold)
    static let titleSmall = Font.system(size: 14, weight: .medium)
    static let bodyLarge = Font.system(size: 16, weight: .regular)
    static let bodyMedium = Font.system(size: 14, weight: .regular)
    static let bodySmall = Font.system(size: 12, weight: .regular)
    static let labelLarge = Font.system(size: 15, weight: .semibold)
    static let labelMedium = Font.system(size: 12, weight: .medium)
    static let labelSmall = Font.system(size: 11, weight: .medium)
}

enum SonarIcons {
    static let qrCodeScanner = "qrcode.viewfinder"
    static let folder = "folder"
    static let folderOpen = "folder"
    static let devices = "laptopcomputer.and.iphone"
    static let computer = "desktopcomputer"
    static let laptop = "laptopcomputer"
    static let phone = "iphone"
    static let chevronRight = "chevron.right"
    static let add = "plus"
    static let more = "ellipsis"
    static let close = "xmark"
    static let check = "checkmark"
    static let lock = "lock.fill"
    static let refresh = "arrow.clockwise"
    static let settings = "slider.horizontal.3"
    static let errorOutline = "exclamationmark.circle"
    static let camera = "camera"
    static let flashOn = "bolt.fill"
    static let flashOff = "bolt.slash.fill"
    static let image = "photo"
    static let copy = "doc.on.doc"
}

enum SonarUI {
    static func configureAppearance() {
        let tab = UITabBarAppearance()
        tab.configureWithOpaqueBackground()
        tab.backgroundColor = UIColor { traits in
            traits.userInterfaceStyle == .dark ? UIColor(hex: 0x141517) : UIColor(hex: 0xF6F7F8)
        }
        tab.shadowColor = UIColor { traits in
            traits.userInterfaceStyle == .dark ? UIColor(hex: 0x1F2125) : UIColor(hex: 0xEBECEF)
        }
        let selected = UIColor { traits in
            traits.userInterfaceStyle == .dark ? UIColor(hex: 0xECEEF1) : UIColor(hex: 0x141518)
        }
        let unselected = UIColor { traits in
            traits.userInterfaceStyle == .dark ? UIColor(hex: 0x9A9EA8) : UIColor(hex: 0x5A5E68)
        }
        for item in [tab.stackedLayoutAppearance, tab.inlineLayoutAppearance, tab.compactInlineLayoutAppearance] {
            item.selected.iconColor = selected
            item.selected.titleTextAttributes = [.foregroundColor: selected]
            item.normal.iconColor = unselected
            item.normal.titleTextAttributes = [.foregroundColor: unselected]
        }
        UITabBar.appearance().standardAppearance = tab
        UITabBar.appearance().scrollEdgeAppearance = tab
    }
}

extension UIColor {
    convenience init(hex: UInt32, alpha: CGFloat = 1) {
        self.init(
            red: CGFloat((hex >> 16) & 0xFF) / 255.0,
            green: CGFloat((hex >> 8) & 0xFF) / 255.0,
            blue: CGFloat(hex & 0xFF) / 255.0,
            alpha: alpha
        )
    }
}

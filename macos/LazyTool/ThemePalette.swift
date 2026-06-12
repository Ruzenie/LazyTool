import SwiftUI
import AppKit

/// A complete set of color tokens for one app theme.
///
/// Every color is stored as a raw hex value (plus opacity where needed) so unit
/// tests can perform contrast math on the underlying components without
/// introspecting `Color`.
public struct ThemePalette: Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    public let isDark: Bool

    public let primaryHex: UInt
    public let primaryHoverHex: UInt
    public let primarySoftHex: UInt
    public let backgroundHex: UInt
    public let workspaceHex: UInt
    public let sidebarBackgroundHex: UInt
    public let panelBackgroundHex: UInt
    public let cardBackgroundHex: UInt
    public let raisedBackgroundHex: UInt
    public let hoverBackgroundHex: UInt
    public let selectedBackgroundHex: UInt
    public let borderHex: UInt
    public let separatorHex: UInt
    public let textPrimaryHex: UInt
    public let textSecondaryHex: UInt
    public let textTertiaryHex: UInt
    public let successHex: UInt
    public let warningHex: UInt
    public let dangerHex: UInt
    public let codeBackgroundHex: UInt
    public let codeForegroundHex: UInt
    public let onPrimaryHex: UInt
    public let videoAccentHex: UInt
    public let audioAccentHex: UInt
    public let shadowHex: UInt
    public let shadowOpacity: Double

    public var primary: Color { Color(hex: primaryHex) }
    public var primaryHover: Color { Color(hex: primaryHoverHex) }
    public var primarySoft: Color { Color(hex: primarySoftHex) }
    public var background: Color { Color(hex: backgroundHex) }
    public var workspace: Color { Color(hex: workspaceHex) }
    public var sidebarBackground: Color { Color(hex: sidebarBackgroundHex) }
    public var panelBackground: Color { Color(hex: panelBackgroundHex) }
    public var cardBackground: Color { Color(hex: cardBackgroundHex) }
    public var raisedBackground: Color { Color(hex: raisedBackgroundHex) }
    public var hoverBackground: Color { Color(hex: hoverBackgroundHex) }
    public var selectedBackground: Color { Color(hex: selectedBackgroundHex) }
    public var border: Color { Color(hex: borderHex) }
    public var separator: Color { Color(hex: separatorHex) }
    public var textPrimary: Color { Color(hex: textPrimaryHex) }
    public var textSecondary: Color { Color(hex: textSecondaryHex) }
    public var textTertiary: Color { Color(hex: textTertiaryHex) }
    public var success: Color { Color(hex: successHex) }
    public var warning: Color { Color(hex: warningHex) }
    public var danger: Color { Color(hex: dangerHex) }
    public var codeBackground: Color { Color(hex: codeBackgroundHex) }
    public var codeForeground: Color { Color(hex: codeForegroundHex) }
    public var onPrimary: Color { Color(hex: onPrimaryHex) }
    public var videoAccent: Color { Color(hex: videoAccentHex) }
    public var audioAccent: Color { Color(hex: audioAccentHex) }
    public var shadow: Color { Color(hex: shadowHex, opacity: shadowOpacity) }
}

public extension ThemePalette {
    /// 飞书蓝 — the refined default light theme.
    static let feishu = ThemePalette(
        id: "feishu",
        name: "飞书蓝",
        isDark: false,
        primaryHex: 0x3370FF,
        primaryHoverHex: 0x245BDB,
        primarySoftHex: 0xE8F0FF,
        backgroundHex: 0xF5F6F7,
        workspaceHex: 0xF7F8FA,
        sidebarBackgroundHex: 0xFFFFFF,
        panelBackgroundHex: 0xFFFFFF,
        cardBackgroundHex: 0xFFFFFF,
        raisedBackgroundHex: 0xFBFCFD,
        hoverBackgroundHex: 0xF2F3F5,
        selectedBackgroundHex: 0xE8F0FF,
        borderHex: 0xDEE0E3,
        separatorHex: 0xEFF0F2,
        textPrimaryHex: 0x1F2329,
        textSecondaryHex: 0x646A73,
        textTertiaryHex: 0x8F959E,
        successHex: 0x2EA44F,
        warningHex: 0xE68600,
        dangerHex: 0xF54A45,
        codeBackgroundHex: 0x1F2329,
        codeForegroundHex: 0xE8EAED,
        onPrimaryHex: 0xFFFFFF,
        videoAccentHex: 0x6D5BD0,
        audioAccentHex: 0x0F9F8F,
        shadowHex: 0x000000,
        shadowOpacity: 0.08
    )

    /// 墨 — black & white minimalist light theme. Status colors are muted
    /// ink-wash hues (苔/枯/砖) rather than pure grayscale so success/warning/
    /// danger stay distinguishable at a glance.
    static let ink = ThemePalette(
        id: "ink",
        name: "墨",
        isDark: false,
        primaryHex: 0x1F1F1F,
        primaryHoverHex: 0x000000,
        primarySoftHex: 0xEDEDED,
        backgroundHex: 0xF6F6F6,
        workspaceHex: 0xF8F8F8,
        sidebarBackgroundHex: 0xFFFFFF,
        panelBackgroundHex: 0xFFFFFF,
        cardBackgroundHex: 0xFFFFFF,
        raisedBackgroundHex: 0xFCFCFC,
        hoverBackgroundHex: 0xF0F0F0,
        selectedBackgroundHex: 0xE9E9E9,
        borderHex: 0xDCDCDC,
        separatorHex: 0xEEEEEE,
        textPrimaryHex: 0x141414,
        textSecondaryHex: 0x5C5C5C,
        textTertiaryHex: 0x8C8C8C,
        successHex: 0x4A7C59,
        warningHex: 0xB07D2B,
        dangerHex: 0xB3433E,
        codeBackgroundHex: 0x111111,
        codeForegroundHex: 0xEDEDED,
        onPrimaryHex: 0xFFFFFF,
        videoAccentHex: 0x55556B,
        audioAccentHex: 0x4F6A66,
        shadowHex: 0x000000,
        shadowOpacity: 0.10
    )

    /// 暗夜 — dark theme. Soft/selected fills are solid deep navy (not
    /// opacity tricks) so selection and empty states read as intentional.
    static let midnight = ThemePalette(
        id: "midnight",
        name: "暗夜",
        isDark: true,
        primaryHex: 0x4C88FF,
        primaryHoverHex: 0x70A0FF,
        primarySoftHex: 0x1C2B4D,
        backgroundHex: 0x151619,
        workspaceHex: 0x131417,
        sidebarBackgroundHex: 0x1B1C1F,
        panelBackgroundHex: 0x1F2024,
        cardBackgroundHex: 0x232428,
        raisedBackgroundHex: 0x27282C,
        hoverBackgroundHex: 0x2A2B30,
        selectedBackgroundHex: 0x223259,
        borderHex: 0x3A3B40,
        separatorHex: 0x2C2D32,
        textPrimaryHex: 0xE8EAED,
        textSecondaryHex: 0xA8ABB2,
        textTertiaryHex: 0x8A8D95,
        successHex: 0x4CC38A,
        warningHex: 0xFFB84D,
        dangerHex: 0xFF6B66,
        codeBackgroundHex: 0x111215,
        codeForegroundHex: 0xD8DADF,
        onPrimaryHex: 0xFFFFFF,
        videoAccentHex: 0x9D8CFF,
        audioAccentHex: 0x3FC8B4,
        shadowHex: 0x000000,
        shadowOpacity: 0.45
    )

    /// 纸 — warm paper light theme with a persimmon accent; the editorial
    /// counterpart to 墨.
    static let paper = ThemePalette(
        id: "paper",
        name: "纸",
        isDark: false,
        primaryHex: 0xC4532A,
        primaryHoverHex: 0xA84522,
        primarySoftHex: 0xF7E5DC,
        backgroundHex: 0xF4EFE6,
        workspaceHex: 0xF6F1E9,
        sidebarBackgroundHex: 0xFDFAF4,
        panelBackgroundHex: 0xFFFDF8,
        cardBackgroundHex: 0xFFFDF8,
        raisedBackgroundHex: 0xFAF6EE,
        hoverBackgroundHex: 0xEFE8DB,
        selectedBackgroundHex: 0xF4E0D4,
        borderHex: 0xE2D9C8,
        separatorHex: 0xEDE6D8,
        textPrimaryHex: 0x2B2620,
        textSecondaryHex: 0x6B6357,
        textTertiaryHex: 0x8C8270,
        successHex: 0x4F7C4A,
        warningHex: 0xA8780A,
        dangerHex: 0xC03B30,
        codeBackgroundHex: 0x2B2620,
        codeForegroundHex: 0xF0EBE0,
        onPrimaryHex: 0xFFFFFF,
        videoAccentHex: 0x7A5BA8,
        audioAccentHex: 0x3E7D74,
        shadowHex: 0x4A3B28,
        shadowOpacity: 0.10
    )

    /// All themes selectable from settings, in display order.
    static let registry: [ThemePalette] = [.feishu, .ink, .midnight, .paper]

    static func palette(forID id: String) -> ThemePalette? {
        registry.first { $0.id == id }
    }
}

/// App-wide theme state. Views read tokens through `Theme`, which forwards to
/// `ThemeManager.shared.palette`; Observation tracking re-renders any view whose
/// body touched a token when the palette changes.
@Observable
public final class ThemeManager {
    public static let defaultsKey = "appThemeID"
    public static let shared = ThemeManager()

    public private(set) var palette: ThemePalette

    private let defaults: UserDefaults

    public var themeID: String {
        didSet {
            guard let next = ThemePalette.palette(forID: themeID) else {
                themeID = oldValue
                return
            }
            guard next != palette else { return }
            palette = next
            defaults.set(themeID, forKey: Self.defaultsKey)
            if Thread.isMainThread {
                MainActor.assumeIsolated { applyAppearance() }
            } else {
                Task { @MainActor in self.applyAppearance() }
            }
        }
    }

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        let storedID = defaults.string(forKey: Self.defaultsKey)
        let initial = storedID.flatMap(ThemePalette.palette(forID:)) ?? .feishu
        self.palette = initial
        self.themeID = initial.id
    }

    /// Pushes theme state to the AppKit surfaces Observation cannot reach:
    /// the application appearance (native controls, menus, scrollbars) and
    /// each window's appearance + background color.
    @MainActor
    public func applyAppearance() {
        let appearance = NSAppearance(named: palette.isDark ? .darkAqua : .aqua)
        NSApp?.appearance = appearance
        for window in NSApp?.windows ?? [] {
            window.appearance = appearance
            window.backgroundColor = NSColor(palette.workspace)
        }
    }

    /// Applies window-level appearance to a single window (used by the window
    /// configurator when a window is first created).
    @MainActor
    public func configure(window: NSWindow) {
        window.appearance = NSAppearance(named: palette.isDark ? .darkAqua : .aqua)
        window.backgroundColor = NSColor(palette.workspace)
    }
}

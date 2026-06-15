import SwiftUI

public enum Theme {
    /// Color tokens forward to the active palette so the whole app re-themes
    /// when `ThemeManager.shared.palette` changes (Observation tracking).
    private static var palette: ThemePalette { ThemeManager.shared.palette }

    public static var primary: Color { palette.primary }
    public static var primaryHover: Color { palette.primaryHover }
    public static var primarySoft: Color { palette.primarySoft }
    public static var background: Color { palette.background }
    public static var workspace: Color { palette.workspace }
    public static var sidebarBackground: Color { palette.sidebarBackground }
    public static var panelBackground: Color { palette.panelBackground }
    public static var cardBackground: Color { palette.cardBackground }
    public static var raisedBackground: Color { palette.raisedBackground }
    public static var hoverBackground: Color { palette.hoverBackground }
    public static var selectedBackground: Color { palette.selectedBackground }
    public static var border: Color { palette.border }
    public static var separator: Color { palette.separator }
    public static var textPrimary: Color { palette.textPrimary }
    public static var textSecondary: Color { palette.textSecondary }
    public static var textTertiary: Color { palette.textTertiary }
    public static var success: Color { palette.success }
    public static var warning: Color { palette.warning }
    public static var danger: Color { palette.danger }
    public static var codeBackground: Color { palette.codeBackground }
    public static var codeForeground: Color { palette.codeForeground }
    public static var onPrimary: Color { palette.onPrimary }
    public static var videoAccent: Color { palette.videoAccent }
    public static var audioAccent: Color { palette.audioAccent }
    public static var shadow: Color { palette.shadow }

    /// Theme-aware shadow color: keeps each call site's tuned opacity but
    /// scales it by the active theme's shadow intensity (dark themes need
    /// markedly stronger shadows to read as elevation).
    public static func shadowColor(_ opacity: Double) -> Color {
        let boost = palette.shadowOpacity / ThemePalette.feishu.shadowOpacity
        return Color(hex: palette.shadowHex, opacity: min(opacity * boost, 0.85))
    }

    public static let navExpandedWidth: CGFloat = 176
    public static let navCollapsedWidth: CGFloat = 56
    public static let listExpandedWidth: CGFloat = 268
    public static let listCollapsedWidth: CGFloat = 56
    public static let cornerRadius: CGFloat = 8
    public static let cardRadius: CGFloat = 10
    public static let panelRadius: CGFloat = 12
    public static let windowCornerRadius: CGFloat = 12
    public static let hairline: CGFloat = 1
    public static let titlebarInsetHeight: CGFloat = 58

    /// App-window edge inset around the persistent chrome columns.
    public static let windowPadding: CGFloat = 14
    /// Standard inset for the main content area inside each page/detail column.
    public static let contentPadding: CGFloat = 18
    /// Horizontal gap between the main window columns (rail / list / detail).
    public static let columnGap: CGFloat = 12
    /// Internal horizontal inset for sidebar content.
    public static let sidebarContentInset: CGFloat = 12
    /// Outer radius used by persistent main-window columns.
    public static let columnSurfaceRadius: CGFloat = 18

    // 4pt-based spacing scale.
    public static let space1: CGFloat = 4
    public static let space2: CGFloat = 8
    public static let space3: CGFloat = 12
    public static let space4: CGFloat = 16
    public static let space5: CGFloat = 20
    public static let space6: CGFloat = 24
    public static let space7: CGFloat = 32
    public static let space8: CGFloat = 40

    // Motion tokens: fast for hover/press feedback, base for layout changes.
    public static let durationFast: Double = 0.14
    public static let durationBase: Double = 0.2

    /// Fill opacity for tinted pills/badges; dark panels need a stronger fill
    /// for the tint to register.
    public static var pillFillOpacity: Double {
        ThemeManager.shared.palette.isDark ? 0.16 : 0.10
    }

    public static func pageTitleFont() -> Font {
        .system(size: 15, weight: .semibold)
    }

    public static func sectionTitleFont() -> Font {
        .system(size: 13, weight: .semibold)
    }

    public static func rowTitleFont() -> Font {
        .system(size: 12, weight: .medium)
    }

    public static func metadataFont() -> Font {
        .system(size: 11)
    }
}

public extension Color {
    init(hex: UInt, opacity: Double = 1.0) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: opacity
        )
    }
}

public extension View {
    func feishuPanel(cornerRadius: CGFloat = Theme.panelRadius) -> some View {
        background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }

    func feishuCard(cornerRadius: CGFloat = Theme.cardRadius) -> some View {
        background(Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }

    /// Unified focus treatment for LT inputs: primary border with a soft glow
    /// when focused, the regular separator hairline otherwise.
    func ltFocusRing(_ isFocused: Bool, cornerRadius: CGFloat) -> some View {
        overlay {
            RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                .stroke(
                    isFocused ? Theme.primary : Theme.separator,
                    lineWidth: isFocused ? 1.5 : Theme.hairline
                )
        }
        .shadow(
            color: isFocused ? Theme.primary.opacity(0.22) : .clear,
            radius: isFocused ? 3 : 0
        )
        .animation(.easeOut(duration: Theme.durationFast), value: isFocused)
    }
}

public struct StatusPill: View {
    private let title: String
    private let color: Color
    private let icon: String?
    private let fontSize: CGFloat

    public init(_ title: String, color: Color, icon: String? = nil, fontSize: CGFloat = 11) {
        self.title = title
        self.color = color
        self.icon = icon
        self.fontSize = fontSize
    }

    public var body: some View {
        HStack(spacing: 4) {
            if let icon {
                Image(systemName: icon)
                    .font(.system(size: 9, weight: .semibold))
            }
            Text(title)
                .font(.system(size: fontSize, weight: .medium))
        }
        .foregroundStyle(color)
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(color.opacity(Theme.pillFillOpacity))
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
    }
}

public struct EmptyStateView: View {
    private let icon: String
    private let title: String
    private let message: String
    private let actionTitle: String?
    private let action: (() -> Void)?

    public init(
        icon: String,
        title: String,
        message: String,
        actionTitle: String? = nil,
        action: (() -> Void)? = nil
    ) {
        self.icon = icon
        self.title = title
        self.message = message
        self.actionTitle = actionTitle
        self.action = action
    }

    public var body: some View {
        VStack(spacing: 12) {
            Image(systemName: icon)
                .font(.system(size: 28, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 52, height: 52)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            Text(title)
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            if let actionTitle, let action {
                Button(actionTitle, action: action)
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .controlSize(.small)
            }
        }
        .frame(maxWidth: 280)
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.panelBackground)
    }
}

public struct UtilityIconButton: View {
    private let icon: String
    private let help: String
    private let action: () -> Void

    public init(icon: String, help: String, action: @escaping () -> Void) {
        self.icon = icon
        self.help = help
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
                .frame(width: 28, height: 28)
                .background(Theme.hoverBackground.opacity(0.75))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .help(help)
    }
}

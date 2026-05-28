import SwiftUI

public enum Theme {
    public static let primary = Color(hex: 0x3370FF)
    public static let primaryHover = Color(hex: 0x245BDB)
    public static let primarySoft = Color(hex: 0xE8F0FF)
    public static let background = Color(hex: 0xF5F6F7)
    public static let workspace = Color(hex: 0xF7F8FA)
    public static let sidebarBackground = Color.white
    public static let panelBackground = Color.white
    public static let cardBackground = Color.white
    public static let raisedBackground = Color(hex: 0xFBFCFD)
    public static let hoverBackground = Color(hex: 0xF2F3F5)
    public static let selectedBackground = Color(hex: 0xE8F0FF)
    public static let border = Color(hex: 0xDEE0E3)
    public static let separator = Color(hex: 0xEFF0F2)
    public static let textPrimary = Color(hex: 0x1F2329)
    public static let textSecondary = Color(hex: 0x646A73)
    public static let textTertiary = Color(hex: 0x8F959E)
    public static let success = Color(hex: 0x34C759)
    public static let warning = Color(hex: 0xFFB020)
    public static let danger = Color(hex: 0xFF3B30)

    public static let navExpandedWidth: CGFloat = 176
    public static let navCollapsedWidth: CGFloat = 56
    public static let listExpandedWidth: CGFloat = 250
    public static let listCollapsedWidth: CGFloat = 56
    public static let cornerRadius: CGFloat = 8
    public static let cardRadius: CGFloat = 10
    public static let panelRadius: CGFloat = 12
    public static let windowCornerRadius: CGFloat = 12
    public static let hairline: CGFloat = 1
    public static let titlebarInsetHeight: CGFloat = 58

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
}

public struct StatusPill: View {
    private let title: String
    private let color: Color
    private let icon: String?

    public init(_ title: String, color: Color, icon: String? = nil) {
        self.title = title
        self.color = color
        self.icon = icon
    }

    public var body: some View {
        HStack(spacing: 4) {
            if let icon {
                Image(systemName: icon)
                    .font(.system(size: 9, weight: .semibold))
            }
            Text(title)
                .font(.system(size: 11, weight: .medium))
        }
        .foregroundStyle(color)
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(color.opacity(0.1))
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

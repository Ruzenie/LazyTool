import SwiftUI

public enum Theme {
    public static let primary = Color(hex: 0x3370FF)
    public static let background = Color(hex: 0xF5F6F7)
    public static let cardBackground = Color.white
    public static let border = Color(hex: 0xDEE0E3)
    public static let textPrimary = Color(hex: 0x1F2329)
    public static let textSecondary = Color(hex: 0x646A73)
    public static let textTertiary = Color(hex: 0x8F959E)
    public static let success = Color(hex: 0x34C759)
    public static let danger = Color(hex: 0xFF3B30)

    public static let navExpandedWidth: CGFloat = 140
    public static let navCollapsedWidth: CGFloat = 48
    public static let listExpandedWidth: CGFloat = 220
    public static let listCollapsedWidth: CGFloat = 48
    public static let cornerRadius: CGFloat = 8
    public static let windowCornerRadius: CGFloat = 12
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

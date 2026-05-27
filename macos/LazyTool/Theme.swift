import SwiftUI

enum Theme {
    static let primary = Color(hex: 0x3370FF)
    static let background = Color(hex: 0xF5F6F7)
    static let cardBackground = Color.white
    static let border = Color(hex: 0xDEE0E3)
    static let textPrimary = Color(hex: 0x1F2329)
    static let textSecondary = Color(hex: 0x646A73)
    static let textTertiary = Color(hex: 0x8F959E)
    static let success = Color(hex: 0x34C759)
    static let danger = Color(hex: 0xFF3B30)

    static let navExpandedWidth: CGFloat = 140
    static let navCollapsedWidth: CGFloat = 48
    static let listExpandedWidth: CGFloat = 220
    static let listCollapsedWidth: CGFloat = 48
    static let cornerRadius: CGFloat = 8
    static let windowCornerRadius: CGFloat = 12
}

extension Color {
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

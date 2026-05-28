import SwiftUI

public struct MarkdownText: View {
    private let content: String
    private let font: Font
    private let color: Color

    public init(_ content: String, font: Font = .system(size: 13), color: Color = Theme.textPrimary) {
        self.content = content
        self.font = font
        self.color = color
    }

    public var body: some View {
        Group {
            if let attributed = try? AttributedString(markdown: content) {
                Text(attributed)
            } else {
                Text(content)
            }
        }
        .font(font)
        .foregroundStyle(color)
        .textSelection(.enabled)
        .fixedSize(horizontal: false, vertical: true)
    }
}

import SwiftUI

/// Renders Markdown blocks that agent replies commonly emit (headings,
/// paragraphs, lists, quotes, fenced code blocks, tables and dividers) as
/// native SwiftUI views. The system's
/// `AttributedString(markdown:)` only does inline parsing in its default mode
/// and renders multi-line / list / heading syntax literally, which is why raw
/// `**` and `#` were showing up. We split the source into block elements and
/// render each one ourselves so the common cases look right.
///
/// Parsed blocks are cached so repeated renders of the same content (e.g.
/// streaming updates with identical prefixes) avoid re-parsing overhead.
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
        VStack(alignment: .leading, spacing: 6) {
            ForEach(Array(parsedBlocks.enumerated()), id: \.offset) { _, block in
                blockView(block)
            }
        }
        .textSelection(.enabled)
        .fixedSize(horizontal: false, vertical: true)
    }

    private var parsedBlocks: [MarkdownBlock] {
        MarkdownTextCache.shared.blocks(for: content)
    }

    @ViewBuilder
    private func blockView(_ block: MarkdownBlock) -> some View {
        switch block {
        case let .heading(level, text):
            inline(text)
                .font(.system(size: headingSize(level), weight: .semibold))
                .foregroundStyle(color)
        case let .paragraph(text):
            inline(text)
                .font(font)
                .foregroundStyle(color)
        case let .bullet(level, text):
            HStack(alignment: .top, spacing: 6) {
                Text("•").font(font).foregroundStyle(color.opacity(0.7))
                inline(text).font(font).foregroundStyle(color)
            }
            .padding(.leading, CGFloat(level) * 14)
        case let .numbered(level, number, text):
            HStack(alignment: .top, spacing: 6) {
                Text("\(number).").font(font.weight(.medium)).foregroundStyle(color.opacity(0.7))
                inline(text).font(font).foregroundStyle(color)
            }
            .padding(.leading, CGFloat(level) * 14)
        case let .quote(text):
            HStack(alignment: .top, spacing: 8) {
                RoundedRectangle(cornerRadius: 1.5, style: .continuous)
                    .fill(Theme.primary.opacity(0.35))
                    .frame(width: 3)
                inline(text)
                    .font(font)
                    .foregroundStyle(Theme.textSecondary)
            }
            .padding(.vertical, 2)
        case let .codeBlock(language, code):
            MarkdownCodeBlock(language: language, code: code)
        case let .table(headers, rows):
            MarkdownTable(headers: headers, rows: rows, color: color)
        case .divider:
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
                .padding(.vertical, 3)
        }
    }

    private func headingSize(_ level: Int) -> CGFloat {
        switch level {
        case 1: return 18
        case 2: return 16
        default: return 14
        }
    }

    private func inline(_ text: String) -> Text {
        Text(MarkdownInlineParser.attributedString(text))
    }
}

enum MarkdownInlineParser {
    static func attributedString(_ text: String) -> AttributedString {
        var options = AttributedString.MarkdownParsingOptions()
        options.interpretedSyntax = .inlineOnlyPreservingWhitespace
        var attributed = (try? AttributedString(markdown: text, options: options)) ?? AttributedString(text)
        if String(attributed.characters).contains("**") || String(attributed.characters).contains("__") {
            attributed = parseStrongEmphasis(text)
        }
        styleCitationMarkers(&attributed)
        return attributed
    }

    /// Tints `[1]`, `[2]`… citation markers so they read as references rather
    /// than literal brackets, matching the numbered cards in the 来源 panel.
    private static func styleCitationMarkers(_ attributed: inout AttributedString) {
        let plain = String(attributed.characters)
        guard let regex = try? NSRegularExpression(pattern: "\\[\\d{1,3}\\]") else { return }
        let nsRange = NSRange(plain.startIndex..<plain.endIndex, in: plain)
        for match in regex.matches(in: plain, range: nsRange).reversed() {
            guard let stringRange = Range(match.range, in: plain),
                  let lower = AttributedString.Index(stringRange.lowerBound, within: attributed),
                  let upper = AttributedString.Index(stringRange.upperBound, within: attributed) else {
                continue
            }
            attributed[lower..<upper].foregroundColor = Theme.primary
            attributed[lower..<upper].font = .system(size: 11, weight: .semibold)
        }
    }

    private static func parseStrongEmphasis(_ text: String) -> AttributedString {
        var result = AttributedString()
        var cursor = text.startIndex

        while cursor < text.endIndex {
            guard let opening = nextStrongDelimiter(in: text, from: cursor),
                  let closing = nextStrongDelimiter(in: text, from: opening.upperBound, matching: opening.marker),
                  opening.upperBound < closing.lowerBound else {
                result += AttributedString(String(text[cursor...]))
                break
            }

            if cursor < opening.lowerBound {
                result += AttributedString(String(text[cursor..<opening.lowerBound]))
            }

            var strong = AttributedString(String(text[opening.upperBound..<closing.lowerBound]))
            strong.inlinePresentationIntent = .stronglyEmphasized
            result += strong
            cursor = closing.upperBound
        }

        return result
    }

    private struct StrongDelimiter {
        let marker: String
        let lowerBound: String.Index
        let upperBound: String.Index
    }

    private static func nextStrongDelimiter(
        in text: String,
        from start: String.Index,
        matching marker: String? = nil
    ) -> StrongDelimiter? {
        var index = start
        while index < text.endIndex {
            if let delimiter = delimiter(at: index, in: text),
               marker == nil || delimiter.marker == marker {
                return delimiter
            }
            index = text.index(after: index)
        }
        return nil
    }

    private static func delimiter(at index: String.Index, in text: String) -> StrongDelimiter? {
        let next = text.index(after: index)
        guard next < text.endIndex else {
            return nil
        }
        let pair = String(text[index...next])
        guard pair == "**" || pair == "__" else {
            return nil
        }
        if index > text.startIndex {
            let previous = text.index(before: index)
            if text[previous] == "\\" {
                return nil
            }
        }
        return StrongDelimiter(marker: pair, lowerBound: index, upperBound: text.index(after: next))
    }
}

private struct MarkdownCodeBlock: View {
    let language: String?
    let code: String

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let language, !language.isEmpty {
                Text(language)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Theme.hoverBackground)
            }
            ScrollView(.horizontal, showsIndicators: true) {
                Text(code.trimmingCharacters(in: .newlines))
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(Theme.textPrimary)
                    .lineSpacing(3)
                    .padding(10)
                    .textSelection(.enabled)
            }
        }
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct MarkdownTable: View {
    let headers: [String]
    let rows: [[String]]
    let color: Color

    private let columnWidth: CGFloat = 132

    var body: some View {
        ScrollView(.horizontal, showsIndicators: true) {
            VStack(alignment: .leading, spacing: 0) {
                tableRow(headers, isHeader: true)
                ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                    tableRow(row, isHeader: false)
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private func tableRow(_ cells: [String], isHeader: Bool) -> some View {
        HStack(alignment: .top, spacing: 0) {
            ForEach(0..<headers.count, id: \.self) { index in
                let value = index < cells.count ? cells[index] : ""
                Text(markdownInline(value))
                    .font(.system(size: 11, weight: isHeader ? .semibold : .regular))
                    .foregroundStyle(isHeader ? Theme.textPrimary : color)
                    .lineLimit(nil)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(width: columnWidth, alignment: .topLeading)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 7)
                    .background(isHeader ? Theme.hoverBackground : Theme.panelBackground)
                    .overlay(alignment: .trailing) {
                        Rectangle()
                            .fill(Theme.separator)
                            .frame(width: Theme.hairline)
                    }
            }
        }
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private func markdownInline(_ text: String) -> AttributedString {
        MarkdownInlineParser.attributedString(text)
    }
}

/// Simple LRU-ish cache for Markdown block parsing. Content → parsed blocks.
private final class MarkdownTextCache {
    static let shared = MarkdownTextCache()

    private var storage: [String: [MarkdownBlock]] = [:]
    private var accessOrder: [String] = []
    private let maxCount = 200
    private let lock = NSLock()

    func blocks(for content: String) -> [MarkdownBlock] {
        lock.lock()
        defer { lock.unlock() }
        if let cached = storage[content] {
            // Move to end (most-recently-used)
            accessOrder.removeAll { $0 == content }
            accessOrder.append(content)
            return cached
        }
        let parsed = MarkdownBlock.parse(content)
        storage[content] = parsed
        accessOrder.append(content)
        while storage.count > maxCount, let first = accessOrder.first {
            accessOrder.removeFirst()
            storage.removeValue(forKey: first)
        }
        return parsed
    }
}

import Foundation

/// A coarse block-level Markdown element. The renderer handles the block types
/// that agent replies commonly emit and falls back to paragraphs for everything
/// else.
enum MarkdownBlock: Equatable {
    case heading(level: Int, text: String)
    case paragraph(String)
    case bullet(level: Int, text: String)
    case numbered(level: Int, number: Int, text: String)
    case quote(String)
    case codeBlock(language: String?, code: String)
    case table(headers: [String], rows: [[String]])
    case divider

    /// Splits Markdown source into block elements. Consecutive non-list,
    /// non-heading lines are merged into a paragraph so wrapped prose renders
    /// as one block; blank lines separate paragraphs.
    static func parse(_ source: String) -> [MarkdownBlock] {
        let normalized = source.replacingOccurrences(of: "\r\n", with: "\n")
        let lines = normalized.components(separatedBy: "\n")
        var blocks: [MarkdownBlock] = []
        var paragraph: [String] = []
        var index = 0

        func flushParagraph() {
            let joined = paragraph.joined(separator: " ").trimmingCharacters(in: .whitespacesAndNewlines)
            if !joined.isEmpty {
                blocks.append(.paragraph(joined))
            }
            paragraph.removeAll()
        }

        while index < lines.count {
            let rawLine = lines[index]
            let line = rawLine.trimmingCharacters(in: .whitespaces)
            if line.isEmpty {
                flushParagraph()
                index += 1
                continue
            }

            if let fence = codeFenceStart(line) {
                flushParagraph()
                let parsed = parseCodeFence(lines: lines, start: index, fence: fence)
                blocks.append(parsed.block)
                index = parsed.nextIndex
                continue
            }

            if let parsed = parseTable(lines: lines, start: index) {
                flushParagraph()
                blocks.append(parsed.block)
                index = parsed.nextIndex
                continue
            }

            if let heading = headingBlock(line) {
                flushParagraph()
                blocks.append(heading)
                index += 1
                continue
            }

            if isDivider(line) {
                flushParagraph()
                blocks.append(.divider)
                index += 1
                continue
            }

            if line.hasPrefix(">") {
                flushParagraph()
                let parsed = parseQuote(lines: lines, start: index)
                blocks.append(.quote(parsed.text))
                index = parsed.nextIndex
                continue
            }

            if let list = listBlock(rawLine) {
                flushParagraph()
                let parsed = parseListItem(lines: lines, start: index, first: list)
                blocks.append(parsed.block)
                index = parsed.nextIndex
                continue
            }

            paragraph.append(line)
            index += 1
        }
        flushParagraph()
        return blocks
    }

    private static func headingBlock(_ line: String) -> MarkdownBlock? {
        guard line.hasPrefix("#") else { return nil }
        var level = 0
        var rest = Substring(line)
        while rest.first == "#" {
            level += 1
            rest = rest.dropFirst()
        }
        guard level <= 6, rest.first == " " else { return nil }
        return .heading(level: level, text: rest.trimmingCharacters(in: .whitespaces))
    }

    private struct ListLine {
        let kind: Kind
        let level: Int
        let number: Int?
        let text: String
        let contentIndent: Int

        enum Kind {
            case bullet
            case numbered
        }
    }

    private static func listBlock(_ rawLine: String) -> ListLine? {
        let leading = rawLine.prefix { $0 == " " || $0 == "\t" }
        let indent = leading.reduce(0) { total, character in total + (character == "\t" ? 4 : 1) }
        let level = min(4, indent / 2)
        let line = rawLine.dropFirst(leading.count)
        for marker in ["- ", "* ", "+ "] where line.hasPrefix(marker) {
            return ListLine(
                kind: .bullet,
                level: level,
                number: nil,
                text: String(line.dropFirst(marker.count)).trimmingCharacters(in: .whitespaces),
                contentIndent: indent + marker.count
            )
        }
        let digits = line.prefix { $0.isNumber }
        guard !digits.isEmpty else { return nil }
        let afterDigits = line.dropFirst(digits.count)
        guard afterDigits.first == ".", afterDigits.dropFirst().first == " " else { return nil }
        let markerWidth = digits.count + 2
        return ListLine(
            kind: .numbered,
            level: level,
            number: Int(digits) ?? 0,
            text: afterDigits.dropFirst(2).trimmingCharacters(in: .whitespaces),
            contentIndent: indent + markerWidth
        )
    }

    private static func parseListItem(lines: [String], start: Int, first: ListLine) -> (block: MarkdownBlock, nextIndex: Int) {
        var textParts = [first.text]
        var index = start + 1
        while index < lines.count {
            let raw = lines[index]
            let trimmed = raw.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty {
                break
            }
            if codeFenceStart(trimmed) != nil || headingBlock(trimmed) != nil || isDivider(trimmed) || trimmed.hasPrefix(">") {
                break
            }
            if let nextList = listBlock(raw), nextList.contentIndent <= first.contentIndent {
                break
            }
            if leadingWhitespaceWidth(raw) >= first.contentIndent {
                textParts.append(trimmed)
                index += 1
                continue
            }
            break
        }
        let text = textParts.joined(separator: " ").trimmingCharacters(in: .whitespacesAndNewlines)
        switch first.kind {
        case .bullet:
            return (.bullet(level: first.level, text: text), index)
        case .numbered:
            return (.numbered(level: first.level, number: first.number ?? 0, text: text), index)
        }
    }

    private struct CodeFence {
        let marker: String
        let language: String?
    }

    private static func codeFenceStart(_ line: String) -> CodeFence? {
        for marker in ["```", "~~~"] where line.hasPrefix(marker) {
            let language = line.dropFirst(marker.count)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            return CodeFence(marker: marker, language: language.isEmpty ? nil : language)
        }
        return nil
    }

    private static func parseCodeFence(lines: [String], start: Int, fence: CodeFence) -> (block: MarkdownBlock, nextIndex: Int) {
        var codeLines: [String] = []
        var index = start + 1
        while index < lines.count {
            let line = lines[index]
            if line.trimmingCharacters(in: .whitespaces).hasPrefix(fence.marker) {
                return (.codeBlock(language: fence.language, code: codeLines.joined(separator: "\n")), index + 1)
            }
            codeLines.append(line)
            index += 1
        }
        return (.codeBlock(language: fence.language, code: codeLines.joined(separator: "\n")), index)
    }

    private static func parseTable(lines: [String], start: Int) -> (block: MarkdownBlock, nextIndex: Int)? {
        guard start + 1 < lines.count,
              isTableRow(lines[start]),
              isTableSeparator(lines[start + 1]) else {
            return nil
        }
        let headers = splitTableRow(lines[start])
        guard !headers.isEmpty else { return nil }
        var rows: [[String]] = []
        var index = start + 2
        while index < lines.count {
            let line = lines[index]
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || !isTableRow(line) || headingBlock(trimmed) != nil || codeFenceStart(trimmed) != nil {
                break
            }
            let cells = normalizedTableCells(splitTableRow(line), count: headers.count)
            rows.append(cells)
            index += 1
        }
        return (.table(headers: headers, rows: rows), index)
    }

    private static func isTableRow(_ line: String) -> Bool {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        return trimmed.contains("|") && splitTableRow(trimmed).count >= 2
    }

    private static func isTableSeparator(_ line: String) -> Bool {
        let cells = splitTableRow(line)
        guard cells.count >= 2 else { return false }
        return cells.allSatisfy { cell in
            let value = cell.trimmingCharacters(in: .whitespaces)
            guard value.count >= 3 else { return false }
            return value.allSatisfy { $0 == "-" || $0 == ":" }
        }
    }

    private static func splitTableRow(_ line: String) -> [String] {
        var trimmed = line.trimmingCharacters(in: .whitespaces)
        if trimmed.hasPrefix("|") {
            trimmed.removeFirst()
        }
        if trimmed.hasSuffix("|") {
            trimmed.removeLast()
        }
        return trimmed
            .split(separator: "|", omittingEmptySubsequences: false)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
    }

    private static func normalizedTableCells(_ cells: [String], count: Int) -> [String] {
        if cells.count == count {
            return cells
        }
        if cells.count > count {
            return Array(cells.prefix(count))
        }
        return cells + Array(repeating: "", count: count - cells.count)
    }

    private static func parseQuote(lines: [String], start: Int) -> (text: String, nextIndex: Int) {
        var parts: [String] = []
        var index = start
        while index < lines.count {
            let line = lines[index].trimmingCharacters(in: .whitespaces)
            guard line.hasPrefix(">") else { break }
            let text = line.dropFirst()
                .trimmingCharacters(in: .whitespaces)
            parts.append(text)
            index += 1
        }
        return (parts.joined(separator: "\n"), index)
    }

    private static func isDivider(_ line: String) -> Bool {
        let compact = line.filter { !$0.isWhitespace }
        guard compact.count >= 3 else { return false }
        return compact.allSatisfy { $0 == "-" } ||
            compact.allSatisfy { $0 == "*" } ||
            compact.allSatisfy { $0 == "_" }
    }

    private static func leadingWhitespaceWidth(_ value: String) -> Int {
        value.prefix { $0 == " " || $0 == "\t" }
            .reduce(0) { total, character in total + (character == "\t" ? 4 : 1) }
    }
}

import Foundation

public struct HostedAgentSession: Codable, Identifiable, Equatable {
    public let id: String
    public let executor: String
    public let workdir: String
    public let status: SessionStatus
    public let pid: Int
    public let transcript: String
    public let error: String?
    public let waitingInput: Bool
    public let lastPrompt: String?
    public let startedAt: Date
    public let lastActivity: Date
    public let endedAt: Date?

    public enum SessionStatus: String, Codable, Equatable {
        case starting, running, completed, failed, cancelled
    }

    private enum CodingKeys: String, CodingKey {
        case id, executor, workdir, status, pid, transcript, error
        case waitingInput = "waiting_input"
        case lastPrompt = "last_prompt"
        case startedAt = "started_at"
        case lastActivity = "last_activity"
        case endedAt = "ended_at"
    }
}

public struct HostedAgentSessionEvent: Decodable, Equatable {
    public let type: String
    public let sessionID: String
    public let chunk: String?
    public let input: String?
    public let session: HostedAgentSession
    public let timestamp: Date

    private enum CodingKeys: String, CodingKey {
        case type, chunk, input, session, timestamp
        case sessionID = "session_id"
    }
}

public extension HostedAgentSession {
    var displayTranscript: String {
        TerminalScreenRenderer.render(transcript)
    }

    var displayLastPrompt: String {
        guard let lastPrompt, !lastPrompt.isEmpty else { return "" }
        let rendered = TerminalScreenRenderer.render(lastPrompt)
        return rendered.isEmpty ? lastPrompt : rendered
    }
}

private struct TerminalScreenRenderer {
    private static let rowCount = 80
    private static let columnCount = 160

    private var cells = Array(
        repeating: Array(repeating: " ", count: TerminalScreenRenderer.columnCount),
        count: TerminalScreenRenderer.rowCount
    )
    private var row = 0
    private var column = 0
    private var savedRow = 0
    private var savedColumn = 0

    static func render(_ text: String) -> String {
        var renderer = TerminalScreenRenderer()
        renderer.consume(text)
        return renderer.output()
    }

    private mutating func consume(_ text: String) {
        let scalars = Array(text.unicodeScalars)
        var index = 0

        while index < scalars.count {
            let scalar = scalars[index]
            let value = scalar.value

            if value == 0x1B {
                index = consumeEscapeSequence(in: scalars, from: index)
                continue
            }
            if value == 0x9B {
                index = consumeCSISequence(in: scalars, from: index + 1)
                continue
            }
            if scalar == "\r" {
                column = 0
                index += 1
                continue
            }
            if scalar == "\n" {
                lineFeed()
                column = 0
                index += 1
                continue
            }
            if scalar == "\t" {
                repeat {
                    write(" ")
                } while column % 4 != 0
                index += 1
                continue
            }
            if value == 0x08 {
                column = max(column - 1, 0)
                index += 1
                continue
            }
            if value < 0x20 {
                index += 1
                continue
            }
            write(String(scalar), width: displayWidth(for: scalar))
            index += 1
        }
    }

    private mutating func write(_ text: String, width: Int = 1) {
        guard row >= 0 && row < Self.rowCount else { return }
        if column >= Self.columnCount {
            lineFeed()
            column = 0
        }
        guard column < Self.columnCount else { return }
        cells[row][column] = text
        if width > 1, column + 1 < Self.columnCount {
            cells[row][column + 1] = ""
        }
        column += max(width, 1)
    }

    private mutating func lineFeed() {
        if row == Self.rowCount - 1 {
            cells.removeFirst()
            cells.append(Array(repeating: " ", count: Self.columnCount))
        } else {
            row += 1
        }
    }

    private mutating func consumeEscapeSequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        let next = start + 1
        guard next < scalars.count else { return scalars.count }
        switch scalars[next] {
        case "[":
            return consumeCSISequence(in: scalars, from: next + 1)
        case "]":
            return skipOSCSequence(in: scalars, from: next + 1)
        case "M":
            row = max(row - 1, 0)
            return next + 1
        case "(", ")", "*", "+", "-", ".", "/":
            return min(next + 2, scalars.count)
        default:
            return min(next + 1, scalars.count)
        }
    }

    private mutating func consumeCSISequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        var index = start
        while index < scalars.count {
            let value = scalars[index].value
            if value >= 0x40 && value <= 0x7E {
                let final = scalars[index]
                let params = numericParams(String(String.UnicodeScalarView(scalars[start..<index])))
                applyCSI(final: final, params: params)
                index += 1
                break
            }
            index += 1
        }
        return index
    }

    private mutating func applyCSI(final: UnicodeScalar, params: [Int]) {
        switch final {
        case "A":
            row = max(row - (params.first ?? 1), 0)
        case "B":
            row = min(row + (params.first ?? 1), Self.rowCount - 1)
        case "C":
            column = min(column + (params.first ?? 1), Self.columnCount - 1)
        case "D":
            column = max(column - (params.first ?? 1), 0)
        case "E":
            row = min(row + (params.first ?? 1), Self.rowCount - 1)
            column = 0
        case "F":
            row = max(row - (params.first ?? 1), 0)
            column = 0
        case "G":
            column = min(max((params.first ?? 1) - 1, 0), Self.columnCount - 1)
        case "H", "f":
            row = min(max((params.first ?? 1) - 1, 0), Self.rowCount - 1)
            column = min(max((params.dropFirst().first ?? 1) - 1, 0), Self.columnCount - 1)
        case "J":
            eraseDisplay(mode: params.first ?? 0)
        case "K":
            eraseLine(mode: params.first ?? 0)
        case "d":
            row = min(max((params.first ?? 1) - 1, 0), Self.rowCount - 1)
        case "e":
            row = min(row + (params.first ?? 1), Self.rowCount - 1)
        case "s":
            savedRow = row
            savedColumn = column
        case "u":
            row = savedRow
            column = savedColumn
        case "X":
            eraseCharacters(count: params.first ?? 1)
        default:
            break
        }
    }

    private mutating func eraseDisplay(mode: Int) {
        switch mode {
        case 1:
            for r in 0..<row {
                clearLine(r)
            }
            for c in 0...column where c < Self.columnCount {
                cells[row][c] = " "
            }
        case 2, 3:
            for r in 0..<Self.rowCount {
                clearLine(r)
            }
        default:
            for c in column..<Self.columnCount {
                cells[row][c] = " "
            }
            if row + 1 < Self.rowCount {
                for r in (row + 1)..<Self.rowCount {
                    clearLine(r)
                }
            }
        }
    }

    private mutating func eraseLine(mode: Int) {
        switch mode {
        case 1:
            for c in 0...column where c < Self.columnCount {
                cells[row][c] = " "
            }
        case 2:
            clearLine(row)
        default:
            for c in column..<Self.columnCount {
                cells[row][c] = " "
            }
        }
    }

    private mutating func clearLine(_ line: Int) {
        guard line >= 0 && line < Self.rowCount else { return }
        cells[line] = Array(repeating: " ", count: Self.columnCount)
    }

    private mutating func eraseCharacters(count: Int) {
        guard row >= 0 && row < Self.rowCount else { return }
        let end = min(column + max(count, 1), Self.columnCount)
        for c in column..<end {
            cells[row][c] = " "
        }
    }

    private func output() -> String {
        var lines = cells.map { rowCells in
            let line = rowCells.reduce(into: "") { result, cell in
                if !cell.isEmpty {
                    result += cell
                }
            }
            return line.trimmingTrailingSpaces()
        }
        while lines.first?.isEmpty == true {
            lines.removeFirst()
        }
        while lines.last?.isEmpty == true {
            lines.removeLast()
        }
        return lines.joined(separator: "\n")
    }

    private func numericParams(_ text: String) -> [Int] {
        text
            .split(separator: ";", omittingEmptySubsequences: false)
            .map { part in
                let digits = part.filter(\.isNumber)
                return Int(digits) ?? 0
            }
    }

    private func displayWidth(for scalar: UnicodeScalar) -> Int {
        switch scalar.value {
        case 0x1100...0x115F,
             0x2E80...0xA4CF,
             0xAC00...0xD7A3,
             0xF900...0xFAFF,
             0xFE10...0xFE19,
             0xFE30...0xFE6F,
             0xFF00...0xFF60,
             0xFFE0...0xFFE6:
            return 2
        default:
            return 1
        }
    }

    private func skipOSCSequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        var index = start
        while index < scalars.count {
            if scalars[index].value == 0x07 {
                return index + 1
            }
            if scalars[index].value == 0x1B,
               index + 1 < scalars.count,
               scalars[index + 1] == "\\" {
                return index + 2
            }
            index += 1
        }
        return index
    }
}

private extension String {
    func trimmingTrailingSpaces() -> String {
        var result = self
        while result.last == " " {
            result.removeLast()
        }
        return result
    }
}

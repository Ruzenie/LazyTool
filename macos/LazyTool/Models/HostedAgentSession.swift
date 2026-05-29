import Foundation

public struct HostedAgentSession: Codable, Identifiable, Equatable {
    public let id: String
    public let executor: String
    public let mode: SessionMode
    public let workdir: String
    public let status: SessionStatus
    public let pid: Int
    public let transcript: String
    public let messages: [AgentMessage]
    public let error: String?
    public let waitingInput: Bool
    public let processing: Bool
    public let lastPrompt: String?
    public let startedAt: Date
    public let lastActivity: Date
    public let endedAt: Date?

    public enum SessionStatus: String, Codable, Equatable {
        case starting, running, completed, failed, cancelled
    }

    public enum SessionMode: String, Codable, Equatable {
        case terminal, headless

        public init(from decoder: Decoder) throws {
            // Backend may omit mode for legacy terminal sessions.
            let raw = try? decoder.singleValueContainer().decode(String.self)
            self = SessionMode(rawValue: raw ?? "") ?? .terminal
        }
    }

    private enum CodingKeys: String, CodingKey {
        case id, executor, mode, workdir, status, pid, transcript, messages, error, processing
        case waitingInput = "waiting_input"
        case lastPrompt = "last_prompt"
        case startedAt = "started_at"
        case lastActivity = "last_activity"
        case endedAt = "ended_at"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        executor = try c.decode(String.self, forKey: .executor)
        mode = (try? c.decode(SessionMode.self, forKey: .mode)) ?? .terminal
        workdir = try c.decode(String.self, forKey: .workdir)
        status = try c.decode(SessionStatus.self, forKey: .status)
        pid = (try? c.decode(Int.self, forKey: .pid)) ?? 0
        transcript = (try? c.decode(String.self, forKey: .transcript)) ?? ""
        messages = (try? c.decode([AgentMessage].self, forKey: .messages)) ?? []
        error = try? c.decode(String.self, forKey: .error)
        waitingInput = (try? c.decode(Bool.self, forKey: .waitingInput)) ?? false
        processing = (try? c.decode(Bool.self, forKey: .processing)) ?? false
        lastPrompt = try? c.decode(String.self, forKey: .lastPrompt)
        startedAt = try c.decode(Date.self, forKey: .startedAt)
        lastActivity = try c.decode(Date.self, forKey: .lastActivity)
        endedAt = try? c.decode(Date.self, forKey: .endedAt)
    }

    public init(
        id: String, executor: String, mode: SessionMode = .terminal, workdir: String,
        status: SessionStatus, pid: Int, transcript: String, messages: [AgentMessage] = [],
        error: String?, waitingInput: Bool, processing: Bool = false, lastPrompt: String?,
        startedAt: Date, lastActivity: Date, endedAt: Date?
    ) {
        self.id = id; self.executor = executor; self.mode = mode; self.workdir = workdir
        self.status = status; self.pid = pid; self.transcript = transcript; self.messages = messages
        self.error = error; self.waitingInput = waitingInput; self.processing = processing; self.lastPrompt = lastPrompt
        self.startedAt = startedAt; self.lastActivity = lastActivity; self.endedAt = endedAt
    }
}

public struct HostedAgentSessionEvent: Decodable, Equatable {
    public let type: String
    public let sessionID: String
    public let chunk: String?
    public let input: String?
    public let message: AgentMessage?
    public let session: HostedAgentSession
    public let timestamp: Date

    public init(type: String, sessionID: String, chunk: String?, input: String?, message: AgentMessage? = nil, session: HostedAgentSession, timestamp: Date) {
        self.type = type
        self.sessionID = sessionID
        self.chunk = chunk
        self.input = input
        self.message = message
        self.session = session
        self.timestamp = timestamp
    }

    private enum CodingKeys: String, CodingKey {
        case type, chunk, input, message, session, timestamp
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

    /// Returns a copy carrying the given raw transcript. Used to retain the
    /// accumulated transcript when applying metadata-only (delta) events whose
    /// snapshot omits the transcript body.
    func withTranscript(_ transcript: String) -> HostedAgentSession {
        HostedAgentSession(
            id: id,
            executor: executor,
            mode: mode,
            workdir: workdir,
            status: status,
            pid: pid,
            transcript: transcript,
            messages: messages,
            error: error,
            waitingInput: waitingInput,
            processing: processing,
            lastPrompt: lastPrompt,
            startedAt: startedAt,
            lastActivity: lastActivity,
            endedAt: endedAt
        )
    }

    /// Returns a copy carrying the given structured messages. Used to retain the
    /// accumulated headless conversation when applying metadata-only events.
    func withMessages(_ messages: [AgentMessage]) -> HostedAgentSession {
        HostedAgentSession(
            id: id,
            executor: executor,
            mode: mode,
            workdir: workdir,
            status: status,
            pid: pid,
            transcript: transcript,
            messages: messages,
            error: error,
            waitingInput: waitingInput,
            processing: processing,
            lastPrompt: lastPrompt,
            startedAt: startedAt,
            lastActivity: lastActivity,
            endedAt: endedAt
        )
    }
}

public final class TerminalScreenRenderer {
    static let rowCount = 80
    static let columnCount = 160
    // Sentinel marking the trailing cell of a wide (double-width) glyph; skipped
    // when building output so the wide glyph is not duplicated.
    private static let wideContinuation: Character = "\u{0}"

    // Flat row-major grid (rowCount * columnCount) avoids the per-cell String
    // boxing of a [[String]] and keeps the working set contiguous.
    private var cells = ContiguousArray<Character>(
        repeating: " ",
        count: TerminalScreenRenderer.rowCount * TerminalScreenRenderer.columnCount
    )
    private var row = 0
    private var column = 0
    private var savedRow = 0
    private var savedColumn = 0
    private var cachedOutput: String?
    // Holds an escape/CSI/OSC sequence split across feed() calls so it is parsed
    // as one unit once the rest arrives, rather than corrupted per-chunk.
    private var pending: [UnicodeScalar] = []

    public init() {}

    /// One-shot render of a full string. Used for short, infrequent text
    /// (last prompt, tests). Live sessions feed deltas via `consume` instead.
    public static func render(_ text: String) -> String {
        let renderer = TerminalScreenRenderer()
        renderer.consume(text)
        return renderer.output()
    }

    func reset() {
        for index in cells.indices { cells[index] = " " }
        row = 0
        column = 0
        savedRow = 0
        savedColumn = 0
        pending = []
        cachedOutput = nil
    }

    /// Feed an incremental chunk and return the current screen contents. Cost is
    /// O(chunk), not O(total transcript).
    @discardableResult
    func feed(_ text: String) -> String {
        consume(text)
        let rendered = output()
        cachedOutput = rendered
        return rendered
    }

    var current: String { cachedOutput ?? output() }

    private func index(_ r: Int, _ c: Int) -> Int { r * Self.columnCount + c }

    // Returned by sequence consumers when the terminator has not arrived yet.
    private static let incomplete = Int.min
    // Upper bound on a buffered partial escape sequence; beyond this we treat the
    // ESC as stray data rather than buffering unbounded malformed input.
    private static let maxPendingScalars = 4096

    func consume(_ text: String) {
        var scalars = pending
        scalars.append(contentsOf: text.unicodeScalars)
        pending = []
        var index = 0

        while index < scalars.count {
            let scalar = scalars[index]
            let value = scalar.value

            if value == 0x1B {
                let next = consumeEscapeSequence(in: scalars, from: index)
                if next == Self.incomplete {
                    // Stash the unterminated sequence for the next feed, unless it
                    // is implausibly long (malformed) — then skip the stray ESC.
                    if scalars.count - index > Self.maxPendingScalars {
                        index += 1
                        continue
                    }
                    pending = Array(scalars[index...])
                    return
                }
                index = next
                continue
            }
            if value == 0x9B {
                let next = consumeCSISequence(in: scalars, from: index + 1)
                if next == Self.incomplete {
                    if scalars.count - index > Self.maxPendingScalars {
                        index += 1
                        continue
                    }
                    pending = Array(scalars[index...])
                    return
                }
                index = next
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
            write(scalar: Character(scalar), width: displayWidth(for: scalar))
            index += 1
        }
    }

    private func write(scalar: Character, width: Int = 1) {
        guard row >= 0 && row < Self.rowCount else { return }
        if column >= Self.columnCount {
            lineFeed()
            column = 0
        }
        guard column < Self.columnCount else { return }
        cells[index(row, column)] = scalar
        if width > 1, column + 1 < Self.columnCount {
            cells[index(row, column + 1)] = Self.wideContinuation
        }
        column += max(width, 1)
    }

    private func write(_ text: String, width: Int = 1) {
        write(scalar: text.first ?? " ", width: width)
    }

    private func lineFeed() {
        if row == Self.rowCount - 1 {
            // Scroll up: shift every row one up, clear the last row.
            let stride = Self.columnCount
            for r in 0..<(Self.rowCount - 1) {
                for c in 0..<stride {
                    cells[index(r, c)] = cells[index(r + 1, c)]
                }
            }
            let last = Self.rowCount - 1
            for c in 0..<stride {
                cells[index(last, c)] = " "
            }
        } else {
            row += 1
        }
    }

    private func consumeEscapeSequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        let next = start + 1
        guard next < scalars.count else { return Self.incomplete }
        switch scalars[next] {
        case "[":
            return consumeCSISequence(in: scalars, from: next + 1)
        case "]":
            return skipOSCSequence(in: scalars, from: next + 1)
        case "M":
            row = max(row - 1, 0)
            return next + 1
        case "(", ")", "*", "+", "-", ".", "/":
            if next + 1 >= scalars.count { return Self.incomplete }
            return next + 2
        default:
            return next + 1
        }
    }

    private func consumeCSISequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        var index = start
        while index < scalars.count {
            let value = scalars[index].value
            if value >= 0x40 && value <= 0x7E {
                let final = scalars[index]
                let params = numericParams(String(String.UnicodeScalarView(scalars[start..<index])))
                applyCSI(final: final, params: params)
                return index + 1
            }
            index += 1
        }
        // Terminator byte (0x40–0x7E) not yet received.
        return Self.incomplete
    }

    private func applyCSI(final: UnicodeScalar, params: [Int]) {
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

    private func eraseDisplay(mode: Int) {
        switch mode {
        case 1:
            for r in 0..<row {
                clearLine(r)
            }
            for c in 0...column where c < Self.columnCount {
                cells[index(row, c)] = " "
            }
        case 2, 3:
            for r in 0..<Self.rowCount {
                clearLine(r)
            }
        default:
            for c in column..<Self.columnCount {
                cells[index(row, c)] = " "
            }
            if row + 1 < Self.rowCount {
                for r in (row + 1)..<Self.rowCount {
                    clearLine(r)
                }
            }
        }
    }

    private func eraseLine(mode: Int) {
        switch mode {
        case 1:
            for c in 0...column where c < Self.columnCount {
                cells[index(row, c)] = " "
            }
        case 2:
            clearLine(row)
        default:
            for c in column..<Self.columnCount {
                cells[index(row, c)] = " "
            }
        }
    }

    private func clearLine(_ line: Int) {
        guard line >= 0 && line < Self.rowCount else { return }
        for c in 0..<Self.columnCount {
            cells[index(line, c)] = " "
        }
    }

    private func eraseCharacters(count: Int) {
        guard row >= 0 && row < Self.rowCount else { return }
        let end = min(column + max(count, 1), Self.columnCount)
        for c in column..<end {
            cells[index(row, c)] = " "
        }
    }

    private func output() -> String {
        var lines: [String] = []
        lines.reserveCapacity(Self.rowCount)
        for r in 0..<Self.rowCount {
            var line = ""
            line.reserveCapacity(Self.columnCount)
            for c in 0..<Self.columnCount {
                let cell = cells[index(r, c)]
                if cell == Self.wideContinuation { continue }
                line.append(cell)
            }
            lines.append(line.trimmingTrailingSpaces())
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
            if scalars[index].value == 0x1B {
                guard index + 1 < scalars.count else { return Self.incomplete }
                if scalars[index + 1] == "\\" {
                    return index + 2
                }
            }
            index += 1
        }
        // String terminator (BEL or ESC-\) not yet received.
        return Self.incomplete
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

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
        transcript.strippingTerminalControlSequences()
    }
}

private extension String {
    func strippingTerminalControlSequences() -> String {
        let scalars = Array(unicodeScalars)
        var output = String.UnicodeScalarView()
        var index = 0

        while index < scalars.count {
            let scalar = scalars[index]
            let value = scalar.value

            if value == 0x1B {
                index = skipEscapeSequence(in: scalars, from: index)
                continue
            }
            if value == 0x9B {
                index = skipCSISequence(in: scalars, from: index + 1)
                continue
            }
            if value < 0x20 && scalar != "\n" && scalar != "\r" && scalar != "\t" {
                index += 1
                continue
            }
            output.append(scalar)
            index += 1
        }

        return String(output)
    }

    func skipEscapeSequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        let next = start + 1
        guard next < scalars.count else { return scalars.count }
        switch scalars[next] {
        case "[":
            return skipCSISequence(in: scalars, from: next + 1)
        case "]":
            return skipOSCSequence(in: scalars, from: next + 1)
        case "(", ")", "*", "+", "-", ".", "/":
            return min(next + 2, scalars.count)
        default:
            return min(next + 1, scalars.count)
        }
    }

    func skipCSISequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
        var index = start
        while index < scalars.count {
            let value = scalars[index].value
            index += 1
            if value >= 0x40 && value <= 0x7E {
                break
            }
        }
        return index
    }

    func skipOSCSequence(in scalars: [UnicodeScalar], from start: Int) -> Int {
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

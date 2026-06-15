import Foundation

public enum ServerState: Equatable {
    case idle, starting, running, error, stopped
}

@Observable
public final class GoServerManager {
    public private(set) var state: ServerState = .idle
    private var process: Process?
    private let binaryPath: String
    private let arguments: [String]
    private let preferredWorkingDirectoryPath: String?
    private let port: Int
    private let healthPath: String
    private let healthTimeout: TimeInterval
    private var restartCount = 0
    private let maxRestarts = 3

    public init(
        binaryPath: String,
        arguments: [String] = [],
        preferredWorkingDirectoryPath: String? = nil,
        port: Int = 8080,
        healthPath: String = "/api/devices",
        healthTimeout: TimeInterval = 10.0
    ) {
        self.binaryPath = binaryPath
        self.arguments = arguments
        self.preferredWorkingDirectoryPath = preferredWorkingDirectoryPath
        self.port = port
        self.healthPath = healthPath
        self.healthTimeout = healthTimeout
    }

    public func start() async throws {
        state = .starting
        await terminateStaleLazyToolBackends()

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: binaryPath)
        proc.arguments = arguments

        let workingDirectory = Self.backendWorkingDirectory(
            binaryPath: binaryPath,
            preferredWorkingDirectoryPath: preferredWorkingDirectoryPath
        )
        try? FileManager.default.createDirectory(at: workingDirectory, withIntermediateDirectories: true)
        proc.currentDirectoryURL = workingDirectory

        let logDirectory = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?
            .appendingPathComponent("com.lazytool", isDirectory: true)
        if let logDirectory {
            try? FileManager.default.createDirectory(at: logDirectory, withIntermediateDirectories: true)
        }
        let outLogURL = (logDirectory ?? URL(fileURLWithPath: "/tmp")).appendingPathComponent("lazy-tool-server.out.log")
        let errLogURL = (logDirectory ?? URL(fileURLWithPath: "/tmp")).appendingPathComponent("lazy-tool-server.err.log")
        FileManager.default.createFile(atPath: outLogURL.path, contents: nil, attributes: nil)
        FileManager.default.createFile(atPath: errLogURL.path, contents: nil, attributes: nil)
        guard let outHandle = FileHandle(forWritingAtPath: outLogURL.path),
              let errHandle = FileHandle(forWritingAtPath: errLogURL.path) else {
            state = .error
            throw ServerError.logFileUnavailable
        }
        proc.standardOutput = outHandle
        proc.standardError = errHandle

        do {
            try proc.run()
        } catch {
            state = .error
            throw error
        }

        self.process = proc
        proc.terminationHandler = { [weak self] _ in
            Task { @MainActor in
                self?.handleTermination()
            }
        }

        try await waitForHealth()
        state = .running
    }

    public func stop() {
        guard let proc = process, proc.isRunning else {
            state = .stopped
            return
        }
        restartCount = maxRestarts
        proc.terminate()
        DispatchQueue.global().asyncAfter(deadline: .now() + 5) {
            if proc.isRunning { proc.interrupt() }
        }
        state = .stopped
    }

    private func waitForHealth() async throws {
        let url = URL(string: "http://localhost:\(port)\(healthPath)")!
        let deadline = Date().addingTimeInterval(healthTimeout)
        while Date() < deadline {
            if let proc = process, !proc.isRunning {
                state = .error
                throw ServerError.launchedProcessExited
            }
            do {
                let (_, response) = try await URLSession.shared.data(from: url)
                if let http = response as? HTTPURLResponse, http.statusCode == 200 {
                    return
                }
            } catch {}
            try await Task.sleep(for: .milliseconds(200))
        }
        state = .error
        throw ServerError.healthCheckTimeout
    }

    @MainActor
    private func handleTermination() {
        guard state == .running, restartCount < maxRestarts else { return }
        restartCount += 1
        Task {
            try await Task.sleep(for: .seconds(restartCount))
            try? await start()
        }
    }

    private func terminateStaleLazyToolBackends() async {
        let stalePIDs = Self.listeningPIDs(on: port).filter { pid in
            guard let commandLine = Self.commandLine(for: pid) else { return false }
            return Self.shouldTerminatePortOwner(commandLine: commandLine)
        }
        guard !stalePIDs.isEmpty else { return }

        for pid in stalePIDs {
            Self.sendSignal("TERM", to: pid)
        }

        let deadline = Date().addingTimeInterval(2.0)
        while Date() < deadline {
            let remaining = Self.listeningPIDs(on: port).filter { stalePIDs.contains($0) }
            if remaining.isEmpty {
                return
            }
            try? await Task.sleep(for: .milliseconds(150))
        }

        for pid in stalePIDs {
            Self.sendSignal("KILL", to: pid)
        }
    }

    static func shouldTerminatePortOwner(commandLine: String) -> Bool {
        let normalized = commandLine.lowercased()
        return normalized.contains("lazy-tool-server")
    }

    static func backendWorkingDirectory(
        binaryPath: String,
        preferredWorkingDirectoryPath: String? = nil
    ) -> URL {
        if let preferredWorkingDirectoryPath,
           !preferredWorkingDirectoryPath.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return URL(fileURLWithPath: preferredWorkingDirectoryPath)
        }
        return URL(fileURLWithPath: binaryPath).deletingLastPathComponent()
    }

    private static func listeningPIDs(on port: Int) -> [Int] {
        guard let output = commandOutput(
            executable: "/usr/sbin/lsof",
            arguments: ["-tiTCP:\(port)", "-sTCP:LISTEN"]
        ) else {
            return []
        }
        return output
            .split(whereSeparator: \.isNewline)
            .compactMap { Int($0.trimmingCharacters(in: .whitespacesAndNewlines)) }
    }

    private static func commandLine(for pid: Int) -> String? {
        commandOutput(executable: "/bin/ps", arguments: ["-p", "\(pid)", "-o", "command="])?
            .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func sendSignal(_ signal: String, to pid: Int) {
        _ = commandOutput(executable: "/bin/kill", arguments: ["-\(signal)", "\(pid)"])
    }

    private static func commandOutput(executable: String, arguments: [String]) -> String? {
        let process = Process()
        let pipe = Pipe()
        process.executableURL = URL(fileURLWithPath: executable)
        process.arguments = arguments
        process.standardOutput = pipe
        process.standardError = Pipe()
        do {
            try process.run()
        } catch {
            return nil
        }
        process.waitUntilExit()
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        return String(data: data, encoding: .utf8)
    }
}

public enum ServerError: Error {
    case healthCheckTimeout
    case launchedProcessExited
    case logFileUnavailable
}

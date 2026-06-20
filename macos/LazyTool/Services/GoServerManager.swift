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
    public let endpoint: BackendEndpoint
    private let healthPath: String
    private let healthTimeout: TimeInterval
    private var restartCount = 0
    private let maxRestarts = 3

    public init(
        binaryPath: String,
        arguments: [String] = [],
        preferredWorkingDirectoryPath: String? = nil,
        endpoint: BackendEndpoint = BackendEndpoint.developerTCP(),
        healthPath: String = "/api/devices",
        healthTimeout: TimeInterval = 10.0
    ) {
        self.binaryPath = binaryPath
        self.arguments = arguments
        self.preferredWorkingDirectoryPath = preferredWorkingDirectoryPath
        self.endpoint = endpoint
        self.healthPath = healthPath
        self.healthTimeout = healthTimeout
    }

    public func start() async throws {
        state = .starting
        if endpoint.mode == .tcp {
            await terminateStaleLazyToolBackends()
        } else if let socketPath = endpoint.socketPath {
            try? FileManager.default.removeItem(atPath: socketPath)
        }

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: binaryPath)
        proc.arguments = arguments + endpoint.serverArguments
        var environment = ProcessInfo.processInfo.environment
        for (key, value) in endpoint.serverEnvironment {
            environment[key] = value
        }
        proc.environment = environment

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
        let deadline = Date().addingTimeInterval(healthTimeout)
        while Date() < deadline {
            if let proc = process, !proc.isRunning {
                state = .error
                throw ServerError.launchedProcessExited
            }
            do {
                if try await healthCheckSucceeded() {
                    return
                }
            } catch {}
            try await Task.sleep(for: .milliseconds(200))
        }
        state = .error
        throw ServerError.healthCheckTimeout
    }

    private func healthCheckSucceeded() async throws -> Bool {
        switch endpoint.mode {
        case .tcp:
            let request = Self.healthCheckRequest(endpoint: endpoint, healthPath: healthPath)
            let (_, response) = try await URLSession.shared.data(for: request)
            return (response as? HTTPURLResponse)?.statusCode == 200
        case .ipc:
            guard let socketPath = endpoint.socketPath else { return false }
            let client = APIClient(
                baseURL: endpoint.baseURL,
                transport: UnixSocketBackendTransport(socketPath: socketPath),
                authToken: endpoint.authToken
            )
            _ = try await client.fetchDevices()
            return true
        }
    }

    static func healthCheckRequest(endpoint: BackendEndpoint, healthPath: String) -> URLRequest {
        let url = URL(string: endpoint.baseURL + healthPath)!
        var request = URLRequest(url: url)
        if !endpoint.authToken.isEmpty {
            request.setValue("Bearer \(endpoint.authToken)", forHTTPHeaderField: "Authorization")
        }
        return request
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
        guard case .tcp = endpoint.mode else { return }
        let port = Self.portFromBaseURL(endpoint.baseURL) ?? 8080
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

    private static func portFromBaseURL(_ baseURL: String) -> Int? {
        guard let url = URL(string: baseURL),
              let port = url.port else { return nil }
        return port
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

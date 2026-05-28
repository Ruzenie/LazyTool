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
    private let port: Int
    private let healthPath: String
    private let healthTimeout: TimeInterval
    private var restartCount = 0
    private let maxRestarts = 3

    public init(
        binaryPath: String,
        arguments: [String] = [],
        port: Int = 8080,
        healthPath: String = "/api/devices",
        healthTimeout: TimeInterval = 10.0
    ) {
        self.binaryPath = binaryPath
        self.arguments = arguments
        self.port = port
        self.healthPath = healthPath
        self.healthTimeout = healthTimeout
    }

    public func start() async throws {
        state = .starting
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: binaryPath)
        proc.arguments = arguments

        let binaryDir = URL(fileURLWithPath: binaryPath).deletingLastPathComponent()
        proc.currentDirectoryURL = binaryDir

        let logPath = "/tmp/lazy-tool-server.log"
        FileManager.default.createFile(atPath: logPath, contents: nil)
        proc.standardOutput = FileHandle(forWritingAtPath: logPath)!
        proc.standardError = FileHandle(forWritingAtPath: logPath)!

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
}

public enum ServerError: Error {
    case healthCheckTimeout
}

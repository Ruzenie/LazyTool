import Testing
@testable import LazyToolCore

@Suite("GoServerManager Tests")
struct GoServerManagerTests {
    @Test("Server starts and reports ready")
    func serverStartsAndReportsReady() async throws {
        let manager = GoServerManager(
            binaryPath: "/usr/bin/python3",
            arguments: ["-m", "http.server", "18080"],
            port: 18080,
            healthPath: "/",
            healthTimeout: 5.0
        )
        try await manager.start()
        #expect(manager.state == .running)
        manager.stop()
        try await Task.sleep(for: .milliseconds(200))
        #expect(manager.state == .stopped)
    }

    @Test("Server reports error on bad binary")
    func serverReportsErrorOnBadBinary() async {
        let manager = GoServerManager(
            binaryPath: "/nonexistent/binary",
            arguments: [],
            port: 18081,
            healthPath: "/",
            healthTimeout: 2.0
        )
        do {
            try await manager.start()
            Issue.record("Should have thrown")
        } catch {
            #expect(manager.state == .error)
        }
    }

    @Test("Stale LazyTool backend detection only matches LazyTool server")
    func staleBackendDetectionOnlyMatchesLazyToolServer() {
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Applications/LazyTool.app/Contents/Resources/lazy-tool-server --config server.yaml") == true)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Users/me/code/lazy-tool-server --config server.yaml") == true)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/usr/bin/python3 -m http.server 8080") == false)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Applications/Other.app/Contents/MacOS/server") == false)
    }

    @Test("Bundled backend uses external working directory")
    func bundledBackendUsesExternalWorkingDirectory() {
        let workingDirectory = GoServerManager.backendWorkingDirectory(
            binaryPath: "/Applications/LazyTool.app/Contents/Resources/lazy-tool-server",
            preferredWorkingDirectoryPath: "/Users/me/Library/Application Support/LazyTool/data"
        )

        #expect(workingDirectory.path == "/Users/me/Library/Application Support/LazyTool/data")
        #expect(!workingDirectory.path.contains(".app/Contents/Resources"))
    }
}

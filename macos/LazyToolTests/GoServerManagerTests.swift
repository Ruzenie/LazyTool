import Foundation
import Testing
@testable import LazyToolCore

@Suite("GoServerManager Tests")
struct GoServerManagerTests {
    @Test("Server starts and reports ready")
    func serverStartsAndReportsReady() async throws {
        let manager = GoServerManager(
            binaryPath: "/usr/bin/python3",
            arguments: ["-m", "http.server", "18080"],
            endpoint: BackendEndpoint.developerTCP(baseURL: "http://localhost:18080"),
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
            endpoint: BackendEndpoint.developerTCP(baseURL: "http://localhost:18081"),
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

    @Test("TCP health check sends endpoint auth token")
    func tcpHealthCheckSendsEndpointAuthToken() {
        let endpoint = BackendEndpoint.developerTCP(baseURL: "http://localhost:18082", authToken: "dev-token")
        let request = GoServerManager.healthCheckRequest(endpoint: endpoint, healthPath: "/api/devices")
        #expect(request.url?.absoluteString == "http://localhost:18082/api/devices")
        #expect(request.value(forHTTPHeaderField: "Authorization") == "Bearer dev-token")
    }

    @Test("Stale LazyTool backend detection only matches LazyTool server")
    func staleBackendDetectionOnlyMatchesLazyToolServer() {
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Applications/LazyTool.app/Contents/Resources/lazy-tool-server --config server.yaml") == true)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Users/me/code/lazy-tool-server --config server.yaml") == true)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/usr/bin/python3 -m http.server 8080") == false)
        #expect(GoServerManager.shouldTerminatePortOwner(commandLine: "/Applications/Other.app/Contents/MacOS/server") == false)
    }

    @Test("IPC endpoint omits token from arguments and sets environment")
    func ipcEndpointOmitsTokenFromArgumentsAndSetsEnvironment() throws {
        let endpoint = try BackendEndpoint.packagedIPC(processID: 1234)
        let manager = GoServerManager(
            binaryPath: "/Applications/LazyTool.app/Contents/Resources/lazy-tool-server",
            arguments: [],
            endpoint: endpoint
        )
        #expect(manager.state == .idle)
        #expect(endpoint.serverArguments.contains("--listen"))
        #expect(endpoint.serverArguments.contains("ipc"))
        #expect(endpoint.serverArguments.contains("--socket"))
        #expect(endpoint.serverArguments.contains(endpoint.authToken) == false)
        #expect(endpoint.serverEnvironment["LAZYTOOL_AUTH_TOKEN"] == endpoint.authToken)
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

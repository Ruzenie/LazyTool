import Foundation
import Testing
@testable import LazyToolCore

@Suite("Backend Endpoint Tests")
struct BackendEndpointTests {
    @Test func packagedEndpointUsesPrivateSocketAndToken() throws {
        let endpoint = try BackendEndpoint.packagedIPC(processID: 1234)
        #expect(endpoint.mode == .ipc)
        #expect(endpoint.displayAddress.contains("ipc://"))
        #expect(endpoint.serverArguments.contains("--listen"))
        #expect(endpoint.serverArguments.contains("ipc"))
        #expect(endpoint.serverArguments.contains("--socket"))
        #expect(endpoint.authToken.count >= 32)
        #expect(endpoint.serverEnvironment["LAZYTOOL_AUTH_TOKEN"] == endpoint.authToken)
        #expect(endpoint.serverArguments.contains(endpoint.authToken) == false)
    }

    @Test func packagedEndpointOmitsTCPPort() throws {
        let endpoint = try BackendEndpoint.packagedIPC(processID: 1234)
        #expect(endpoint.mode == .ipc)
        #expect(endpoint.serverArguments.contains("--listen"))
        #expect(endpoint.serverArguments.contains("ipc"))
        #expect(endpoint.serverArguments.contains("--port") == false)
        #expect(endpoint.displayAddress.hasPrefix("ipc://"))
    }
}

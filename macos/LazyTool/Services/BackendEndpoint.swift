import Foundation
import Security

public enum BackendEndpointMode: Equatable, Sendable {
    case tcp
    case ipc
}

public struct BackendEndpoint: Equatable, Sendable {
    public let mode: BackendEndpointMode
    public let displayAddress: String
    public let authToken: String
    public let serverArguments: [String]
    public let serverEnvironment: [String: String]
    public let socketPath: String?
    public let baseURL: String

    public static func packagedIPC(processID: Int32 = ProcessInfo.processInfo.processIdentifier) throws -> BackendEndpoint {
        let token = Self.randomToken()
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        let runtime = try Self.runtimeDirectory(preferredBase: base)
        let socket = runtime.appendingPathComponent("lazytool-\(processID).sock").path
        return BackendEndpoint(
            mode: .ipc,
            displayAddress: "ipc://\(socket)",
            authToken: token,
            serverArguments: ["--listen", "ipc", "--socket", socket],
            serverEnvironment: ["LAZYTOOL_AUTH_TOKEN": token],
            socketPath: socket,
            baseURL: "http://lazytool.internal"
        )
    }

    public static func developerTCP(baseURL: String = "http://localhost:8080", authToken: String = "") -> BackendEndpoint {
        BackendEndpoint(
            mode: .tcp,
            displayAddress: baseURL,
            authToken: authToken,
            serverArguments: ["--listen", "tcp", "--host", "127.0.0.1", "--port", "8080"],
            serverEnvironment: authToken.isEmpty ? [:] : ["LAZYTOOL_AUTH_TOKEN": authToken],
            socketPath: nil,
            baseURL: baseURL
        )
    }

    private static func randomToken() -> String {
        var bytes = [UInt8](repeating: 0, count: 32)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        if status == errSecSuccess {
            return bytes.map { String(format: "%02x", $0) }.joined()
        }
        return UUID().uuidString.replacingOccurrences(of: "-", with: "") + UUID().uuidString.replacingOccurrences(of: "-", with: "")
    }

    private static func runtimeDirectory(preferredBase: URL) throws -> URL {
        let fileManager = FileManager.default
        let preferred = preferredBase.appendingPathComponent("LazyTool/runtime", isDirectory: true)
        do {
            try fileManager.createDirectory(at: preferred, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            return preferred
        } catch {
            let fallback = fileManager.temporaryDirectory.appendingPathComponent("LazyTool/runtime", isDirectory: true)
            try fileManager.createDirectory(at: fallback, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            return fallback
        }
    }
}

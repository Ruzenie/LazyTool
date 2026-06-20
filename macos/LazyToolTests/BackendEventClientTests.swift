import Foundation
import Testing
@testable import LazyToolCore

@Suite("Backend Event Client Tests")
struct BackendEventClientTests {
    @Test func decodesUIActionEventLine() throws {
        let data = Data(#"{"type":"ui.action","data":{"action":"navigate","target":"settings","params":{"tab":"backend"}}}"#.utf8)
        let event = try BackendEventClient.decodeEvent(from: data)
        #expect(event.type == "ui.action")
        let payload = try JSONSerialization.data(withJSONObject: event.data?.value ?? [:])
        let action = try JSONDecoder().decode(WebSocketClient.UIActionEvent.self, from: payload)
        #expect(action.action == "navigate")
        #expect(action.target == "settings")
        #expect(action.params?["tab"] == "backend")
    }
}

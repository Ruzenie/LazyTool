import Foundation

struct Device: Codable, Identifiable, Equatable {
    let id: String
    let name: String
    let platform: String
    var isOnline: Bool
    var cpuUsage: Double?
    var memoryUsage: Double?
    var batteryLevel: Int?
    var apps: [RunningApp]
    var lastSeen: Date?

    struct RunningApp: Codable, Identifiable, Equatable {
        var id: String { bundleID }
        let bundleID: String
        let name: String
        let isFront: Bool
        var runningSeconds: Int?
    }
}

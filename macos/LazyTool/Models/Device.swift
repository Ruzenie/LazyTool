import Foundation

public struct Device: Codable, Identifiable, Equatable {
    public let id: String
    public let name: String
    public let platform: String
    public var isOnline: Bool
    public var cpuUsage: Double?
    public var memoryUsage: Double?
    public var batteryLevel: Int?
    public var apps: [RunningApp]
    public var lastSeen: Date?

    public struct RunningApp: Codable, Identifiable, Equatable {
        public var id: String { bundleID }
        public let bundleID: String
        public let name: String
        public let isFront: Bool
        public var runningSeconds: Int?
    }
}

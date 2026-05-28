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

        public init(bundleID: String, name: String, isFront: Bool, runningSeconds: Int? = nil) {
            self.bundleID = bundleID; self.name = name; self.isFront = isFront; self.runningSeconds = runningSeconds
        }
    }

    public init(id: String, name: String, platform: String, isOnline: Bool, cpuUsage: Double? = nil, memoryUsage: Double? = nil, batteryLevel: Int? = nil, apps: [RunningApp] = [], lastSeen: Date? = nil) {
        self.id = id; self.name = name; self.platform = platform; self.isOnline = isOnline
        self.cpuUsage = cpuUsage; self.memoryUsage = memoryUsage; self.batteryLevel = batteryLevel
        self.apps = apps; self.lastSeen = lastSeen
    }
}

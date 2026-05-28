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
    public var processes: [RunningProcess]
    public var lastSeen: Date?

    enum CodingKeys: String, CodingKey {
        case id = "ID"
        case name = "Name"
        case platform = "Platform"
        case isOnline = "Status"
        case cpuUsage, memoryUsage, batteryLevel
        case apps = "Apps"
        case processes = "Processes"
        case meta = "Meta"
        case lastSeen = "LastSeen"
        // DeviceEvent format
        case deviceID = "DeviceID"
        case deviceName = "DeviceName"
        case timestamp = "Timestamp"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        // Support both core.Device (ID) and probes.DeviceEvent (DeviceID) formats
        if let devID = try c.decodeIfPresent(String.self, forKey: .deviceID) {
            id = devID
            name = try c.decodeIfPresent(String.self, forKey: .deviceName) ?? devID
            platform = try c.decodeIfPresent(String.self, forKey: .platform) ?? "macos"
            isOnline = true
            lastSeen = try c.decodeIfPresent(Date.self, forKey: .timestamp)
        } else {
            id = try c.decode(String.self, forKey: .id)
            name = try c.decode(String.self, forKey: .name)
            platform = try c.decode(String.self, forKey: .platform)
            let status = try c.decodeIfPresent(String.self, forKey: .isOnline) ?? "offline"
            isOnline = (status == "online")
            lastSeen = try c.decodeIfPresent(Date.self, forKey: .lastSeen)
        }
        cpuUsage = try c.decodeIfPresent(Double.self, forKey: .cpuUsage)
        memoryUsage = try c.decodeIfPresent(Double.self, forKey: .memoryUsage)
        batteryLevel = try c.decodeIfPresent(Int.self, forKey: .batteryLevel)
        apps = try c.decodeIfPresent([RunningApp].self, forKey: .apps) ?? []
        processes = try c.decodeIfPresent([RunningProcess].self, forKey: .processes) ?? []

        if let metaString = try c.decodeIfPresent(String.self, forKey: .meta),
           let metaData = metaString.data(using: .utf8),
           let meta = try? JSONDecoder().decode(DeviceMeta.self, from: metaData) {
            if apps.isEmpty {
                apps = meta.apps ?? []
            }
            if processes.isEmpty {
                processes = meta.processes ?? []
            }
        }
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id, forKey: .id)
        try c.encode(name, forKey: .name)
        try c.encode(platform, forKey: .platform)
        try c.encode(isOnline ? "online" : "offline", forKey: .isOnline)
        try c.encodeIfPresent(cpuUsage, forKey: .cpuUsage)
        try c.encodeIfPresent(memoryUsage, forKey: .memoryUsage)
        try c.encodeIfPresent(batteryLevel, forKey: .batteryLevel)
        try c.encode(apps, forKey: .apps)
        try c.encode(processes, forKey: .processes)
        try c.encodeIfPresent(lastSeen, forKey: .lastSeen)
    }

    public struct RunningApp: Codable, Identifiable, Equatable {
        public var id: String { bundleID.isEmpty ? "\(pid)" : bundleID }
        public let bundleID: String
        public let name: String
        public let pid: Int
        public let isFront: Bool
        public var runningSeconds: Int?

        enum CodingKeys: String, CodingKey {
            case bundleID = "BundleID"
            case name = "Name"
            case pid = "PID"
            case isFront = "IsFront"
            case runningSeconds
        }

        public init(bundleID: String, name: String, pid: Int = 0, isFront: Bool, runningSeconds: Int? = nil) {
            self.bundleID = bundleID; self.name = name; self.pid = pid; self.isFront = isFront; self.runningSeconds = runningSeconds
        }
    }

    public struct RunningProcess: Codable, Identifiable, Equatable {
        public var id: Int { pid }
        public let pid: Int
        public let ppid: Int
        public let name: String
        public let command: String
        public let args: String
        public let workingDir: String?
        public let cpuPercent: Double
        public let memoryPercent: Double
        public let kind: String
        public let isAgent: Bool

        enum CodingKeys: String, CodingKey {
            case pid = "PID"
            case ppid = "PPID"
            case name = "Name"
            case command = "Command"
            case args = "Args"
            case workingDir = "WorkingDir"
            case cpuPercent = "CPUPercent"
            case memoryPercent = "MemoryPercent"
            case kind = "Kind"
            case isAgent = "IsAgent"
        }
    }

    private struct DeviceMeta: Decodable {
        let apps: [RunningApp]?
        let processes: [RunningProcess]?

        enum CodingKeys: String, CodingKey {
            case apps = "Apps"
            case processes = "Processes"
        }
    }

    public init(id: String, name: String, platform: String, isOnline: Bool, cpuUsage: Double? = nil, memoryUsage: Double? = nil, batteryLevel: Int? = nil, apps: [RunningApp] = [], processes: [RunningProcess] = [], lastSeen: Date? = nil) {
        self.id = id; self.name = name; self.platform = platform; self.isOnline = isOnline
        self.cpuUsage = cpuUsage; self.memoryUsage = memoryUsage; self.batteryLevel = batteryLevel
        self.apps = apps; self.processes = processes; self.lastSeen = lastSeen
    }
}

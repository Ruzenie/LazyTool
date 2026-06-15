import Foundation

@Observable
public final class DeviceViewModel {
    public var devices: [Device] = []
    public var selectedDeviceID: String?
    public var isLoading: Bool = false
    public var errorMessage: String?
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedDevice: Device? {
        devices.first { $0.id == selectedDeviceID }
    }

    public var onlineCount: Int {
        devices.filter(\.isOnline).count
    }

    public func loadDevices() async {
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        do {
            devices = try await apiClient.fetchDevices()
        } catch {
            errorMessage = "加载设备失败：\(error.localizedDescription)"
        }
    }

    public func dismissError() {
        errorMessage = nil
    }

    @discardableResult
    public func updateDevice(_ device: Device) -> DeviceStatusChange {
        if let idx = devices.firstIndex(where: { $0.id == device.id }) {
            let previous = devices[idx].isOnline
            let current = device.isOnline
            devices[idx] = device
            if !previous && current { return .cameOnline }
            if previous && !current { return .wentOffline }
            return .unchanged
        } else {
            devices.append(device)
            return device.isOnline ? .cameOnline : .unchanged
        }
    }
}

public enum DeviceStatusChange {
    case cameOnline
    case wentOffline
    case unchanged
}

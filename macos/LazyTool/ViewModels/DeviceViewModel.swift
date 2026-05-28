import Foundation

@Observable
public final class DeviceViewModel {
    public var devices: [Device] = []
    public var selectedDeviceID: String?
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
        do {
            devices = try await apiClient.fetchDevices()
        } catch {}
    }

    public func updateDevice(_ device: Device) {
        if let idx = devices.firstIndex(where: { $0.id == device.id }) {
            devices[idx] = device
        } else {
            devices.append(device)
        }
    }
}

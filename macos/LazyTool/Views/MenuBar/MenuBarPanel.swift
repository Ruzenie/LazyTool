import SwiftUI

public struct MenuBarPanel: View {
    public let appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }
    @Environment(\.openWindow) private var openWindow

    public var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            deviceList
            Divider()
            footer
        }
        .frame(width: 320)
    }

    private var header: some View {
        HStack {
            Text("偷懒工具")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Spacer()
            Button("打开主窗口 →") {
                openWindow(id: "main")
            }
            .buttonStyle(.plain)
            .font(.system(size: 11))
            .foregroundStyle(Theme.primary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
    }

    private var deviceList: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("设备状态")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .padding(.horizontal, 16)
                .padding(.top, 12)
                .padding(.bottom, 8)

            if appState.deviceVM.devices.isEmpty {
                Text("暂无设备连接")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 20)
            } else {
                ForEach(appState.deviceVM.devices) { device in
                    DeviceRow(device: device)
                }
            }
        }
        .padding(.bottom, 12)
    }

    private var footer: some View {
        HStack {
            Text("\(appState.deviceVM.devices.count) 台设备 · \(appState.deviceVM.onlineCount) 在线")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            Spacer()
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }
}

private struct DeviceRow: View {
    let device: Device

    var body: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(device.isOnline ? Theme.success : Theme.border)
                .frame(width: 8, height: 8)
            VStack(alignment: .leading, spacing: 2) {
                Text(device.name)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(statusText)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            Text(device.isOnline ? "在线" : "离线")
                .font(.system(size: 11))
                .foregroundStyle(device.isOnline ? Theme.success : Theme.textTertiary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
    }

    private var statusText: String {
        if device.isOnline {
            if let cpu = device.cpuUsage, let mem = device.memoryUsage {
                return "CPU \(Int(cpu))% · 内存 \(Int(mem))%"
            }
            if let battery = device.batteryLevel {
                return "电量 \(battery)%"
            }
            return "在线"
        }
        return "离线"
    }
}

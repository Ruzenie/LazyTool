import SwiftUI

public struct DeviceListItem: View {
    public let device: Device
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(device: Device, isSelected: Bool, isCollapsed: Bool) {
        self.device = device
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
    }

    public var body: some View {
        if isCollapsed {
            collapsedView
        } else {
            expandedView
        }
    }

    private var expandedView: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(device.isOnline ? Theme.success : Theme.border)
                .frame(width: 8, height: 8)
            Image(systemName: platformIcon)
                .font(.system(size: 14))
                .foregroundStyle(Theme.textSecondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(device.name)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(metricsText)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
        .cornerRadius(6)
    }

    private var collapsedView: some View {
        VStack(spacing: 4) {
            ZStack(alignment: .topTrailing) {
                Image(systemName: platformIcon)
                    .font(.system(size: 16))
                    .foregroundStyle(Theme.textSecondary)
                Circle()
                    .fill(device.isOnline ? Theme.success : Theme.border)
                    .frame(width: 6, height: 6)
            }
        }
        .frame(width: 36, height: 36)
        .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
        .cornerRadius(6)
        .help(device.name)
    }

    private var platformIcon: String {
        switch device.platform {
        case "macos": return "laptopcomputer"
        case "linux": return "server.rack"
        case "ios": return "iphone"
        case "android": return "phone"
        default: return "desktopcomputer"
        }
    }

    private var metricsText: String {
        if let cpu = device.cpuUsage, let mem = device.memoryUsage {
            return "CPU \(Int(cpu))% · 内存 \(Int(mem))%"
        }
        if let battery = device.batteryLevel {
            return "电量 \(battery)%"
        }
        return device.isOnline ? "在线" : "离线"
    }
}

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
        HStack(spacing: 11) {
            Image(systemName: platformIcon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(device.isOnline ? Theme.primary : Theme.textTertiary)
                .frame(width: 30, height: 30)
                .background(device.isOnline ? Theme.primarySoft : Theme.hoverBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            VStack(alignment: .leading, spacing: 4) {
                Text(device.name)
                    .font(Theme.rowTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text(metricsText)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Spacer(minLength: 0)
            StatusPill(
                device.isOnline ? "在线" : "离线",
                color: device.isOnline ? Theme.success : Theme.textTertiary
            )
        }
        .padding(.horizontal, 12)
        .frame(height: 58)
        .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var collapsedView: some View {
        ZStack(alignment: .topTrailing) {
            Image(systemName: platformIcon)
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(device.isOnline ? Theme.primary : Theme.textTertiary)
            Circle()
                .fill(device.isOnline ? Theme.success : Theme.border)
                .frame(width: 7, height: 7)
        }
        .frame(width: 38, height: 38)
        .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
        }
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

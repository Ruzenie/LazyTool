import SwiftUI

public struct DeviceDetailView: View {
    public let device: Device

    public init(device: Device) {
        self.device = device
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                headerSection
                metricsSection
                appsSection
            }
            .padding(24)
        }
        .background(Color.white)
    }

    private var headerSection: some View {
        HStack(spacing: 12) {
            Image(systemName: platformIcon)
                .font(.system(size: 28))
                .foregroundStyle(Theme.primary)
            VStack(alignment: .leading, spacing: 4) {
                Text(device.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(device.platform.capitalized)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textSecondary)
            }
            Spacer()
            StatusBadge(isOnline: device.isOnline)
        }
    }

    private var metricsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("实时指标")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            HStack(spacing: 12) {
                if let cpu = device.cpuUsage {
                    MetricCard(title: "CPU", value: "\(Int(cpu))%", color: Theme.primary)
                }
                if let mem = device.memoryUsage {
                    MetricCard(title: "内存", value: "\(Int(mem))%", color: .orange)
                }
                if let battery = device.batteryLevel {
                    MetricCard(title: "电量", value: "\(battery)%", color: Theme.success)
                }
            }
        }
    }

    private var appsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("运行中应用 (\(device.apps.count))")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 8)], spacing: 8) {
                ForEach(device.apps) { app in
                    AppCard(app: app)
                }
            }
        }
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
}

private struct StatusBadge: View {
    let isOnline: Bool
    var body: some View {
        Text(isOnline ? "在线" : "离线")
            .font(.system(size: 11, weight: .medium))
            .foregroundStyle(isOnline ? Theme.success : Theme.textTertiary)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background((isOnline ? Theme.success : Theme.border).opacity(0.12))
            .cornerRadius(4)
    }
}

private struct MetricCard: View {
    let title: String
    let value: String
    let color: Color
    var body: some View {
        VStack(spacing: 4) {
            Text(value)
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(color)
            Text(title)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(width: 80, height: 64)
        .background(Theme.background)
        .cornerRadius(Theme.cornerRadius)
    }
}

private struct AppCard: View {
    let app: Device.RunningApp
    var body: some View {
        HStack(spacing: 8) {
            Circle()
                .fill(app.isFront ? Theme.primary : Theme.border)
                .frame(width: 6, height: 6)
            Text(app.name)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(1)
            Spacer()
        }
        .padding(8)
        .background(Theme.background)
        .cornerRadius(6)
    }
}

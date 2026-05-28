import SwiftUI

public struct DeviceDetailView: View {
    public let device: Device
    public let apiClient: APIClient

    public init(device: Device, apiClient: APIClient) {
        self.device = device
        self.apiClient = apiClient
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                headerSection
                metricsSection
                appsSection
            }
            .padding(24)
        }
        .background(Theme.workspace)
    }

    private var headerSection: some View {
        HStack(spacing: 12) {
            Image(systemName: platformIcon)
                .font(.system(size: 24, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 48, height: 48)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            VStack(alignment: .leading, spacing: 4) {
                Text(device.name)
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(device.platform.capitalized)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            StatusPill(
                device.isOnline ? "在线" : "离线",
                color: device.isOnline ? Theme.success : Theme.textTertiary,
                icon: device.isOnline ? "checkmark.circle.fill" : "minus.circle"
            )
        }
        .padding(18)
        .feishuPanel()
    }

    private var metricsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("实时指标")
                .font(Theme.sectionTitleFont())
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
                if device.cpuUsage == nil && device.memoryUsage == nil && device.batteryLevel == nil {
                    Text("暂无实时指标")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(maxWidth: .infinity, minHeight: 76)
                        .background(Theme.raisedBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                }
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private var appsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("运行中应用 (\(device.apps.count))")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
            }
            if device.apps.isEmpty {
                Text("暂无运行中的应用")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, minHeight: 88)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                ForEach(device.apps) { app in
                    AppRow(app: app, apiClient: apiClient)
                }
            }
        }
        .padding(16)
        .feishuPanel()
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
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, minHeight: 76)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct AppRow: View {
    let app: Device.RunningApp
    let apiClient: APIClient
    @State private var showConfirm = false
    @State private var killing = false

    var body: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(app.isFront ? Theme.primary : Theme.border)
                .frame(width: 8, height: 8)
            VStack(alignment: .leading, spacing: 2) {
                Text(app.name)
                    .font(Theme.rowTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text("PID: \(app.pid)" + (app.bundleID.isEmpty ? "" : " · \(app.bundleID)"))
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            Spacer()
            if app.isFront {
                StatusPill("前台", color: Theme.primary)
            }
            Button {
                showConfirm = true
            } label: {
                Image(systemName: "xmark.circle")
                    .font(.system(size: 14))
                    .foregroundStyle(Theme.danger.opacity(0.75))
                    .frame(width: 24, height: 24)
            }
            .buttonStyle(.plain)
            .disabled(killing)
            .confirmationDialog("确定要终止 \(app.name)？", isPresented: $showConfirm) {
                Button("终止 (SIGTERM)", role: .destructive) { killApp(force: false) }
                Button("强制终止 (SIGKILL)", role: .destructive) { killApp(force: true) }
                Button("取消", role: .cancel) {}
            }
        }
        .padding(.horizontal, 12)
        .frame(minHeight: 48)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func killApp(force: Bool) {
        killing = true
        Task {
            try? await apiClient.killProcess(pid: app.pid, force: force)
            killing = false
        }
    }
}

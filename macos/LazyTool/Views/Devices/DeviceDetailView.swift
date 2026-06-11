import SwiftUI

public struct DeviceDetailView: View {
    public let device: Device
    public let apiClient: APIClient
    public let onHostAgentProcess: (Device.RunningProcess) -> Void

    public init(
        device: Device,
        apiClient: APIClient,
        onHostAgentProcess: @escaping (Device.RunningProcess) -> Void = { _ in }
    ) {
        self.device = device
        self.apiClient = apiClient
        self.onHostAgentProcess = onHostAgentProcess
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                headerSection
                metricsSection
                appsSection
                processesSection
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

    private var processesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("进程 (\(device.processes.count))")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                if !agentProcesses.isEmpty {
                    StatusPill("AI Agent \(agentProcesses.count)", color: Theme.primary, icon: "sparkles")
                }
            }

            if device.processes.isEmpty {
                Text("暂无进程数据")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, minHeight: 88)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                if !agentProcesses.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Agent 进程")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                        ForEach(agentProcesses) { process in
                            ProcessRow(process: process, apiClient: apiClient, onHostAgentProcess: onHostAgentProcess)
                        }
                    }
                }

                VStack(alignment: .leading, spacing: 8) {
                    Text("资源占用")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                    ForEach(topProcesses) { process in
                        ProcessRow(process: process, apiClient: apiClient)
                    }
                }
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private var agentProcesses: [Device.RunningProcess] {
        device.processes.filter(\.isAgent)
    }

    private var topProcesses: [Device.RunningProcess] {
        Array(
            device.processes
                .filter { !$0.isAgent }
                .sorted { ($0.cpuPercent + $0.memoryPercent) > ($1.cpuPercent + $1.memoryPercent) }
                .prefix(40)
        )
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
        }
        .ltConfirmationDialog(
            "确定要终止 \(app.name)？",
            isPresented: $showConfirm,
            actions: [
                LTDialogAction("终止 (SIGTERM)", role: .destructive) { killApp(force: false) },
                LTDialogAction("强制终止 (SIGKILL)", role: .destructive) { killApp(force: true) }
            ]
        )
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

private struct ProcessRow: View {
    let process: Device.RunningProcess
    let apiClient: APIClient
    let onHostAgentProcess: ((Device.RunningProcess) -> Void)?
    @State private var showConfirm = false
    @State private var showHostPrompt = false
    @State private var killing = false

    init(
        process: Device.RunningProcess,
        apiClient: APIClient,
        onHostAgentProcess: ((Device.RunningProcess) -> Void)? = nil
    ) {
        self.process = process
        self.apiClient = apiClient
        self.onHostAgentProcess = onHostAgentProcess
    }

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: process.isAgent ? "sparkles" : "terminal")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(process.isAgent ? Theme.primary : Theme.textSecondary)
                .frame(width: 30, height: 30)
                .background(process.isAgent ? Theme.primarySoft : Theme.hoverBackground.opacity(0.8))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 8) {
                    Text(process.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    if process.isAgent {
                        StatusPill("Agent", color: Theme.primary)
                    }
                }
                Text("PID: \(process.pid) · CPU \(formatPercent(process.cpuPercent)) · MEM \(formatPercent(process.memoryPercent))")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
                if process.isAgent, let workingDir = process.workingDir, !workingDir.isEmpty {
                    Text("项目目录：\(workingDir)")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Text(process.args.isEmpty ? process.command : process.args)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
            Spacer()
            if canHostInLazyTool {
                Button {
                    showHostPrompt = true
                } label: {
                    Image(systemName: "arrow.triangle.branch")
                        .font(.system(size: 14))
                        .foregroundStyle(Theme.primary)
                        .frame(width: 24, height: 24)
                }
                .buttonStyle(.plain)
                .help("在 LazyTool 启动新的托管会话")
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
        }
        .ltConfirmationDialog(
            "在 LazyTool 重新托管？",
            isPresented: $showHostPrompt,
            message: "这会用同一项目目录启动新的托管会话，不会迁移或接管当前外部进程。",
            actions: [
                LTDialogAction("启动托管会话") {
                    onHostAgentProcess?(process)
                }
            ]
        )
        .ltConfirmationDialog(
            "确定要终止 \(process.name)？",
            isPresented: $showConfirm,
            actions: [
                LTDialogAction("终止 (SIGTERM)", role: .destructive) { killProcess(force: false) },
                LTDialogAction("强制终止 (SIGKILL)", role: .destructive) { killProcess(force: true) }
            ]
        )
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var canHostInLazyTool: Bool {
        guard process.isAgent, onHostAgentProcess != nil else { return false }
        return !(process.workingDir ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func killProcess(force: Bool) {
        killing = true
        Task {
            try? await apiClient.killProcess(pid: process.pid, force: force)
            killing = false
        }
    }

    private func formatPercent(_ value: Double) -> String {
        String(format: "%.1f%%", value)
    }
}

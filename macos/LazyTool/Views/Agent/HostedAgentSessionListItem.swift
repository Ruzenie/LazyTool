import SwiftUI

public struct HostedAgentSessionListItem: View {
    public let session: HostedAgentSession
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(session: HostedAgentSession, isSelected: Bool, isCollapsed: Bool) {
        self.session = session
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
    }

    public var body: some View {
        HStack(spacing: isCollapsed ? 0 : 10) {
            Image(systemName: statusIcon)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(statusColor)
                .frame(width: isCollapsed ? 38 : 30, height: isCollapsed ? 38 : 30)
                .background(isSelected ? Theme.selectedBackground : statusColor.opacity(0.1))
                .clipShape(RoundedRectangle(cornerRadius: isCollapsed ? Theme.cardRadius : 8, style: .continuous))
            if !isCollapsed {
                VStack(alignment: .leading, spacing: 4) {
                    Text(sessionTitle)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        StatusPill(statusLabel, color: statusColor)
                        Text(session.workdir.isEmpty ? "未指定目录" : session.workdir)
                            .font(Theme.metadataFont())
                            .foregroundStyle(Theme.textTertiary)
                            .lineLimit(1)
                    }
                }
                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, isCollapsed ? 0 : 12)
        .frame(height: isCollapsed ? 38 : 62)
        .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
        }
        .help(sessionTitle)
    }

    private var sessionTitle: String {
        "\(session.executor) · PID \(session.pid)"
    }

    private var statusIcon: String {
        if session.waitingInput { return "questionmark.circle" }
        switch session.status {
        case .starting, .running: return "terminal"
        case .completed: return "checkmark.circle"
        case .failed: return "xmark.circle"
        case .cancelled: return "stop.circle"
        }
    }

    private var statusColor: Color {
        if session.waitingInput { return Theme.warning }
        switch session.status {
        case .starting, .running: return Theme.primary
        case .completed: return Theme.success
        case .failed: return Theme.danger
        case .cancelled: return Theme.warning
        }
    }

    private var statusLabel: String {
        if session.waitingInput { return "待确认" }
        switch session.status {
        case .starting: return "启动中"
        case .running: return "运行中"
        case .completed: return "已完成"
        case .failed: return "失败"
        case .cancelled: return "已停止"
        }
    }
}

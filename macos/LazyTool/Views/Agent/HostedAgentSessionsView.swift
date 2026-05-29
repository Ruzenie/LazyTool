import SwiftUI

public struct HostedAgentSessionsView: View {
    @Bindable public var viewModel: HostedAgentSessionViewModel

    public init(viewModel: HostedAgentSessionViewModel) {
        self.viewModel = viewModel
    }

    public var body: some View {
        VStack(spacing: 0) {
            header
            HStack(spacing: 0) {
                controlColumn
                Rectangle()
                    .fill(Theme.separator)
                    .frame(width: Theme.hairline)
                transcriptColumn
            }
        }
        .background(Theme.workspace)
        .task {
            await viewModel.loadSessions()
        }
    }

    private var header: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text("Agent 会话")
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text("由 LazyTool 托管 Codex / Claude Code 的输入输出")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            Button {
                Task { await viewModel.loadSessions() }
            } label: {
                Image(systemName: "arrow.clockwise")
                    .frame(width: 30, height: 30)
            }
            .buttonStyle(.plain)
            .help("刷新会话")
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 14)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private var controlColumn: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                section("新建托管会话", icon: "plus.app") {
                    Picker("执行器", selection: $viewModel.selectedExecutor) {
                        Text("Codex").tag("codex")
                        Text("Claude Code").tag("claude-code")
                        Text("OpenCode").tag("opencode")
                    }
                    .pickerStyle(.segmented)

                    TextField("项目目录，例如 /Users/me/code/project", text: $viewModel.draftWorkdir)
                        .textFieldStyle(.plain)
                        .font(.system(size: 12))
                        .padding(10)
                        .background(Theme.raisedBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))

                    TextField("初始指令", text: $viewModel.draftPrompt, axis: .vertical)
                        .textFieldStyle(.plain)
                        .font(.system(size: 12))
                        .lineLimit(3...6)
                        .padding(10)
                        .background(Theme.raisedBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))

                    Button {
                        Task { await viewModel.startSession() }
                    } label: {
                        HStack {
                            if viewModel.isStarting {
                                ProgressView()
                                    .controlSize(.small)
                            } else {
                                Image(systemName: "play.fill")
                            }
                            Text(viewModel.isStarting ? "启动中" : "启动会话")
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 9)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .disabled(viewModel.isStarting)
                }

                if let session = viewModel.selectedSession {
                    section("当前会话", icon: "terminal") {
                        metadataRow("执行器", session.executor)
                        metadataRow("PID", "\(session.pid)")
                        metadataRow("状态", statusLabel(session.status))
                        metadataRow("目录", session.workdir.isEmpty ? "未指定" : session.workdir)

                        TextField("发送给当前会话", text: $viewModel.inputText, axis: .vertical)
                            .textFieldStyle(.plain)
                            .font(.system(size: 12))
                            .lineLimit(2...5)
                            .padding(10)
                            .background(Theme.raisedBackground)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                            .disabled(!session.isRunning)

                        HStack(spacing: 10) {
                            Button {
                                Task { await viewModel.sendInput() }
                            } label: {
                                Label("发送", systemImage: "paperplane.fill")
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(Theme.primary)
                            .disabled(!session.isRunning || viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)

                            Button {
                                Task { await viewModel.stopSelectedSession() }
                            } label: {
                                Label("停止", systemImage: "stop.fill")
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.bordered)
                            .disabled(!session.isRunning)
                        }
                    }
                }

                if let error = viewModel.errorMessage {
                    Text(error)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.danger)
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.danger.opacity(0.08))
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                }
            }
            .padding(20)
        }
        .frame(width: 360)
        .background(Theme.panelBackground)
    }

    private var transcriptColumn: some View {
        VStack(spacing: 0) {
            if let session = viewModel.selectedSession {
                ScrollView {
                    Text(session.transcript.isEmpty ? "等待输出..." : session.transcript)
                        .font(.system(.body, design: .monospaced))
                        .foregroundStyle(Theme.textPrimary)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                        .padding(18)
                }
                .background(Theme.workspace)
            } else {
                EmptyStateView(
                    icon: "terminal",
                    title: "还没有托管会话",
                    message: "启动 Codex 或 Claude Code 后，输出会实时显示在这里。"
                )
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func section<Content: View>(_ title: String, icon: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text(title)
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            content()
        }
        .padding(16)
        .feishuPanel(cornerRadius: Theme.cardRadius)
    }

    private func metadataRow(_ label: String, _ value: String) -> some View {
        HStack(spacing: 8) {
            Text(label)
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 48, alignment: .leading)
            Text(value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
            Spacer(minLength: 0)
        }
    }

    private func statusLabel(_ status: HostedAgentSession.SessionStatus) -> String {
        switch status {
        case .starting: return "启动中"
        case .running: return "运行中"
        case .completed: return "已完成"
        case .failed: return "失败"
        case .cancelled: return "已停止"
        }
    }
}

private extension HostedAgentSession {
    var isRunning: Bool {
        status == .starting || status == .running
    }
}

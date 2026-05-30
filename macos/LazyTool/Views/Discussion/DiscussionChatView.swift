import SwiftUI
import AppKit

public struct DiscussionChatView: View {
    public let discussion: Discussion
    public let appState: AppState?
    @State private var selectedArtifactTab: ArtifactTab = .solution
    @State private var selectedExecutor = "codex"
    @State private var executionWorkdir = ""
    @State private var isExecutingDispatch = false
    @State private var executionError: String?
    @State private var copyFeedback: String?
    @State private var humanDraft = ""
    @FocusState private var isHumanInputFocused: Bool

    public init(discussion: Discussion, appState: AppState? = nil) {
        self.discussion = discussion
        self.appState = appState
    }

    public var body: some View {
        let snapshot = discussion.commandSnapshot
        VStack(spacing: 0) {
            header(snapshot)
            stageBar(snapshot)
            HStack(spacing: 0) {
                participantColumn(snapshot)
                separator
                chatColumn(snapshot)
                separator
                artifactColumn(snapshot)
            }
        }
        .background(Theme.workspace)
    }

    private var separator: some View {
        Rectangle()
            .fill(Theme.separator)
            .frame(width: Theme.hairline)
    }

    private func header(_ snapshot: DiscussionCommandSnapshot) -> some View {
        HStack(spacing: 14) {
            Image(systemName: "bubble.left.and.bubble.right.fill")
                .font(.system(size: 17, weight: .semibold))
                .foregroundStyle(Theme.primary)
                .frame(width: 38, height: 38)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            VStack(alignment: .leading, spacing: 4) {
                Text(discussion.topic)
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text("\(discussion.participants.count) 位参与者 · \(snapshot.roundLabel)")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 5) {
                HStack(spacing: 8) {
                    StatusPill(snapshot.currentStage.title, color: stageColor(snapshot.currentStage), icon: stageIcon(snapshot.currentStage))
                    Text(snapshot.progressLabel)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(consensusColor(snapshot))
                }
                if snapshot.isPreparing {
                    ProgressView()
                        .controlSize(.small)
                        .frame(width: 96, alignment: .trailing)
                } else {
                    ProgressView(value: progressValue(snapshot))
                        .tint(consensusColor(snapshot))
                        .frame(width: 96)
                }
            }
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

    private func stageBar(_ snapshot: DiscussionCommandSnapshot) -> some View {
        HStack(spacing: 8) {
            ForEach(snapshot.stages, id: \.stage) { item in
                stageItem(item)
            }
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private func stageItem(_ item: DiscussionCommandStageItem) -> some View {
        HStack(spacing: 7) {
            Image(systemName: stageMarkerIcon(item.state))
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(stageStateColor(item))
                .frame(width: 18, height: 18)
                .background(stageStateColor(item).opacity(item.state == .pending ? 0.08 : 0.12))
                .clipShape(Circle())
            Text(item.stage.title)
                .font(.system(size: 12, weight: item.state == .current ? .semibold : .medium))
                .foregroundStyle(item.state == .pending ? Theme.textTertiary : Theme.textPrimary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .frame(height: 30)
        .frame(maxWidth: .infinity)
        .background(item.state == .current ? Theme.primarySoft.opacity(0.72) : Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke(item.state == .current ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func participantColumn(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(spacing: 0) {
            columnHeader(title: "参与角色", icon: "person.2.fill", trailing: "\(discussion.participants.count)")
            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    ForEach(discussion.participants) { participant in
                        participantRow(participant)
                    }
                    pipelineBlock(snapshot)
                }
                .padding(14)
            }
        }
        .frame(width: 226)
        .background(Theme.panelBackground)
    }

    private func participantRow(_ participant: Discussion.Participant) -> some View {
        HStack(alignment: .top, spacing: 10) {
            avatar(name: participant.name, size: 30)
            VStack(alignment: .leading, spacing: 4) {
                Text(participant.name)
                    .font(Theme.rowTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text(participant.role)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                if let model = participant.model, !model.isEmpty {
                    Text(model)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func pipelineBlock(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("流程")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            ForEach(snapshot.stages, id: \.stage) { item in
                HStack(spacing: 8) {
                    Circle()
                        .fill(stageStateColor(item))
                        .frame(width: 7, height: 7)
                    Text(item.stage.title)
                        .font(Theme.metadataFont())
                        .foregroundStyle(item.state == .pending ? Theme.textTertiary : Theme.textSecondary)
                    Spacer()
                    Text(stageStateLabel(item.state))
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(stageStateColor(item))
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func chatColumn(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(spacing: 0) {
            columnHeader(title: "讨论记录", icon: "text.bubble.fill", trailing: "\(discussion.messages.count)")
            ScrollView {
                LazyVStack(spacing: 12) {
                    if discussion.messages.isEmpty {
                        emptyBlock("暂无讨论记录")
                    } else {
                        ForEach(discussion.messages) { message in
                            messageRow(message)
                        }
                    }
                }
                .padding(18)
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }
            composerBar(snapshot)
        }
        .frame(minWidth: 360, maxWidth: .infinity)
        .background(Theme.workspace)
    }

    private func messageRow(_ message: Discussion.DiscussionMessage) -> some View {
        let participant = participant(for: message)
        let isHuman = message.isHumanInput
        return HStack(alignment: .top, spacing: 10) {
            if isHuman {
                Spacer(minLength: 60)
            } else {
                avatar(name: participant?.name ?? "?", size: 32)
            }
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    if isHuman {
                        Spacer(minLength: 0)
                    }
                    Text(isHuman ? "我" : participant?.name ?? "未知")
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    if let role = participant?.role, !isHuman {
                        StatusPill(role, color: Theme.textTertiary)
                    }
                    StatusPill("第 \(message.round) 轮", color: Theme.primary)
                    if !isHuman {
                        Spacer(minLength: 0)
                    }
                }
                MarkdownText(message.content, color: Theme.textSecondary)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(isHuman ? Theme.primarySoft.opacity(0.82) : Theme.cardBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                            .stroke(isHuman ? Theme.primary.opacity(0.18) : Theme.separator, lineWidth: Theme.hairline)
                    }
            }
            if !isHuman {
                Spacer(minLength: 60)
            }
        }
    }

    private func composerBar(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(spacing: 8) {
            HStack(spacing: 10) {
                StatusPill(snapshot.currentStage == .discussing ? "讨论模式" : "方案模式", color: stageColor(snapshot.currentStage), icon: "slider.horizontal.3")
                Text(snapshot.currentStage == .discussing ? "参与讨论会进入后续方案上下文" : "可以补充约束后重新生成产物")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
                Spacer()
                if let copyFeedback {
                    Text(copyFeedback)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.success)
                }
            }
            HStack(alignment: .bottom, spacing: 10) {
                TextField("以用户身份参与讨论...", text: $humanDraft, axis: .vertical)
                    .textFieldStyle(.plain)
                    .font(.system(size: 13))
                    .lineLimit(1...4)
                    .focused($isHumanInputFocused)
                    .onSubmit(sendHumanMessage)
                Button(action: sendHumanMessage) {
                    Image(systemName: "paperplane.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: 30, height: 30)
                        .background(canSendHumanMessage ? Theme.primary : Theme.textTertiary.opacity(0.42))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(!canSendHumanMessage)
                .help("发送到讨论")
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isHumanInputFocused ? Theme.primary.opacity(0.24) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .padding(14)
        .background(Theme.panelBackground)
        .overlay(alignment: .top) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private func artifactColumn(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(spacing: 0) {
            columnHeader(title: "方案产物", icon: "doc.text.fill", trailing: artifactStatus(snapshot))
            Picker("", selection: $selectedArtifactTab) {
                ForEach(ArtifactTab.allCases) { tab in
                    Text(tab.title).tag(tab)
                }
            }
            .labelsHidden()
            .pickerStyle(.segmented)
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .background(Theme.panelBackground)
            .overlay(alignment: .bottom) {
                Rectangle()
                    .fill(Theme.separator)
                    .frame(height: Theme.hairline)
            }

            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    artifactContent(snapshot)
                    if selectedArtifactTab == .dispatch {
                        dispatchExecutionControls(snapshot)
                    }
                    followUpActions(snapshot)
                }
                .padding(14)
            }
        }
        .frame(width: 330)
        .background(Theme.panelBackground)
    }

    @ViewBuilder
    private func artifactContent(_ snapshot: DiscussionCommandSnapshot) -> some View {
        switch selectedArtifactTab {
        case .solution:
            artifactSection(title: "方案总结", icon: "checklist.checked") {
                if let summary = snapshot.finalSummary {
                    MarkdownText(summary, color: Theme.textSecondary)
                } else if let solutionDraft = snapshot.solutionDraft {
                    MarkdownText(solutionDraft, color: Theme.textSecondary)
                } else {
                    emptyBlock("暂无方案")
                }
            }
        case .plan:
            artifactSection(title: "计划拆分", icon: "list.number") {
                if let planDraft = snapshot.planDraft {
                    MarkdownText(planDraft, color: Theme.textSecondary)
                } else if snapshot.planSteps.isEmpty {
                    artifactEmptyBlock("暂无拆分计划", actionTitle: "拆分计划", type: .plan)
                } else {
                    VStack(alignment: .leading, spacing: 8) {
                        ForEach(Array(snapshot.planSteps.enumerated()), id: \.offset) { index, step in
                            planStepRow(index: index, step: step)
                        }
                    }
                }
            }
        case .dispatch:
            artifactSection(title: "任务单草案", icon: "paperplane") {
                if let dispatchDraft = snapshot.dispatchDraft {
                    MarkdownText(dispatchDraft, color: Theme.textSecondary)
                } else {
                    artifactEmptyBlock("暂无任务单草案", actionTitle: "整理任务单", type: .dispatch)
                }
            }
        case .risks:
            artifactSection(title: "风险与待确认", icon: "exclamationmark.triangle") {
                VStack(alignment: .leading, spacing: 12) {
                    compactList(title: "待确认", values: snapshot.unresolvedQuestions, empty: "无待确认项")
                    compactList(title: "分歧信号", values: snapshot.divergentSignals, empty: "暂无风险分歧")
                }
            }
        }
    }

    private func artifactSection<Content: View>(
        title: String,
        icon: String,
        @ViewBuilder content: () -> Content
    ) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 7) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text(title)
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            content()
                .padding(12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
    }

    private func followUpActions(_ snapshot: DiscussionCommandSnapshot) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 7) {
                Image(systemName: "arrow.triangle.branch")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text("后续动作")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 132), spacing: 8)], spacing: 8) {
                actionButton(title: artifactButtonTitle(.solution), icon: "doc.text") {
                    generateArtifact(.solution)
                }
                .disabled(isGenerating(.solution))
                actionButton(title: artifactButtonTitle(.plan), icon: "list.number") {
                    generateArtifact(.plan)
                }
                .disabled(isGenerating(.plan))
                actionButton(title: artifactButtonTitle(.dispatch), icon: "paperplane") {
                    generateArtifact(.dispatch)
                }
                .disabled(isGenerating(.dispatch))
                actionButton(title: "复制方案", icon: "doc.on.doc") {
                    copyPlan(snapshot)
                }
                actionButton(title: "新建讨论", icon: "plus.bubble") {
                    appState?.discussionVM.startNewDiscussion()
                }
                actionButton(title: "任务历史", icon: "clock.arrow.circlepath") {
                    appState?.currentPage = .tasks
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func dispatchExecutionControls(_ snapshot: DiscussionCommandSnapshot) -> some View {
        let ready = canExecuteDispatch(snapshot)
        return VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 7) {
                Image(systemName: "play.circle.fill")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text("托管执行")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                StatusPill(ready ? "需确认" : "缺少计划", color: ready ? Theme.warning : Theme.textTertiary)
            }

            HStack(spacing: 10) {
                Text("执行器")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(1)
                    .fixedSize()
                Picker("", selection: $selectedExecutor) {
                    Text("Codex").tag("codex")
                    Text("Claude Code").tag("claude-code")
                    Text("OpenCode").tag("opencode")
                }
                .labelsHidden()
                .pickerStyle(.segmented)
            }

            DirectoryPickerField("项目目录（可选）", path: $executionWorkdir)

            Button {
                executeDispatch()
            } label: {
                HStack(spacing: 8) {
                    if isExecutingDispatch {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Image(systemName: "play.fill")
                    }
                    Text(isExecutingDispatch ? "启动中" : "启动托管执行")
                        .lineLimit(1)
                }
                .font(.system(size: 12, weight: .semibold))
                .frame(maxWidth: .infinity)
                .frame(height: 34)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .tint(Theme.primary)
            .disabled(!ready || isExecutingDispatch || appState == nil)
            .help("用当前任务单或计划草案启动一个结构化 Agent 会话")

            Text(ready ? "会创建 \(selectedExecutorLabel) 对话会话，并把方案、计划和任务单作为初始指令。" : "先整理任务单或拆分计划后再下发执行。")
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
                .fixedSize(horizontal: false, vertical: true)

            if let executionError {
                Text(executionError)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.danger)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(ready ? Theme.primary.opacity(0.16) : Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func artifactEmptyBlock(_ title: String, actionTitle: String, type: DiscussionArtifactType) -> some View {
        VStack(spacing: 10) {
            Text(title)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
            Button {
                generateArtifact(type)
            } label: {
                HStack(spacing: 6) {
                    if isGenerating(type) {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Image(systemName: type == .plan ? "list.number" : "paperplane")
                    }
                    Text(isGenerating(type) ? "生成中" : actionTitle)
                }
                .font(.system(size: 12, weight: .medium))
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(isGenerating(type))
        }
        .frame(maxWidth: .infinity, minHeight: 76)
    }

    private func compactList(title: String, values: [String], empty: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textSecondary)
            if values.isEmpty {
                Text(empty)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            } else {
                ForEach(Array(values.enumerated()), id: \.offset) { _, value in
                    HStack(alignment: .top, spacing: 7) {
                        Circle()
                            .fill(Theme.warning)
                            .frame(width: 6, height: 6)
                            .padding(.top, 5)
                        Text(value)
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.textSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        }
    }

    private func planStepRow(index: Int, step: String) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Text("\(index + 1)")
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: 18, height: 18)
                .background(Theme.primary)
                .clipShape(Circle())
            Text(step)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
    }

    private func columnHeader(title: String, icon: String, trailing: String) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.primary)
            Text(title)
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            Spacer()
            StatusPill(trailing, color: Theme.textTertiary)
        }
        .padding(.horizontal, 14)
        .frame(height: 46)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private func avatar(name: String, size: CGFloat) -> some View {
        Circle()
            .fill(Theme.primarySoft)
            .frame(width: size, height: size)
            .overlay(
                Text(String(name.prefix(1)))
                    .font(.system(size: max(10, size * 0.36), weight: .semibold))
                    .foregroundStyle(Theme.primary)
            )
    }

    private func emptyBlock(_ title: String) -> some View {
        Text(title)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, minHeight: 70)
            .background(Theme.hoverBackground.opacity(0.65))
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func actionButton(title: String, icon: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .semibold))
                Text(title)
                    .lineLimit(1)
            }
            .font(.system(size: 12, weight: .medium))
            .foregroundStyle(Theme.primary)
            .padding(.horizontal, 10)
            .frame(maxWidth: .infinity)
            .frame(height: 30)
            .background(Theme.primarySoft.opacity(0.76))
            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
        .buttonStyle(.plain)
    }

    private func participant(for message: Discussion.DiscussionMessage) -> Discussion.Participant? {
        discussion.participants.first { $0.id == message.participantID }
    }

    private var canSendHumanMessage: Bool {
        !humanDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func progressValue(_ snapshot: DiscussionCommandSnapshot) -> Double {
        if snapshot.isStreaming {
            let rounds = max(discussion.maxRounds, 1)
            return min(0.95, max(0.08, Double(discussion.currentRound) / Double(rounds)))
        }
        return snapshot.normalizedConsensusScore
    }

    private func consensusColor(_ snapshot: DiscussionCommandSnapshot) -> Color {
        if snapshot.isStreaming {
            return Theme.primary
        }
        return snapshot.normalizedConsensusScore >= 0.8 ? Theme.success : Theme.primary
    }

    private func stageColor(_ stage: DiscussionCommandStage) -> Color {
        switch stage {
        case .discussing: Theme.primary
        case .solution: Theme.success
        case .plan: Theme.warning
        case .dispatch: Theme.textTertiary
        }
    }

    private func stageIcon(_ stage: DiscussionCommandStage) -> String {
        switch stage {
        case .discussing: "bubble.left.and.bubble.right.fill"
        case .solution: "doc.text.fill"
        case .plan: "list.number"
        case .dispatch: "paperplane.fill"
        }
    }

    private func stageMarkerIcon(_ state: DiscussionCommandStageState) -> String {
        switch state {
        case .completed: "checkmark"
        case .current: "dot.radiowaves.left.and.right"
        case .pending: "circle"
        }
    }

    private func stageStateColor(_ item: DiscussionCommandStageItem) -> Color {
        switch item.state {
        case .completed: Theme.success
        case .current: stageColor(item.stage)
        case .pending: Theme.textTertiary
        }
    }

    private func stageStateLabel(_ state: DiscussionCommandStageState) -> String {
        switch state {
        case .completed: "完成"
        case .current: "当前"
        case .pending: "待定"
        }
    }

    private func artifactStatus(_ snapshot: DiscussionCommandSnapshot) -> String {
        if isGenerating(.solution) || isGenerating(.plan) || isGenerating(.dispatch) {
            return "生成中"
        }
        if snapshot.dispatchDraft != nil {
            return "待下发"
        }
        if snapshot.planDraft != nil {
            return "已拆分"
        }
        if snapshot.finalSummary != nil || snapshot.solutionDraft != nil {
            return "有方案"
        }
        return "待产出"
    }

    private func copyPlan(_ snapshot: DiscussionCommandSnapshot) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(planText(snapshot), forType: .string)
        copyFeedback = "已复制"
    }

    private func generateArtifact(_ type: DiscussionArtifactType) {
        guard let appState else { return }
        Task {
            await appState.discussionVM.generateArtifact(type, for: discussion.id)
            await MainActor.run {
                selectedArtifactTab = artifactTab(for: type)
            }
        }
    }

    private func sendHumanMessage() {
        let text = humanDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, let appState else { return }
        humanDraft = ""
        appState.discussionVM.addHumanMessage(text, to: discussion.id)
    }

    private func executeDispatch() {
        guard let appState else { return }
        let dispatchDraft = DiscussionDispatchDraft(discussion: discussion, workdir: executionWorkdir)
        guard dispatchDraft.isReady else { return }

        Task {
            await MainActor.run {
                isExecutingDispatch = true
                executionError = nil
            }
            do {
                let session = try await appState.apiClient.startAgentSession(
                    executor: selectedExecutor,
                    workdir: dispatchDraft.trimmedWorkdir,
                    prompt: dispatchDraft.prompt,
                    mode: HostedAgentSession.SessionMode.headless.rawValue
                )
                await MainActor.run {
                    appState.hostedAgentVM.select(session)
                    appState.discussionVM.markExecuted(discussion.id)
                    appState.currentPage = .agents
                    appState.addNotification(
                        title: "讨论任务已启动托管执行",
                        message: "已创建 \(selectedExecutorLabel) 对话会话。",
                        level: .success,
                        page: .agents
                    )
                }
            } catch {
                await MainActor.run {
                    executionError = error.localizedDescription
                    appState.addNotification(
                        title: "讨论任务启动失败",
                        message: error.localizedDescription,
                        level: .error,
                        page: .discussion
                    )
                }
            }
            await MainActor.run { isExecutingDispatch = false }
        }
    }

    private func isGenerating(_ type: DiscussionArtifactType) -> Bool {
        appState?.discussionVM.isGeneratingArtifact(discussion.id, type: type) ?? false
    }

    private func canExecuteDispatch(_ snapshot: DiscussionCommandSnapshot) -> Bool {
        snapshot.dispatchDraft != nil || snapshot.planDraft != nil
    }

    private func artifactButtonTitle(_ type: DiscussionArtifactType) -> String {
        if isGenerating(type) {
            return "生成中"
        }
        switch type {
        case .solution: return "生成方案"
        case .plan: return "拆分计划"
        case .dispatch: return "整理任务单"
        }
    }

    private func artifactTab(for type: DiscussionArtifactType) -> ArtifactTab {
        switch type {
        case .solution: .solution
        case .plan: .plan
        case .dispatch: .dispatch
        }
    }

    private func planText(_ snapshot: DiscussionCommandSnapshot) -> String {
        let steps = snapshot.planSteps.enumerated()
            .map { "\($0.offset + 1). \($0.element)" }
            .joined(separator: "\n")
        return """
        \(discussion.topic)

        方案总结：
        \(snapshot.finalSummary ?? "暂无方案")

        计划拆分：
        \(steps.isEmpty ? "暂无拆分计划" : steps)
        """
    }

    private var selectedExecutorLabel: String {
        switch selectedExecutor {
        case "claude-code": "Claude Code"
        case "opencode": "OpenCode"
        default: "Codex"
        }
    }

    private enum ArtifactTab: String, CaseIterable, Identifiable {
        case solution
        case plan
        case dispatch
        case risks

        var id: String { rawValue }

        var title: String {
            switch self {
            case .solution: "方案"
            case .plan: "计划"
            case .dispatch: "下发"
            case .risks: "风险"
            }
        }
    }
}

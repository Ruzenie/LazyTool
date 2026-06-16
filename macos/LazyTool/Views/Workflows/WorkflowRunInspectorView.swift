import SwiftUI

public struct WorkflowRunInspectorView: View {
    public let workflowNode: WorkflowNode
    public let runNode: WorkflowRunNode
    public let onResume: (Bool, String) -> Void
    public let onRetry: () -> Void

    @State private var selectedTab: WorkflowRunInspectorTab = .output
    @State private var resumeComment = ""
    @Environment(\.windowWidth) private var windowWidth

    public init(
        workflowNode: WorkflowNode,
        runNode: WorkflowRunNode,
        onResume: @escaping (Bool, String) -> Void,
        onRetry: @escaping () -> Void
    ) {
        self.workflowNode = workflowNode
        self.runNode = runNode
        self.onResume = onResume
        self.onRetry = onRetry
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
                .padding(.horizontal, 16)
                .padding(.top, 16)
                .padding(.bottom, 12)

            LTSegmentedControl(
                selection: $selectedTab,
                options: WorkflowRunInspectorTab.allCases.map {
                    LTDropdownOption($0, title: $0.title)
                }
            )
            .padding(.horizontal, 16)
            .padding(.bottom, 12)

            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    tabContent
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 12)
            }

            Divider()
                .padding(.horizontal, 16)

            controls
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
        }
        .frame(width: min(340, max(280, windowWidth * 0.32)))
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Theme.separator.opacity(0.82), lineWidth: Theme.hairline)
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: runNode.status.icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(runNode.status.color)
                .frame(width: 28, height: 28)
                .background(runNode.status.color.opacity(0.12))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            VStack(alignment: .leading, spacing: 5) {
                Text(runNode.title)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)

                Text(runNode.type.rawValue)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)

                HStack(spacing: 6) {
                    StatusPill(runNode.status.label, color: runNode.status.color, icon: runNode.status.icon)
                    if let duration = runNode.durationMS {
                        StatusPill("\(duration) ms", color: Theme.textTertiary, icon: "timer")
                    }
                }
            }

            Spacer(minLength: 0)
        }
    }

    @ViewBuilder
    private var tabContent: some View {
        switch selectedTab {
        case .config:
            keyValueRows(workflowNode.config, emptyText: "暂无配置")
        case .input:
            keyValueRows(runNode.input, emptyText: "暂无输入")
        case .output:
            VStack(alignment: .leading, spacing: 10) {
                keyValueRows(runNode.output, emptyText: "暂无输出")
                outputRefs
                if let error = runNode.error, !error.isEmpty {
                    labeledText("错误", value: error, color: Theme.danger)
                }
            }
        case .logs:
            logRows
        }
    }

    private var outputRefs: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !runNode.outputRefs.isEmpty {
                Text("本次产出")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)

                ForEach(runNode.outputRefs) { ref in
                    HStack(spacing: 8) {
                        Image(systemName: outputRefIcon(ref))
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(outputRefColor(ref))
                            .frame(width: 18, height: 18)
                            .background(outputRefColor(ref).opacity(0.12))
                            .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))

                        VStack(alignment: .leading, spacing: 2) {
                            Text(outputRefTitle(ref))
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(1)
                            Text(outputRefDetail(ref))
                                .font(.system(size: 10))
                                .foregroundStyle(Theme.textTertiary)
                                .lineLimit(1)
                        }

                        Spacer(minLength: 0)
                    }
                    .padding(8)
                    .background(Theme.workspace.opacity(0.58))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
            }
        }
    }

    private var controls: some View {
        VStack(alignment: .leading, spacing: 10) {
            if runNode.status == .waiting {
                VStack(alignment: .leading, spacing: 7) {
                    Text("备注")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)

                    LTTextArea("备注", text: $resumeComment, height: 72)

                    HStack(spacing: 8) {
                        Button(role: .destructive) {
                            onResume(false, resumeComment)
                            resumeComment = ""
                        } label: {
                            Label("拒绝", systemImage: "xmark")
                        }

                        Button {
                            onResume(true, resumeComment)
                            resumeComment = ""
                        } label: {
                            Label("批准", systemImage: "checkmark")
                        }
                    }
                    .controlSize(.small)
                }
            }

            Divider()

            Button {
                onRetry()
            } label: {
                Label("重试节点", systemImage: "arrow.clockwise")
            }
            .controlSize(.small)
            .disabled(runNode.status == .running)
            .help(runNode.status == .running ? "运行中的节点不可重试" : "重新运行当前节点")
        }
    }

    private var logRows: some View {
        VStack(alignment: .leading, spacing: 8) {
            if runNode.logs.isEmpty {
                emptyText("暂无日志")
            } else {
                ForEach(Array(runNode.logs.enumerated()), id: \.offset) { _, line in
                    Text(line)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(Theme.textSecondary)
                        .textSelection(.enabled)
                        .lineLimit(4)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(8)
                        .background(Theme.workspace.opacity(0.58))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
            }
        }
    }

    private func keyValueRows(_ values: [String: JSONValue], emptyText empty: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if values.isEmpty {
                emptyText(empty)
            } else {
                ForEach(values.keys.sorted(), id: \.self) { key in
                    if let value = values[key] {
                        labeledText(key, value: workflowRunJSONDisplayString(value), color: Theme.textPrimary)
                    }
                }
            }
        }
    }

    private func labeledText(_ label: String, value: String, color: Color) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)

            Text(value.isEmpty ? "空" : value)
                .font(.system(size: 12))
                .foregroundStyle(color)
                .textSelection(.enabled)
                .lineLimit(8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(8)
                .background(Theme.workspace.opacity(0.58))
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
    }

    private func emptyText(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func outputRefTitle(_ ref: WorkflowOutputRef) -> String {
        if !ref.portID.isEmpty {
            return ref.portID
        }
        return ref.type.rawValue
    }

    private func outputRefDetail(_ ref: WorkflowOutputRef) -> String {
        switch ref.status {
        case .stored:
            return ref.resultID ?? ref.assetID ?? ref.uri ?? "已保存"
        case .failed:
            return ref.error ?? "保存失败"
        case .skipped:
            return ref.error ?? "未保存"
        }
    }

    private func outputRefColor(_ ref: WorkflowOutputRef) -> Color {
        switch ref.status {
        case .stored:
            return Theme.success
        case .failed:
            return Theme.danger
        case .skipped:
            return Theme.textTertiary
        }
    }

    private func outputRefIcon(_ ref: WorkflowOutputRef) -> String {
        switch ref.status {
        case .stored:
            return ref.assetID == nil ? "doc.text.fill" : "tray.and.arrow.down.fill"
        case .failed:
            return "exclamationmark.triangle.fill"
        case .skipped:
            return "minus.circle"
        }
    }
}

private enum WorkflowRunInspectorTab: CaseIterable, Identifiable {
    case config
    case input
    case output
    case logs

    var id: Self { self }

    var title: String {
        switch self {
        case .config: return "配置"
        case .input: return "输入"
        case .output: return "输出"
        case .logs: return "日志"
        }
    }
}

private func workflowRunJSONDisplayString(_ value: JSONValue) -> String {
    switch value {
    case .object, .array:
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        guard let data = try? encoder.encode(value),
              let text = String(data: data, encoding: .utf8) else {
            return value.displayText
        }
        return text
    case .string, .number, .bool, .null:
        return workflowJSONDisplayString(value)
    }
}

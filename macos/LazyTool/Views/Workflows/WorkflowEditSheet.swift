import SwiftUI

public struct WorkflowEditSheet: View {
    public let workflow: Workflow
    public let onSave: (String, String) -> Void
    public let onCancel: () -> Void

    @State private var draftName: String
    @State private var draftDescription: String

    public init(
        workflow: Workflow,
        onSave: @escaping (String, String) -> Void,
        onCancel: @escaping () -> Void
    ) {
        self.workflow = workflow
        self.onSave = onSave
        self.onCancel = onCancel
        _draftName = State(initialValue: workflow.name)
        _draftDescription = State(initialValue: workflow.description)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text("编辑工作流")
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)

            VStack(alignment: .leading, spacing: 6) {
                Text("名称")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                LTTextInput("工作流名称", text: $draftName)
            }

            VStack(alignment: .leading, spacing: 6) {
                Text("简介")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                LTTextArea("工作流简介", text: $draftDescription, height: 110)
            }

            HStack {
                Spacer()
                Button("取消", action: onCancel)
                Button("保存") {
                    onSave(
                        draftName.trimmingCharacters(in: .whitespacesAndNewlines),
                        draftDescription.trimmingCharacters(in: .whitespacesAndNewlines)
                    )
                }
                .keyboardShortcut(.defaultAction)
                .disabled(draftName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .padding(18)
        .frame(width: 420)
        .background(Theme.panelBackground)
    }
}

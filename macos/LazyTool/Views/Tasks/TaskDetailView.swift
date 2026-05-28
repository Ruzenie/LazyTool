import SwiftUI

public struct TaskDetailView: View {
    public let task: TaskRecord
    public init(task: TaskRecord) { self.task = task }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                HStack {
                    Text(task.name).font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.textPrimary)
                    Spacer()
                }
                if let output = task.output {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("执行日志").font(.system(size: 13, weight: .semibold))
                        Text(output).font(.system(size: 12, design: .monospaced)).padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading).background(Color.black.opacity(0.9)).foregroundStyle(.white).cornerRadius(8)
                    }
                }
            }.padding(24)
        }.background(Color.white)
    }
}

import SwiftUI

public struct ExecutionPanel: View {
    public let discussion: Discussion
    public let appState: AppState
    @State private var selectedAI: String = ""
    @State private var selectedDeviceIDs: Set<String> = []
    @State private var refinedSteps: [String] = []
    @State private var isRefining = false

    public init(discussion: Discussion, appState: AppState) {
        self.discussion = discussion; self.appState = appState
    }

    public var body: some View {
        HStack(spacing: 0) {
            summaryColumn
            Divider()
            executionColumn
        }.background(Color.white)
        .onAppear { if let first = discussion.participants.first { selectedAI = first.id } }
    }

    private var summaryColumn: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 8) {
                Image(systemName: "checkmark.circle.fill").foregroundStyle(Theme.success)
                Text("共识已达成").font(.system(size: 14, weight: .semibold)).foregroundStyle(Theme.success)
            }
            if let summary = discussion.summary {
                Text(summary).font(.system(size: 13)).padding(12).background(Theme.primary.opacity(0.04)).cornerRadius(8)
            }
            ForEach(discussion.participants) { p in
                HStack(spacing: 8) {
                    Circle().fill(Theme.primary.opacity(0.15)).frame(width: 24, height: 24)
                        .overlay(Text(String(p.name.prefix(1))).font(.system(size: 10, weight: .semibold)).foregroundStyle(Theme.primary))
                    Text(p.name).font(.system(size: 12, weight: .medium))
                    Spacer()
                    Image(systemName: "checkmark.circle.fill").font(.system(size: 12)).foregroundStyle(Theme.success)
                }
            }
            Spacer()
        }.padding(20).frame(width: 300)
    }

    private var executionColumn: some View {
        VStack(spacing: 0) {
            HStack {
                Text("执行面板").font(.system(size: 15, weight: .semibold))
                Spacer()
            }.padding(20).background(Color.white)
            ScrollView {
                VStack(spacing: 16) {
                    stepCard(number: 1, title: "指派 AI 细化方案") {
                        if refinedSteps.isEmpty {
                            Button("开始细化") { refine() }.buttonStyle(.borderedProminent).tint(Theme.primary).font(.system(size: 12))
                        } else {
                            VStack(alignment: .leading, spacing: 4) {
                                ForEach(Array(refinedSteps.enumerated()), id: \.offset) { idx, step in
                                    Text("\(idx+1). \(step)").font(.system(size: 12))
                                }
                            }.padding(12).background(Theme.background).cornerRadius(8)
                        }
                    }
                    stepCard(number: 2, title: "选择目标设备") {
                        ForEach(appState.deviceVM.devices) { device in
                            HStack(spacing: 8) {
                                Image(systemName: selectedDeviceIDs.contains(device.id) ? "checkmark.square.fill" : "square")
                                    .foregroundStyle(selectedDeviceIDs.contains(device.id) ? Theme.primary : Theme.border)
                                    .onTapGesture { toggleDevice(device.id) }
                                Text(device.name).font(.system(size: 12))
                                Spacer()
                                Circle().fill(device.isOnline ? Theme.success : Theme.border).frame(width: 6, height: 6)
                            }
                        }
                    }
                    stepCard(number: 3, title: "确认并执行") {
                        Button { execute() } label: {
                            HStack { Image(systemName: "checkmark"); Text("一键下发执行") }.frame(maxWidth: .infinity).padding(.vertical, 10)
                        }.buttonStyle(.borderedProminent).tint(Theme.primary).disabled(selectedDeviceIDs.isEmpty || refinedSteps.isEmpty)
                        Text("将向 \(selectedDeviceIDs.count) 台设备下发 \(refinedSteps.count) 条指令").font(.system(size: 11)).foregroundStyle(Theme.textTertiary)
                    }
                }.padding(20)
            }.background(Theme.background)
        }
    }

    private func stepCard<Content: View>(number: Int, title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text("\(number)").font(.system(size: 11, weight: .semibold)).foregroundStyle(.white)
                    .frame(width: 22, height: 22).background(Theme.primary).clipShape(Circle())
                Text(title).font(.system(size: 13, weight: .semibold))
            }
            content()
        }.padding(16).background(Color.white).cornerRadius(10).overlay(RoundedRectangle(cornerRadius: 10).stroke(Theme.border))
    }

    private func toggleDevice(_ id: String) {
        if selectedDeviceIDs.contains(id) { selectedDeviceIDs.remove(id) } else { selectedDeviceIDs.insert(id) }
    }

    private func refine() {
        isRefining = true
        Task {
            try await Task.sleep(for: .seconds(1))
            await MainActor.run {
                refinedSteps = ["安装依赖到目标设备", "创建定时任务配置", "配置 API 调用参数", "设置通知推送", "启用失败重试机制"]
                isRefining = false
            }
        }
    }

    private func execute() {
        Task {
            for deviceID in selectedDeviceIDs {
                _ = try? await appState.apiClient.createTask(prompt: refinedSteps.joined(separator: "\n"), deviceID: deviceID)
            }
            await MainActor.run { appState.currentPage = .tasks }
        }
    }
}

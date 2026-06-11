import SwiftUI

public struct AssetOperationPlanSheet: View {
    public let asset: AssetSummary?
    @Binding public var operationType: AssetOperationType
    @Binding public var targetPath: String
    public let isPlanning: Bool
    public let onCreate: () -> Void
    public let onCancel: () -> Void

    public init(
        asset: AssetSummary?,
        operationType: Binding<AssetOperationType>,
        targetPath: Binding<String>,
        isPlanning: Bool,
        onCreate: @escaping () -> Void,
        onCancel: @escaping () -> Void
    ) {
        self.asset = asset
        self._operationType = operationType
        self._targetPath = targetPath
        self.isPlanning = isPlanning
        self.onCreate = onCreate
        self.onCancel = onCancel
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("创建文件操作计划")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text(asset?.title ?? "未选择资产")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Spacer()
                Button(action: onCancel) {
                    Image(systemName: "xmark")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 28, height: 28)
                        .background(Theme.hoverBackground)
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("关闭")
            }

            Picker("操作", selection: $operationType) {
                Text("重命名").tag(AssetOperationType.rename)
                Text("移动").tag(AssetOperationType.move)
                Text("复制").tag(AssetOperationType.copy)
                Text("删除").tag(AssetOperationType.delete)
            }
            .pickerStyle(.segmented)

            VStack(alignment: .leading, spacing: 7) {
                Text(operationType == .delete ? "目标路径（删除可留空）" : "目标路径")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                TextField("输入目标路径", text: $targetPath)
                    .textFieldStyle(.plain)
                    .font(.system(size: 12, design: .monospaced))
                    .padding(.horizontal, 12)
                    .frame(height: 34)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
            }

            if let asset {
                VStack(alignment: .leading, spacing: 8) {
                    AssetPlanPreviewRow(title: "当前路径", value: asset.managedPath.isEmpty ? asset.originalPath : asset.managedPath)
                    AssetPlanPreviewRow(title: "操作类型", value: operationTitle(operationType))
                }
                .padding(12)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }

            HStack {
                Button("取消", action: onCancel)
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                Spacer()
                Button {
                    onCreate()
                } label: {
                    if isPlanning {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Label("创建计划", systemImage: "checkmark.circle")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .tint(Theme.primary)
                .disabled(asset == nil || isPlanning || (operationType != .delete && targetPath.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
            }
        }
        .padding(20)
        .frame(width: 460)
        .background(Theme.panelBackground)
    }

    private func operationTitle(_ type: AssetOperationType) -> String {
        switch type {
        case .move: return "移动"
        case .copy: return "复制"
        case .rename: return "重命名"
        case .delete: return "删除"
        case .tag: return "标签"
        case .mixed: return "混合"
        }
    }
}

private struct AssetPlanPreviewRow: View {
    let title: String
    let value: String

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Text(title)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 64, alignment: .leading)
            Text(value.isEmpty ? "-" : value)
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
                .truncationMode(.middle)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

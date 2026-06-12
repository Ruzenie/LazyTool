import SwiftUI

public struct AssetSourceCreateForm: View {
    @Bindable public var viewModel: AssetViewModel
    @Binding public var title: String
    @Binding public var path: String
    @Binding public var type: AssetSourceType
    public let onClose: () -> Void

    public init(
        viewModel: AssetViewModel,
        title: Binding<String>,
        path: Binding<String>,
        type: Binding<AssetSourceType>,
        onClose: @escaping () -> Void
    ) {
        self.viewModel = viewModel
        self._title = title
        self._path = path
        self._type = type
        self.onClose = onClose
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 10) {
                Text("添加文件来源")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 26, height: 26)
                        .background(Theme.hoverBackground)
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("关闭")
                .accessibilityLabel("关闭添加来源")
            }

            LTSegmentedControl(
                selection: $type,
                options: [
                    LTDropdownOption(.generated, title: "托管资产"),
                    LTDropdownOption(.manualImport, title: "手动导入"),
                    LTDropdownOption(.watchedFolder, title: "监控目录")
                ]
            )

            LTTextInput("名称", text: $title)

            LTTextInput("跨平台路径，例如 /home/me/Downloads 或 D:\\Work", text: $path)

            Button {
                Task {
                    await viewModel.createSource(title: title, path: path, type: type)
                    if viewModel.errorMessage == nil {
                        title = ""
                        path = ""
                        onClose()
                    }
                }
            } label: {
                Label("添加来源", systemImage: "plus")
                    .font(.system(size: 12, weight: .semibold))
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .tint(Theme.primary)
            .disabled(title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || path.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding(12)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

import SwiftUI

public struct DirectoryPickerField: View {
    @Binding private var path: String
    private let placeholder: String

    public init(_ placeholder: String, path: Binding<String>) {
        self.placeholder = placeholder
        self._path = path
    }

    public var body: some View {
        HStack(spacing: 8) {
            LTTextInput(placeholder, text: $path)

            Button {
                chooseDirectory()
            } label: {
                Image(systemName: "folder")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 26, height: 26)
            }
            .buttonStyle(.plain)
            .help("选择目录")
        }
        .padding(10)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func chooseDirectory() {
        let trimmedPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        if let selectedURL = LTFilePanel.chooseDirectory(initialPath: trimmedPath.isEmpty ? nil : trimmedPath) {
            path = selectedURL.path
        }
    }
}

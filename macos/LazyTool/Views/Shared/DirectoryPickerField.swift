import SwiftUI
import AppKit

public struct DirectoryPickerField: View {
    @Binding private var path: String
    private let placeholder: String

    public init(_ placeholder: String, path: Binding<String>) {
        self.placeholder = placeholder
        self._path = path
    }

    public var body: some View {
        HStack(spacing: 8) {
            TextField(placeholder, text: $path)
                .textFieldStyle(.plain)
                .font(.system(size: 12))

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
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = true
        panel.prompt = "选择"
        let trimmedPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedPath.isEmpty {
            let url = URL(fileURLWithPath: trimmedPath)
            panel.directoryURL = FileManager.default.fileExists(atPath: trimmedPath) ? url : url.deletingLastPathComponent()
        }
        if panel.runModal() == .OK, let selectedURL = panel.url {
            path = selectedURL.path
        }
    }
}

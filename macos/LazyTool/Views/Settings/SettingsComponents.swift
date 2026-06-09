import SwiftUI

enum ProviderFormMode {
    case create
    case edit
}

struct AutomationCapability: Identifiable {
    let title: String
    let detail: String
    let isReady: Bool

    var id: String { title }
}

@ViewBuilder
func settingsPanel<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
    VStack(alignment: .leading, spacing: 8) {
        Text(title)
            .font(.system(size: 12, weight: .semibold))
            .foregroundStyle(Theme.textTertiary)
            .padding(.leading, 4)
        VStack(alignment: .leading, spacing: 0) {
            content()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

@ViewBuilder
func settingsRow<Content: View>(
    _ title: String,
    detail: String? = nil,
    @ViewBuilder control: () -> Content
) -> some View {
    HStack(alignment: .center, spacing: 12) {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            if let detail {
                Text(detail)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        control()
    }
    .padding(.horizontal, 14)
    .padding(.vertical, 10)
    .frame(maxWidth: .infinity, alignment: .leading)
    .overlay(alignment: .bottom) {
        Divider().padding(.leading, 14)
    }
}

func settingsStatusMessage(_ message: String, color: Color, icon: String) -> some View {
    HStack(spacing: 8) {
        Image(systemName: icon)
            .font(.system(size: 12, weight: .medium))
        Text(message)
            .font(.system(size: 12))
            .lineLimit(2)
        Spacer()
    }
    .foregroundStyle(color)
    .padding(.horizontal, 14)
    .padding(.vertical, 10)
}

func settingsCompactLoadingState(_ message: String) -> some View {
    HStack(spacing: 8) {
        ProgressView()
            .controlSize(.small)
        Text(message)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textTertiary)
            .lineLimit(1)
        Spacer()
    }
    .padding(.horizontal, 14)
    .padding(.vertical, 10)
}

struct SettingsMetricTile: View {
    let title: String
    let value: String
    let detail: String
    let icon: String
    var color: Color = Theme.primary

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(color)
                .frame(width: 28, height: 28)
                .background(color.opacity(0.10))
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))

            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                    .textCase(.uppercase)
                Text(value)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Text(detail)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(12)
        .frame(maxWidth: .infinity, minHeight: 76, alignment: .topLeading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

extension View {
    func compactSettingsCard() -> some View {
        self
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }
}

/// Shared colour mapping for log levels, used by both the level picker and the
/// run-log panel so the two stay visually consistent.
func logLevelColor(_ level: String) -> Color {
    switch level.lowercased() {
    case "debug": return Theme.textTertiary
    case "info": return Theme.primary
    case "warn", "warning": return Theme.warning
    case "error": return Theme.danger
    default: return Theme.textSecondary
    }
}

struct ProviderPresetChip: View {
    let preset: ProviderPreset
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if preset.id == "custom" {
                    Image(systemName: "slider.horizontal.3")
                        .font(.system(size: 11, weight: .semibold))
                }
                Text(preset.title)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Spacer(minLength: 0)
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.68))
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(preset.baseURL.isEmpty ? "手动填写配置" : preset.baseURL)
    }
}

struct StyledTextInput: View {
    let title: String
    var help: String?
    let placeholder: String
    @Binding var text: String
    var isSecure = false
    var isDisabled = false
    var width: CGFloat = 360

    var body: some View {
        HStack(alignment: .center, spacing: 16) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                if let help {
                    Text(help)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
            }
            Spacer(minLength: 16)
            Group {
                if isSecure {
                    SecureField(placeholder, text: $text)
                } else {
                    TextField(placeholder, text: $text)
                }
            }
            .textFieldStyle(.plain)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textPrimary)
            .padding(.horizontal, 12)
            .frame(width: width, height: 32)
            .background(isDisabled ? Theme.hoverBackground : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
            .disabled(isDisabled)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct StyledTextArea: View {
    let placeholder: String
    @Binding var text: String

    var body: some View {
        ZStack(alignment: .topLeading) {
            if text.isEmpty {
                Text(placeholder)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.horizontal, 13)
                    .padding(.vertical, 11)
            }
            TextEditor(text: $text)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .scrollContentBackground(.hidden)
                .padding(8)
        }
        .frame(minHeight: 86)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

struct ResearchBudgetStepper: View {
    let title: String
    let detail: String
    @Binding var value: Int
    let range: ClosedRange<Int>
    var step = 1
    var suffix = ""

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(detail)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Text("\(value)\(suffix)")
                .font(.system(size: 12, weight: .semibold, design: .monospaced))
                .foregroundStyle(Theme.primary)
                .frame(minWidth: 50, alignment: .trailing)

            Stepper("", value: $value, in: range, step: step)
                .labelsHidden()
                .controlSize(.small)
                .frame(width: 20)
        }
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct LogLevelPicker: View {
    @Binding var selection: String
    private let levels = ["debug", "info", "warn", "error"]

    var body: some View {
        HStack(spacing: 0) {
            ForEach(levels, id: \.self) { level in
                let isSelected = selection == level
                let levelColor = logLevelColor(level)
                Button(action: { selection = level }) {
                    Text(level)
                        .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                        .foregroundStyle(isSelected ? .white : levelColor)
                        .padding(.horizontal, 12)
                        .frame(height: 30)
                        .background(isSelected ? levelColor : Color.clear)
                }
                .buttonStyle(.plain)
                .clipShape(
                    UnevenRoundedRectangle(
                        topLeadingRadius: level == levels.first ? 8 : 0,
                        bottomLeadingRadius: level == levels.first ? 8 : 0,
                        bottomTrailingRadius: level == levels.last ? 8 : 0,
                        topTrailingRadius: level == levels.last ? 8 : 0,
                        style: .continuous
                    )
                )
                .animation(.easeInOut(duration: 0.15), value: isSelected)
            }
        }
        .background(Theme.hoverBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

struct PillButton: View {
    enum Role {
        case normal
        case danger
    }

    let title: String
    let isSelected: Bool
    var role: Role = .normal
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                .foregroundStyle(foreground)
                .padding(.horizontal, 12)
                .frame(height: 30)
                .background(background)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(border, lineWidth: isSelected ? 0 : Theme.hairline)
                }
        }
        .buttonStyle(.plain)
        .scaleEffect(isSelected ? 1.02 : 1.0)
        .animation(.easeInOut(duration: 0.15), value: isSelected)
    }

    private var foreground: Color {
        if role == .danger {
            return isSelected ? .white : Theme.danger
        }
        return isSelected ? .white : Theme.textSecondary
    }

    private var background: Color {
        if role == .danger {
            return isSelected ? Theme.danger : Theme.danger.opacity(0.08)
        }
        return isSelected ? Theme.primary : Theme.hoverBackground
    }

    private var border: Color {
        isSelected ? Color.clear : Theme.separator
    }
}

struct ProtocolOptionButton: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack {
                Text(title)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.82)
                Spacer()
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12))
                }
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 12)
            .frame(height: 36)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

struct AgentProviderOptionButton: View {
    let title: String
    let subtitle: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(title)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    Text(subtitle.isEmpty ? "未设置默认模型" : subtitle)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.primary)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, minHeight: 58, alignment: .leading)
            .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.55))
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Theme.separator.opacity(0.7), lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

struct ModelChoiceButton: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Text(title)
                    .font(.system(size: 11, weight: .medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 0)
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 11, weight: .semibold))
                }
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, minHeight: 34, alignment: .leading)
            .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.55))
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Theme.separator.opacity(0.7), lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(title)
    }
}

struct PrimaryActionButton: View {
    let title: String
    var icon: String?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 11, weight: .semibold))
                }
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 14)
            .frame(height: 32)
            .background(Theme.primary)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

struct GhostButton: View {
    let title: String
    var icon: String?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 11, weight: .medium))
                }
                Text(title)
                    .font(.system(size: 12, weight: .medium))
            }
            .foregroundStyle(Theme.textSecondary)
            .padding(.horizontal, 12)
            .frame(height: 32)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

struct DangerButton: View {
    let title: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.danger)
                .padding(.horizontal, 14)
                .frame(height: 32)
                .background(Theme.danger.opacity(0.08))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

struct SettingsIconActionButton: View {
    let icon: String
    let help: String
    var isLoading = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.small)
                } else {
                    Image(systemName: icon)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                }
            }
            .frame(width: 32, height: 32)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .help(help)
    }
}

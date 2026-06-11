import AppKit
import SwiftUI
import UniformTypeIdentifiers

public struct LTDropdownOption<Value: Hashable>: Identifiable {
    public let value: Value
    public let title: String
    public var subtitle: String?
    public var icon: String?

    public var id: String { "\(title)-\(AnyHashable(value).hashValue)" }

    public init(_ value: Value, title: String, subtitle: String? = nil, icon: String? = nil) {
        self.value = value
        self.title = title
        self.subtitle = subtitle
        self.icon = icon
    }
}

public struct LTTextInput: View {
    public let placeholder: String
    @Binding public var text: String
    public var isSecure: Bool
    public var axis: Axis
    public var width: CGFloat?
    public var height: CGFloat
    public var isDisabled: Bool
    public var font: Font
    public var foregroundColor: Color
    public var backgroundColor: Color
    public var disabledBackgroundColor: Color
    public var alignment: TextAlignment
    public var onSubmit: (() -> Void)?

    public init(
        _ placeholder: String,
        text: Binding<String>,
        isSecure: Bool = false,
        axis: Axis = .horizontal,
        width: CGFloat? = nil,
        height: CGFloat = 30,
        isDisabled: Bool = false,
        font: Font = .system(size: 12),
        foregroundColor: Color = Theme.textPrimary,
        backgroundColor: Color = Theme.panelBackground,
        disabledBackgroundColor: Color = Theme.hoverBackground,
        alignment: TextAlignment = .leading,
        onSubmit: (() -> Void)? = nil
    ) {
        self.placeholder = placeholder
        self._text = text
        self.isSecure = isSecure
        self.axis = axis
        self.width = width
        self.height = height
        self.isDisabled = isDisabled
        self.font = font
        self.foregroundColor = foregroundColor
        self.backgroundColor = backgroundColor
        self.disabledBackgroundColor = disabledBackgroundColor
        self.alignment = alignment
        self.onSubmit = onSubmit
    }

    public var body: some View {
        Group {
            if isSecure {
                SecureField(placeholder, text: $text)
            } else if axis == .vertical {
                TextField(placeholder, text: $text, axis: .vertical)
                    .lineLimit(1...5)
            } else {
                TextField(placeholder, text: $text)
            }
        }
        .textFieldStyle(.plain)
        .font(font)
        .foregroundStyle(foregroundColor)
        .multilineTextAlignment(alignment)
        .padding(.horizontal, 10)
        .frame(width: width)
        .frame(minHeight: height)
        .background(isDisabled ? disabledBackgroundColor : backgroundColor)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .disabled(isDisabled)
        .onSubmit {
            onSubmit?()
        }
    }
}

public struct LTSearchInput: View {
    public let placeholder: String
    @Binding public var text: String

    public init(_ placeholder: String = "搜索", text: Binding<String>) {
        self.placeholder = placeholder
        self._text = text
    }

    public var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            TextField(placeholder, text: $text)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
            if !text.isEmpty {
                Button {
                    text = ""
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                .buttonStyle(.plain)
                .help("清空搜索")
            }
        }
        .padding(.horizontal, 10)
        .frame(maxWidth: .infinity)
        .frame(height: 28)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .shadow(color: Color.black.opacity(0.025), radius: 6, x: 0, y: 3)
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

public struct LTTextArea: View {
    public let placeholder: String
    @Binding public var text: String
    public var height: CGFloat
    public var isDisabled: Bool
    public var backgroundColor: Color
    public var disabledBackgroundColor: Color

    public init(
        _ placeholder: String,
        text: Binding<String>,
        height: CGFloat = 110,
        isDisabled: Bool = false,
        backgroundColor: Color = Theme.panelBackground,
        disabledBackgroundColor: Color = Theme.hoverBackground
    ) {
        self.placeholder = placeholder
        self._text = text
        self.height = height
        self.isDisabled = isDisabled
        self.backgroundColor = backgroundColor
        self.disabledBackgroundColor = disabledBackgroundColor
    }

    public var body: some View {
        ZStack(alignment: .topLeading) {
            if text.isEmpty {
                Text(placeholder)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
            }
            TextEditor(text: $text)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .scrollContentBackground(.hidden)
                .padding(6)
                .disabled(isDisabled)
        }
        .frame(height: height)
        .background(isDisabled ? disabledBackgroundColor : backgroundColor)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

public struct LTDropdown<Value: Hashable>: View {
    public let title: String
    @Binding public var selection: Value
    public let options: [LTDropdownOption<Value>]
    public var width: CGFloat
    public var isDisabled: Bool
    public var onChange: (() -> Void)?
    @State private var isExpanded = false

    public init(
        _ title: String = "",
        selection: Binding<Value>,
        options: [LTDropdownOption<Value>],
        width: CGFloat = 150,
        isDisabled: Bool = false,
        onChange: (() -> Void)? = nil
    ) {
        self.title = title
        self._selection = selection
        self.options = options
        self.width = width
        self.isDisabled = isDisabled
        self.onChange = onChange
    }

    public var body: some View {
        Button {
            guard !isDisabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isExpanded.toggle()
            }
        } label: {
            HStack(spacing: 8) {
                if let icon = selectedOption?.icon {
                    Image(systemName: icon)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                }
                Text(selectedOption?.title ?? title)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(isDisabled ? Theme.textTertiary : Theme.textPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 0)
                Image(systemName: "chevron.up.chevron.down")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
            }
            .padding(.horizontal, 10)
            .frame(width: width, height: 30)
            .background(isDisabled ? Theme.hoverBackground : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(isExpanded ? Theme.primary.opacity(0.32) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .disabled(isDisabled)
        .overlay(alignment: .topLeading) {
            if isExpanded {
                dropdownPanel
                    .offset(y: 34)
                    .zIndex(1000)
            }
        }
        .zIndex(isExpanded ? 1000 : 0)
    }

    private var selectedOption: LTDropdownOption<Value>? {
        options.first { $0.value == selection }
    }

    private var dropdownPanel: some View {
        VStack(spacing: 2) {
            ForEach(options) { option in
                Button {
                    selection = option.value
                    onChange?()
                    withAnimation(.easeInOut(duration: 0.12)) {
                        isExpanded = false
                    }
                } label: {
                    HStack(spacing: 8) {
                        if let icon = option.icon {
                            Image(systemName: icon)
                                .font(.system(size: 11, weight: .medium))
                                .frame(width: 14)
                        }
                        VStack(alignment: .leading, spacing: 2) {
                            Text(option.title)
                                .font(.system(size: 12, weight: selection == option.value ? .semibold : .regular))
                                .lineLimit(1)
                            if let subtitle = option.subtitle {
                                Text(subtitle)
                                    .font(.system(size: 10))
                                    .foregroundStyle(Theme.textTertiary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        Spacer(minLength: 0)
                        if selection == option.value {
                            Image(systemName: "checkmark")
                                .font(.system(size: 10, weight: .semibold))
                        }
                    }
                    .foregroundStyle(selection == option.value ? Theme.primary : Theme.textPrimary)
                    .padding(.horizontal, 10)
                    .frame(minHeight: 30)
                    .background(selection == option.value ? Theme.primarySoft : Color.clear)
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(6)
        .frame(width: width)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Color.black.opacity(0.10), radius: 18, x: 0, y: 10)
    }
}

public struct LTSegmentedControl<Value: Hashable>: View {
    @Binding public var selection: Value
    public let options: [LTDropdownOption<Value>]
    public var width: CGFloat?
    public var onChange: (() -> Void)?

    public init(
        selection: Binding<Value>,
        options: [LTDropdownOption<Value>],
        width: CGFloat? = nil,
        onChange: (() -> Void)? = nil
    ) {
        self._selection = selection
        self.options = options
        self.width = width
        self.onChange = onChange
    }

    public var body: some View {
        HStack(spacing: 2) {
            ForEach(options) { option in
                Button {
                    selection = option.value
                    onChange?()
                } label: {
                    Text(option.title)
                        .font(.system(size: 12, weight: selection == option.value ? .semibold : .medium))
                        .foregroundStyle(selection == option.value ? Theme.primary : Theme.textSecondary)
                        .lineLimit(1)
                        .padding(.horizontal, 10)
                        .frame(maxWidth: .infinity)
                        .frame(height: 28)
                        .background(selection == option.value ? Theme.panelBackground : Color.clear)
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(2)
        .frame(width: width)
        .background(Theme.hoverBackground)
        .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
    }
}

public struct LTToggle: View {
    @Binding public var isOn: Bool
    public var title: String

    public init(_ title: String = "", isOn: Binding<Bool>) {
        self.title = title
        self._isOn = isOn
    }

    public var body: some View {
        Button {
            withAnimation(.spring(response: 0.18, dampingFraction: 0.82)) {
                isOn.toggle()
            }
        } label: {
            HStack(spacing: 8) {
                ZStack(alignment: isOn ? .trailing : .leading) {
                    Capsule()
                        .fill(isOn ? Theme.primary : Theme.hoverBackground)
                        .frame(width: 34, height: 20)
                    Circle()
                        .fill(Color.white)
                        .frame(width: 16, height: 16)
                        .padding(2)
                        .shadow(color: Color.black.opacity(0.12), radius: 2, x: 0, y: 1)
                }
                if !title.isEmpty {
                    Text(title)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                }
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(title.isEmpty ? "开关" : title)
        .accessibilityValue(isOn ? "开启" : "关闭")
    }
}

public struct LTStepper: View {
    @Binding public var value: Int
    public let range: ClosedRange<Int>
    public var step: Int
    public var width: CGFloat
    public var height: CGFloat

    public init(
        value: Binding<Int>,
        in range: ClosedRange<Int>,
        step: Int = 1,
        width: CGFloat = 52,
        height: CGFloat = 26
    ) {
        self._value = value
        self.range = range
        self.step = max(1, step)
        self.width = width
        self.height = height
    }

    public var body: some View {
        HStack(spacing: 1) {
            stepButton(systemImage: "minus", isEnabled: value > range.lowerBound) {
                value = max(range.lowerBound, value - step)
            }
            stepButton(systemImage: "plus", isEnabled: value < range.upperBound) {
                value = min(range.upperBound, value + step)
            }
        }
        .padding(2)
        .frame(width: width, height: height)
        .background(Theme.hoverBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .accessibilityValue("\(value)")
    }

    private func stepButton(systemImage: String, isEnabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: systemImage)
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(isEnabled ? Theme.textSecondary : Theme.textTertiary.opacity(0.55))
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!isEnabled)
    }
}

public struct LTDisclosure<LabelContent: View, ExpandedContent: View>: View {
    @State private var isExpanded: Bool
    public let label: () -> LabelContent
    public let content: () -> ExpandedContent

    public init(
        isExpanded: Bool = false,
        @ViewBuilder content: @escaping () -> ExpandedContent,
        @ViewBuilder label: @escaping () -> LabelContent
    ) {
        self._isExpanded = State(initialValue: isExpanded)
        self.content = content
        self.label = label
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button {
                withAnimation(.easeInOut(duration: 0.12)) {
                    isExpanded.toggle()
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: isExpanded ? "chevron.down" : "chevron.right")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 10)
                    label()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                content()
                    .transition(.opacity)
            }
        }
    }
}

public enum LTFilePanel {
    public static func chooseDirectory(initialPath: String? = nil) -> URL? {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = true
        panel.prompt = "选择"

        if let initialPath, !initialPath.isEmpty {
            let url = URL(fileURLWithPath: initialPath)
            panel.directoryURL = FileManager.default.fileExists(atPath: initialPath) ? url : url.deletingLastPathComponent()
        }

        return panel.runModal() == .OK ? panel.url : nil
    }

    public static func chooseImage(allowedTypes: [UTType] = [.png, .jpeg]) -> URL? {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        panel.canChooseFiles = true
        panel.allowedContentTypes = allowedTypes
        return panel.runModal() == .OK ? panel.url : nil
    }

    public static func saveDestination(title: String, prompt: String = "保存", suggestedFilename: String) -> URL? {
        let panel = NSSavePanel()
        panel.title = title
        panel.prompt = prompt
        panel.canCreateDirectories = true
        panel.nameFieldStringValue = suggestedFilename
        return panel.runModal() == .OK ? panel.url : nil
    }
}

public enum LTActionRole {
    case normal
    case destructive
}

public struct LTMenuAction: Identifiable {
    public let id = UUID()
    public let title: String
    public var icon: String?
    public var role: LTActionRole
    public var isEnabled: Bool
    public let action: () -> Void

    public init(
        _ title: String,
        icon: String? = nil,
        role: LTActionRole = .normal,
        isEnabled: Bool = true,
        action: @escaping () -> Void
    ) {
        self.title = title
        self.icon = icon
        self.role = role
        self.isEnabled = isEnabled
        self.action = action
    }
}

public struct LTActionMenu: View {
    public let title: String
    public var icon: String
    public var actions: [LTMenuAction]
    public var width: CGFloat
    @State private var isExpanded = false

    public init(_ title: String, icon: String = "ellipsis.circle", width: CGFloat = 180, actions: [LTMenuAction]) {
        self.title = title
        self.icon = icon
        self.width = width
        self.actions = actions
    }

    public var body: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.12)) {
                isExpanded.toggle()
            }
        } label: {
            Label(title, systemImage: icon)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
        .buttonStyle(.plain)
        .overlay(alignment: .topTrailing) {
            if isExpanded {
                VStack(spacing: 2) {
                    ForEach(actions) { item in
                        Button {
                            guard item.isEnabled else { return }
                            item.action()
                            withAnimation(.easeInOut(duration: 0.12)) {
                                isExpanded = false
                            }
                        } label: {
                            HStack(spacing: 8) {
                                if let icon = item.icon {
                                    Image(systemName: icon)
                                        .font(.system(size: 11, weight: .medium))
                                        .frame(width: 14)
                                }
                                Text(item.title)
                                    .font(.system(size: 12, weight: .medium))
                                Spacer(minLength: 0)
                            }
                            .foregroundStyle(actionColor(item))
                            .padding(.horizontal, 10)
                            .frame(height: 30)
                            .background(Theme.hoverBackground.opacity(item.isEnabled ? 0 : 0.5))
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .disabled(!item.isEnabled)
                    }
                }
                .padding(6)
                .frame(width: width)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 18, x: 0, y: 10)
                .offset(y: 34)
                .zIndex(1000)
            }
        }
        .zIndex(isExpanded ? 1000 : 0)
    }

    private func actionColor(_ action: LTMenuAction) -> Color {
        if !action.isEnabled { return Theme.textTertiary }
        return action.role == .destructive ? Theme.danger : Theme.textPrimary
    }
}

public struct LTDialogAction: Identifiable {
    public let id = UUID()
    public let title: String
    public var role: LTActionRole
    public let action: () -> Void

    public init(_ title: String, role: LTActionRole = .normal, action: @escaping () -> Void) {
        self.title = title
        self.role = role
        self.action = action
    }
}

private struct LTModalModifier<ModalContent: View>: ViewModifier {
    @Binding var isPresented: Bool
    let width: CGFloat
    let modalContent: () -> ModalContent

    func body(content: Content) -> some View {
        content.ltWindowOverlay(isPresented: $isPresented) {
            ZStack {
                Color.black.opacity(0.22)
                    .onTapGesture { isPresented = false }
                modalContent()
                    .frame(width: width)
                    .background(Theme.panelBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                    .shadow(color: Color.black.opacity(0.16), radius: 24, x: 0, y: 14)
            }
            .transition(.opacity.combined(with: .scale(scale: 0.98)))
            .zIndex(2000)
        }
    }
}

enum LTWindowOverlayPlacement {
    static let mountsInsideParentWindowFrameView = true
    static let usesSeparateOverlayWindow = false
    static let usesTitledChildWindow = false
    static let fillsTitlebarSafeArea = true
    static let forwardsOverlayDragToParentWindow = false
    static let consumesBackgroundScrollAndGestures = true
    static let consumesBackgroundDragEvents = true
}

private struct LTWindowOverlayModifier<OverlayContent: View>: ViewModifier {
    @Binding var isPresented: Bool
    let overlayContent: () -> OverlayContent

    func body(content: Content) -> some View {
        content.background {
            LTWindowOverlayHost(isPresented: $isPresented, overlayContent: overlayContent)
                .frame(width: 0, height: 0)
        }
    }
}

private struct LTWindowOverlayHost<OverlayContent: View>: NSViewRepresentable {
    @Binding var isPresented: Bool
    let overlayContent: () -> OverlayContent

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    func makeNSView(context: Context) -> NSView {
        let view = NSView(frame: .zero)
        view.isHidden = true
        return view
    }

    func updateNSView(_ nsView: NSView, context: Context) {
        let rootView = AnyView(
            overlayContent()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .ignoresSafeArea()
                .contentShape(Rectangle())
        )
        DispatchQueue.main.async {
            context.coordinator.update(window: nsView.window, isPresented: isPresented, rootView: rootView)
        }
    }

    final class Coordinator {
        private weak var window: NSWindow?
        private weak var parentView: NSView?
        private var hostingView: LTWindowOverlayHostingView?
        private var resizeObserver: NSObjectProtocol?
        private var parentFrameObserver: NSObjectProtocol?

        func update(window: NSWindow?, isPresented: Bool, rootView: AnyView) {
            guard isPresented, let window, let parentView = window.contentView?.superview ?? window.contentView else {
                removeOverlay()
                return
            }

            if self.window !== window || self.parentView !== parentView || hostingView == nil {
                removeOverlay()
                let host = LTWindowOverlayHostingView(rootView: rootView)
                host.frame = parentView.bounds
                host.autoresizingMask = [.width, .height]
                host.translatesAutoresizingMaskIntoConstraints = true
                host.wantsLayer = true
                host.layer?.backgroundColor = NSColor.clear.cgColor
                host.layer?.zPosition = 10_000

                parentView.addSubview(host, positioned: .above, relativeTo: nil)
                hostingView = host
                self.window = window
                self.parentView = parentView
                installFrameObservers(for: window, parentView: parentView)
                syncOverlayFrame()
            } else {
                hostingView?.rootView = rootView
                syncOverlayFrame()
            }
        }

        private func installFrameObservers(for window: NSWindow, parentView: NSView) {
            let center = NotificationCenter.default
            resizeObserver = center.addObserver(
                forName: NSWindow.didResizeNotification,
                object: window,
                queue: .main
            ) { [weak self] _ in
                self?.syncOverlayFrame()
            }
            parentView.postsFrameChangedNotifications = true
            parentFrameObserver = center.addObserver(
                forName: NSView.frameDidChangeNotification,
                object: parentView,
                queue: .main
            ) { [weak self] _ in
                self?.syncOverlayFrame()
            }
        }

        private func syncOverlayFrame() {
            guard let parentView, let hostingView else { return }
            hostingView.frame = parentView.bounds
            hostingView.layer?.zPosition = 10_000
        }

        func removeOverlay() {
            if let resizeObserver {
                NotificationCenter.default.removeObserver(resizeObserver)
                self.resizeObserver = nil
            }
            if let parentFrameObserver {
                NotificationCenter.default.removeObserver(parentFrameObserver)
                self.parentFrameObserver = nil
            }
            hostingView?.removeFromSuperview()
            hostingView = nil
            window = nil
            parentView = nil
        }

        deinit {
            removeOverlay()
        }
    }
}

final class LTWindowOverlayHostingView: NSHostingView<AnyView> {
    override func hitTest(_ point: NSPoint) -> NSView? {
        guard bounds.contains(point) else { return nil }
        return super.hitTest(point) ?? self
    }

    override func scrollWheel(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.scrollWheel(with: event)
    }

    override func mouseDragged(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.mouseDragged(with: event)
    }

    override func rightMouseDragged(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.rightMouseDragged(with: event)
    }

    override func otherMouseDragged(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.otherMouseDragged(with: event)
    }

    override func magnify(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.magnify(with: event)
    }

    override func rotate(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.rotate(with: event)
    }

    override func swipe(with event: NSEvent) {
        if eventTargetsOverlayBackground(event) { return }
        super.swipe(with: event)
    }

    private func eventTargetsOverlayBackground(_ event: NSEvent) -> Bool {
        let point = convert(event.locationInWindow, from: nil)
        return hitTest(point) === self
    }
}

private struct LTPopoverModifier<PopoverContent: View>: ViewModifier {
    @Binding var isPresented: Bool
    let alignment: Alignment
    let popoverContent: () -> PopoverContent

    func body(content: Content) -> some View {
        content.overlay(alignment: alignment) {
            if isPresented {
                popoverContent()
                    .background(Theme.panelBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                    .shadow(color: Color.black.opacity(0.12), radius: 18, x: 0, y: 10)
                    .offset(y: 34)
                    .zIndex(1000)
            }
        }
        .zIndex(isPresented ? 1000 : 0)
    }
}

private struct LTConfirmationDialogModifier: ViewModifier {
    @Binding var isPresented: Bool
    let title: String
    let message: String
    let actions: [LTDialogAction]

    func body(content: Content) -> some View {
        content.ltModal(isPresented: $isPresented, width: 360) {
            VStack(alignment: .leading, spacing: 14) {
                Text(title)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                if !message.isEmpty {
                    Text(message)
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                HStack {
                    Spacer()
                    LTDialogButton(title: "取消") {
                        isPresented = false
                    }
                    ForEach(actions) { action in
                        LTDialogButton(title: action.title, role: action.role) {
                            action.action()
                            isPresented = false
                        }
                    }
                }
            }
            .padding(18)
        }
    }
}

private struct LTDialogButton: View {
    let title: String
    var role: LTActionRole = .normal
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(foregroundColor)
                .padding(.horizontal, 14)
                .frame(height: 30)
                .background(backgroundColor)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(borderColor, lineWidth: Theme.hairline)
                }
        }
        .buttonStyle(.plain)
    }

    private var foregroundColor: Color {
        role == .destructive ? Color.white : Theme.textPrimary
    }

    private var backgroundColor: Color {
        switch role {
        case .normal:
            return Theme.hoverBackground
        case .destructive:
            return Theme.danger
        }
    }

    private var borderColor: Color {
        role == .destructive ? Color.clear : Theme.separator
    }
}

public extension View {
    func ltWindowOverlay<OverlayContent: View>(
        isPresented: Binding<Bool>,
        @ViewBuilder content: @escaping () -> OverlayContent
    ) -> some View {
        modifier(LTWindowOverlayModifier(isPresented: isPresented, overlayContent: content))
    }

    func ltModal<ModalContent: View>(
        isPresented: Binding<Bool>,
        width: CGFloat = 420,
        @ViewBuilder content: @escaping () -> ModalContent
    ) -> some View {
        modifier(LTModalModifier(isPresented: isPresented, width: width, modalContent: content))
    }

    func ltPopover<PopoverContent: View>(
        isPresented: Binding<Bool>,
        alignment: Alignment = .topTrailing,
        @ViewBuilder content: @escaping () -> PopoverContent
    ) -> some View {
        modifier(LTPopoverModifier(isPresented: isPresented, alignment: alignment, popoverContent: content))
    }

    func ltConfirmationDialog(
        _ title: String,
        isPresented: Binding<Bool>,
        message: String = "",
        actions: [LTDialogAction]
    ) -> some View {
        modifier(LTConfirmationDialogModifier(isPresented: isPresented, title: title, message: message, actions: actions))
    }
}

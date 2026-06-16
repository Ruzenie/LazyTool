import AppKit

/// Moves the system's standard traffic-light buttons into the content area
/// at the app's custom position while keeping their native hover/click behavior.
final class TrafficLightContainer: NSView {
    private weak var targetWindow: NSWindow?
    private let types: [NSWindow.ButtonType] = [.closeButton, .miniaturizeButton, .zoomButton]

    init(window: NSWindow) {
        self.targetWindow = window
        super.init(frame: .zero)
        addButtons()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    private func addButtons() {
        guard let window = targetWindow else { return }
        for type in types {
            guard let button = window.standardWindowButton(type) else { continue }
            button.isHidden = false
            if button.superview != self {
                addSubview(button)
            }
        }
        layoutButtons()
    }

    private func layoutButtons() {
        let size: CGFloat = 14
        let spacing: CGFloat = 8
        let left: CGFloat = 30
        // contentView.superview has a bottom-left origin.
        // Place the lights 26 pt below the top edge of the window.
        let top: CGFloat = bounds.height - 26 - size

        for (index, type) in types.enumerated() {
            guard let button = targetWindow?.standardWindowButton(type) else { continue }
            button.frame = NSRect(
                x: left + CGFloat(index) * (size + spacing),
                y: top,
                width: size,
                height: size
            )
        }
    }

    override func layout() {
        if let superview = superview {
            frame = superview.bounds
        }
        super.layout()
        layoutButtons()
    }
}

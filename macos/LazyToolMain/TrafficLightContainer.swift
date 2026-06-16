import AppKit

/// Moves the system's standard traffic-light buttons into the content area
/// at the app's custom position while keeping their native hover/click behavior.
final class TrafficLightContainer: NSView {
    private weak var targetWindow: NSWindow?
    private let types: [NSWindow.ButtonType] = [.closeButton, .miniaturizeButton, .zoomButton]
    private var observers: [NSObjectProtocol] = []

    init(window: NSWindow) {
        self.targetWindow = window
        super.init(frame: .zero)
        addButtons()
        startObserving()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        observers.forEach { NotificationCenter.default.removeObserver($0) }
    }

    private func startObserving() {
        guard let window = targetWindow else { return }
        let names: [Notification.Name] = [
            NSWindow.didResizeNotification,
            NSWindow.didEnterFullScreenNotification,
            NSWindow.didExitFullScreenNotification,
            NSWindow.didBecomeKeyNotification
        ]
        for name in names {
            let observer = NotificationCenter.default.addObserver(
                forName: name,
                object: window,
                queue: .main
            ) { [weak self] _ in
                self?.addButtons()
                self?.layoutButtons()
            }
            observers.append(observer)
        }
    }

    private func addButtons() {
        guard let window = targetWindow else { return }

        // macOS may recreate the standard buttons after full-screen transitions.
        // Drop any existing buttons from this container so we always host the
        // current set returned by the window.
        subviews.forEach { $0.removeFromSuperview() }

        for type in types {
            guard let button = window.standardWindowButton(type) else { continue }
            button.isHidden = false
            addSubview(button)
        }
        layoutButtons()
    }

    private func layoutButtons() {
        let size: CGFloat = 14
        let spacing: CGFloat = 8
        let left: CGFloat = 30
        // The host superview uses a flipped coordinate system, so a small y
        // places the buttons near the top-left of the window.
        let top: CGFloat = 26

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

    override var isFlipped: Bool { true }

    override func layout() {
        if let superview = superview {
            frame = superview.bounds
        }
        super.layout()
        layoutButtons()
    }
}

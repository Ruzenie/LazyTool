import AppKit

/// Small host for the native traffic-light buttons in windowed mode.
/// Full-screen restores the buttons to their original AppKit host.
final class TrafficLightContainer: NSView {
    private weak var targetWindow: NSWindow?
    private var systemButtonHost: NSView?
    private let types: [NSWindow.ButtonType] = [.closeButton, .miniaturizeButton, .zoomButton]
    private var observers: [NSObjectProtocol] = []

    init(window: NSWindow) {
        self.targetWindow = window
        super.init(frame: NSRect(x: 30, y: 21, width: 82, height: 28))
        systemButtonHost = window.standardWindowButton(.closeButton)?.superview
        startObserving()
        syncForCurrentWindowMode()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        observers.forEach { NotificationCenter.default.removeObserver($0) }
    }

    override func viewDidMoveToSuperview() {
        super.viewDidMoveToSuperview()
        syncForCurrentWindowMode()
    }

    private func startObserving() {
        guard let window = targetWindow else { return }

        observe(NSWindow.willEnterFullScreenNotification) { [weak self] in
            self?.restoreToSystemHost()
        }
        observe(NSWindow.didEnterFullScreenNotification) { [weak self] in
            self?.restoreToSystemHost()
        }
        observe(NSWindow.willExitFullScreenNotification) { [weak self] in
            self?.restoreToSystemHost()
        }
        observe(NSWindow.didExitFullScreenNotification) { [weak self] in
            self?.syncForCurrentWindowMode()
        }
        observe(NSWindow.didResizeNotification) { [weak self] in
            self?.syncForCurrentWindowMode()
        }
        observe(NSWindow.didBecomeKeyNotification) { [weak self] in
            self?.syncForCurrentWindowMode()
        }

        func observe(_ name: Notification.Name, handler: @escaping () -> Void) {
            let observer = NotificationCenter.default.addObserver(
                forName: name,
                object: window,
                queue: .main
            ) { _ in
                handler()
            }
            observers.append(observer)
        }
    }

    private func syncForCurrentWindowMode() {
        guard let window = targetWindow else { return }

        if window.styleMask.contains(.fullScreen) {
            restoreToSystemHost()
        } else {
            hostWindowedButtons()
        }
    }

    private func hostWindowedButtons() {
        guard let window = targetWindow else { return }
        guard !window.styleMask.contains(.fullScreen) else {
            restoreToSystemHost()
            return
        }
        guard let superview = superview else { return }

        let containerHeight: CGFloat = 28
        let topOffset: CGFloat = 21
        frame = NSRect(
            x: 30,
            y: superview.bounds.height - topOffset - containerHeight,
            width: 82,
            height: containerHeight
        )

        let size: CGFloat = 14
        let spacing: CGFloat = 8
        for (index, type) in types.enumerated() {
            guard let button = window.standardWindowButton(type) else { continue }
            if button.superview !== self {
                button.removeFromSuperview()
                addSubview(button)
            }
            button.isHidden = false
            button.frame = NSRect(
                x: CGFloat(index) * (size + spacing),
                y: (bounds.height - size) / 2,
                width: size,
                height: size
            )
        }
    }

    private func restoreToSystemHost() {
        guard let window = targetWindow else { return }
        let host = systemButtonHost ?? window.standardWindowButton(.closeButton)?.superview
        guard let host, host !== self else { return }

        for type in types {
            guard let button = window.standardWindowButton(type) else { continue }
            if button.superview !== host {
                button.removeFromSuperview()
                host.addSubview(button)
            }
            button.isHidden = false
        }
    }

    override var isFlipped: Bool { true }
}

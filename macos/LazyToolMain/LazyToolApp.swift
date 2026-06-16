import SwiftUI
import AppKit
import LazyToolCore

class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        ThemeManager.shared.applyAppearance()
        configureApplicationIcon()
        showMainWindowSoon()
        // TEMP: disabled during traffic-light testing
        // Task {
        //     await ScreenCapturePermissionService.requestIfNeeded()
        // }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showMainWindow()
        return true
    }

    private func showMainWindowSoon() {
        DispatchQueue.main.async { [weak self] in
            self?.showMainWindow()
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { [weak self] in
            self?.showMainWindow()
        }
    }

    private func configureApplicationIcon() {
        guard let iconURL = Bundle.main.url(forResource: "AppIcon", withExtension: "icns"),
              let icon = NSImage(contentsOf: iconURL) else {
            return
        }
        NSApp.applicationIconImage = icon
    }

    private func showMainWindow() {
        NSApp.setActivationPolicy(.regular)
        NSApp.unhide(nil)
        NSApp.activate(ignoringOtherApps: true)

        if let window = NSApp.windows.first(where: { $0.title == "LazyTool" }) {
            window.deminiaturize(nil)
            window.makeKeyAndOrderFront(nil)
            return
        }

        if let window = NSApp.windows.first(where: { $0.canBecomeMain }) {
            window.deminiaturize(nil)
            window.makeKeyAndOrderFront(nil)
            return
        }

        NSApp.arrangeInFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }
}

@main
struct LazyToolApp: App {
    private let systemTitle = "LazyTool"

    @NSApplicationDelegateAdaptor(AppDelegate.self) var appDelegate
    @State private var appState = AppState()

    var body: some Scene {
        WindowGroup(systemTitle, id: "main") {
            rootView
                .frame(minWidth: 900, minHeight: 600)
                .ignoresSafeArea(.container, edges: .top)
                .task { await appState.bootstrapIfNeeded() }
                .background(MainWindowConfigurator())
        }
        .defaultSize(width: 1100, height: 700)
        .windowStyle(.hiddenTitleBar)

        MenuBarExtra(systemTitle, systemImage: "cpu") {
            MenuBarPanel(appState: appState)
        }
        .menuBarExtraStyle(.window)
    }

    @ViewBuilder
    private var rootView: some View {
        if appState.initializationState == .ready {
            MainWindowView(appState: appState)
        } else {
            InitializationView(appState: appState)
        }
    }
}

private struct MainWindowConfigurator: NSViewRepresentable {
    func makeNSView(context: Context) -> NSView {
        let view = ConfiguratorView()
        DispatchQueue.main.async {
            view.configure()
        }
        return view
    }

    func updateNSView(_ nsView: NSView, context: Context) {
        DispatchQueue.main.async {
            (nsView as? ConfiguratorView)?.configure()
        }
    }
}

private final class ConfiguratorView: NSView {
    private var observerTokens: [NSObjectProtocol] = []

    deinit {
        observerTokens.forEach { NotificationCenter.default.removeObserver($0) }
    }

    func configure() {
        guard let window = window else { return }
        ThemeManager.shared.configure(window: window)
        window.styleMask.insert(.fullSizeContentView)
        window.titlebarAppearsTransparent = true
        window.titlebarSeparatorStyle = .none
        window.isMovableByWindowBackground = false

        positionTrafficLights(in: window)
        startObserving(window: window)
    }

    private func startObserving(window: NSWindow) {
        // Re-register observers each time the window changes (e.g. after full-screen transitions).
        observerTokens.forEach { NotificationCenter.default.removeObserver($0) }
        observerTokens.removeAll()

        let names: [Notification.Name] = [
            NSWindow.didResizeNotification,
            NSWindow.didEnterFullScreenNotification,
            NSWindow.didExitFullScreenNotification,
            NSWindow.didBecomeKeyNotification
        ]
        for name in names {
            let token = NotificationCenter.default.addObserver(
                forName: name,
                object: window,
                queue: .main
            ) { [weak self] _ in
                self?.configure()
            }
            observerTokens.append(token)
        }
    }
}

private func positionTrafficLights(in window: NSWindow) {
    guard let container = window.contentView?.superview else { return }

    let host: TrafficLightContainer
    if let existing = container.subviews.first(where: { $0 is TrafficLightContainer }) as? TrafficLightContainer {
        host = existing
    } else {
        host = TrafficLightContainer(window: window)
        container.addSubview(host, positioned: .above, relativeTo: window.contentView)
    }
    host.frame = container.bounds
    host.autoresizingMask = [.width, .height]
}

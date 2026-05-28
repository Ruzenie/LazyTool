import SwiftUI
import AppKit
import LazyToolCore

class AppDelegate: NSObject, NSApplicationDelegate {
    var onReady: (() -> Void)?

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
        onReady?()
    }
}

@main
struct LazyToolApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) var appDelegate
    @State private var appState = AppState()

    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            MenuBarPanel(appState: appState)
        }
        .menuBarExtraStyle(.window)

        Window("偷懒工具", id: "main") {
            MainWindowView(appState: appState)
                .frame(minWidth: 900, minHeight: 600)
        }
        .defaultSize(width: 1100, height: 700)
    }

    init() {
        let state = _appState.wrappedValue
        _appDelegate.wrappedValue.onReady = {
            Task { await state.bootstrap() }
        }
    }
}

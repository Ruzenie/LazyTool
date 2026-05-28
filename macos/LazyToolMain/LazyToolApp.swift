import SwiftUI
import LazyToolCore

@main
struct LazyToolApp: App {
    @State private var appState = AppState()

    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            MenuBarPanel(appState: appState)
        }
        .menuBarExtraStyle(.window)

        Window("偷懒工具", id: "main") {
            MainWindowView(appState: appState)
                .frame(minWidth: 900, minHeight: 600)
                .onAppear {
                    Task { await appState.bootstrap() }
                }
        }
        .defaultSize(width: 1100, height: 700)
    }
}

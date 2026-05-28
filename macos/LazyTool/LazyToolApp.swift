import SwiftUI

@main
struct LazyToolApp: App {
    var body: some Scene {
        MenuBarExtra("LazyTool", systemImage: "cpu") {
            Text("Loading...")
                .padding()
        }

        Window("LazyTool", id: "main") {
            Text("Hello, 偷懒工具")
                .frame(minWidth: 900, minHeight: 600)
        }
    }
}

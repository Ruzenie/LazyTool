import LazyToolCore
import SwiftUI

@main
struct LazyToolApp: App {
    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            Text("Loading...")
                .padding()
        }

        Window("偷懒工具", id: "main") {
            Text("Hello, 偷懒工具")
                .frame(minWidth: 900, minHeight: 600)
        }
    }
}

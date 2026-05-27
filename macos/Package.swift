// swift-tools-version: 5.10
import PackageDescription

let package = Package(
    name: "LazyTool",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(
            name: "LazyTool",
            path: "LazyTool"
        ),
        .testTarget(
            name: "LazyToolTests",
            dependencies: ["LazyTool"],
            path: "LazyToolTests"
        ),
    ]
)

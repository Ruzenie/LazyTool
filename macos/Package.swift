// swift-tools-version: 5.10
import PackageDescription

let package = Package(
    name: "LazyTool",
    platforms: [.macOS(.v14)],
    targets: [
        .target(
            name: "LazyToolCore",
            path: "LazyTool",
            exclude: [
                "LazyToolApp.swift",
                "Assets",
                "Resources"
            ]
        ),
        .executableTarget(
            name: "LazyTool",
            dependencies: ["LazyToolCore"],
            path: "LazyToolMain"
        ),
        .executableTarget(
            name: "LazyToolScreenCapture",
            path: "LazyToolScreenCapture"
        ),
        .testTarget(
            name: "LazyToolTests",
            dependencies: ["LazyToolCore"],
            path: "LazyToolTests",
            swiftSettings: [
                .unsafeFlags([
                    "-F",
                    "/Library/Developer/CommandLineTools/Library/Developer/Frameworks"
                ])
            ],
            linkerSettings: [
                .unsafeFlags([
                    "-F",
                    "/Library/Developer/CommandLineTools/Library/Developer/Frameworks",
                    "-framework", "Testing",
                    "-Xlinker", "-rpath",
                    "-Xlinker",
                    "/Library/Developer/CommandLineTools/Library/Developer/Frameworks",
                    "-Xlinker", "-rpath",
                    "-Xlinker",
                    "/Library/Developer/CommandLineTools/Library/Developer/usr/lib"
                ])
            ]
        ),
    ]
)

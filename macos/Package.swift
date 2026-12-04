// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "AeroDesk",
    platforms: [.macOS(.v14)],
    products: [.executable(name: "AeroDesk", targets: ["AeroDesk"])],
    targets: [
        .executableTarget(name: "AeroDesk", linkerSettings: [
            .linkedFramework("AppKit"),
            .linkedFramework("ScreenCaptureKit"),
            .linkedFramework("VideoToolbox"),
            .linkedFramework("ApplicationServices"),
            .linkedFramework("Security"),
            .linkedFramework("IOKit")
        ])
    ]
)

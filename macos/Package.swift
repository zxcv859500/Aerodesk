// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "AeroDesk",
    platforms: [.macOS(.v14)],
    products: [
        .library(name: "AeroDeskCore", targets: ["AeroDeskCore"]),
        .executable(name: "AeroDesk", targets: ["AeroDesk"])
    ],
    targets: [
        .target(name: "AeroDeskCore", linkerSettings: [
            .linkedFramework("Security")
        ]),
        .executableTarget(name: "AeroDesk", dependencies: ["AeroDeskCore"], linkerSettings: [
            .linkedFramework("AppKit"),
            .linkedFramework("ScreenCaptureKit"),
            .linkedFramework("AVFoundation"),
            .linkedFramework("CoreMedia"),
            .linkedFramework("QuartzCore"),
            .linkedFramework("VideoToolbox"),
            .linkedFramework("ApplicationServices"),
            .linkedFramework("Security"),
            .linkedFramework("IOKit")
        ]),
        .testTarget(name: "AeroDeskCoreTests", dependencies: ["AeroDeskCore", "AeroDesk"]),
        .testTarget(name: "AeroDeskUITests", dependencies: ["AeroDesk", "AeroDeskCore"], linkerSettings: [
            .linkedFramework("AppKit")
        ])
    ]
)

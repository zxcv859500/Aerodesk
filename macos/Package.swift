// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "AeroDesk",
    platforms: [.macOS(.v14)],
    products: [
        .library(name: "AeroDeskCore", targets: ["AeroDeskCore"]),
        .executable(name: "AeroDesk", targets: ["AeroDesk"])
    ],
    dependencies: [
        .package(
            url: "https://github.com/nalexn/ViewInspector.git",
            revision: "2dacb6e514be19379c605a5a11564d0f3fea89d9"
        )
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
        .testTarget(
            name: "AeroDeskViewContractTests",
            dependencies: [
                "AeroDesk",
                "AeroDeskCore",
                .product(name: "ViewInspector", package: "viewinspector")
            ]
        ),
        .testTarget(name: "AeroDeskUITests", dependencies: ["AeroDesk", "AeroDeskCore"], linkerSettings: [
            .linkedFramework("AppKit")
        ])
    ]
)

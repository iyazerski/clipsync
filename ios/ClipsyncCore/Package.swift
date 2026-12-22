// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ClipsyncCore",
    platforms: [
        .iOS(.v18),
        .macOS(.v15),
    ],
    products: [
        .library(
            name: "ClipsyncCore",
            targets: ["ClipsyncCore"]
        ),
    ],
    targets: [
        .target(
            name: "ClipsyncCore"
        ),
        .testTarget(
            name: "ClipsyncCoreTests",
            dependencies: ["ClipsyncCore"]
        ),
    ]
)

// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/jpsim/Yams", exact: "6.4.1"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "Yams", package: "Yams"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

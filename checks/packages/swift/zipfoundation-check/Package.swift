// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/weichsel/ZIPFoundation", exact: "0.9.21"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "ZIPFoundation", package: "ZIPFoundation"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

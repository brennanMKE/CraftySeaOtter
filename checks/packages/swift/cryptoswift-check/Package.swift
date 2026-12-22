// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/krzyzanowskim/CryptoSwift", exact: "1.10.0"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "CryptoSwift", package: "CryptoSwift"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

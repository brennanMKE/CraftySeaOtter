// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/scinfu/SwiftSoup", exact: "2.15.1"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "SwiftSoup", package: "SwiftSoup"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

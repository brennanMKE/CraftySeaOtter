// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/nmdias/FeedKit", exact: "10.10.4"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "FeedKit", package: "FeedKit"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

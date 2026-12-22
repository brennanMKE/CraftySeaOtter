// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/openid/AppAuth-iOS", exact: "3.1.0"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "AppAuthCore", package: "AppAuth-iOS"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

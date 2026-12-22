// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "check",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/jberkel/SQLite.swift", exact: "0.18.0"),
    ],
    targets: [
        .executableTarget(name: "check", dependencies: [
            .product(name: "SQLite", package: "SQLite.swift"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)

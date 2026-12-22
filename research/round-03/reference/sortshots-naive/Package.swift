// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "sortshots",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "sortshots", path: "Sources/sortshots-naive")],
    swiftLanguageModes: [.v5]
)

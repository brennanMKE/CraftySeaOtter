// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "stockroom",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "stockroom", path: "Sources/stockroom-naive")],
    swiftLanguageModes: [.v5]
)

// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "fetchlist",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "fetchlist", path: "Sources/fetchlist-naive")],
    swiftLanguageModes: [.v5]
)

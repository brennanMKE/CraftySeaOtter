// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "mkics",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "mkics", path: "Sources/mkics-naive")],
    swiftLanguageModes: [.v5]
)

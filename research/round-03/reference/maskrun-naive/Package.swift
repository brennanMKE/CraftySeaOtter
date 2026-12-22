// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "maskrun",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "maskrun", path: "Sources/maskrun-naive")],
    swiftLanguageModes: [.v5]
)

// swift-tools-version: 6.0
import PackageDescription
let package = Package(
    name: "ZeroMac",
    platforms: [.macOS(.v14)],
    products: [
        .executable(name: "ZeroApp", targets: ["ZeroApp"]),
        .executable(name: "ZeroMacObserve", targets: ["ZeroMacObserve"]),
        .executable(name: "ZeroAudio", targets: ["ZeroAudio"])
    ],
    targets: [
        .target(name: "ZeroKit"),
        .executableTarget(name: "ZeroApp", dependencies: ["ZeroKit"]),
        .executableTarget(name: "ZeroMacObserve", dependencies: ["ZeroKit"]),
        .executableTarget(name: "ZeroAudio", dependencies: ["ZeroKit"]),
        .testTarget(name: "ZeroKitTests", dependencies: ["ZeroKit"])
    ]
)

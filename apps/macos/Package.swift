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
    dependencies: [
        .package(url: "https://github.com/FluidInference/FluidAudio.git", exact: "0.15.6")
    ],
    targets: [
        .target(name: "ZeroKit"),
        .executableTarget(name: "ZeroApp", dependencies: ["ZeroKit", "ZeroVoice"]),
        .target(name: "ZeroVoice", dependencies: [.product(name: "FluidAudio", package: "FluidAudio")]),
        .executableTarget(name: "ZeroMacObserve", dependencies: ["ZeroKit"]),
        .executableTarget(name: "ZeroAudio", dependencies: ["ZeroKit"]),
        .testTarget(name: "ZeroKitTests", dependencies: ["ZeroKit", "ZeroVoice"])
    ]
)

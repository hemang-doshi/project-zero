// swift-tools-version: 5.9
import PackageDescription
let package = Package(name: "ZeroMac", platforms: [.macOS(.v14)], products: [.executable(name:"ZeroMacObserve",targets:["ZeroMacObserve"]),.executable(name:"ZeroAudio",targets:["ZeroAudio"])], targets:[.target(name:"ZeroKit"),.executableTarget(name:"ZeroMacObserve",dependencies:["ZeroKit"]),.executableTarget(name:"ZeroAudio",dependencies:["ZeroKit"]),.testTarget(name:"ZeroKitTests",dependencies:["ZeroKit"])])

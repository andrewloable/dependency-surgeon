// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "toplib",
    products: [
        .library(name: "Toplib", targets: ["Toplib"]),
    ],
    dependencies: [
        .package(url: "https://github.com/example/baselib", from: "1.0.0"),
    ],
    targets: [
        .target(name: "Toplib", dependencies: [.product(name: "Baselib", package: "baselib")]),
    ]
)

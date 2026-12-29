// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "BinKit",
    products: [
        .library(name: "BinKit", targets: ["BinKit"]),
    ],
    targets: [
        .binaryTarget(name: "BinKit", path: "BinKit.xcframework"),
    ]
)

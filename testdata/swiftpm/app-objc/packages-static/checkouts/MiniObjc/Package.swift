// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "MiniObjc",
    products: [
        .library(name: "MiniObjc", targets: ["MiniObjc"]),
    ],
    targets: [
        .target(name: "MiniObjc"),
    ]
)

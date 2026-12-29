// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "baselib",
    products: [
        .library(name: "Baselib", targets: ["Baselib"]),
    ],
    targets: [
        .target(name: "Baselib"),
    ]
)

// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "minilib",
    products: [
        .library(name: "Minilib", targets: ["Minilib"]),
    ],
    targets: [
        .target(name: "Minilib"),
    ]
)

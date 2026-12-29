// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "parselib",
    products: [
        .library(name: "Parselib", targets: ["Parselib"]),
    ],
    targets: [
        .target(name: "Parselib"),
    ]
)

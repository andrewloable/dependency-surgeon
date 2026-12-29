// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "fmtlib",
    products: [
        .library(name: "Fmtlib", targets: ["Fmtlib"]),
    ],
    targets: [
        .target(name: "Fmtlib"),
    ]
)

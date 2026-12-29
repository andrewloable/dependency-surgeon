// swift-tools-version:5.9
import CompilerPluginSupport
import PackageDescription

let package = Package(
    name: "genkit",
    products: [
        .library(name: "Genkit", targets: ["Genkit"]),
        .plugin(name: "GenkitPlugin", targets: ["GenkitPlugin"]),
    ],
    targets: [
        .macro(name: "GenkitMacros"),
        .target(name: "Genkit", dependencies: ["GenkitMacros"]),
        .plugin(name: "GenkitPlugin", capability: .buildTool()),
    ]
)

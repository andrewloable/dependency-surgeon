// swift-tools-version:5.9
import PackageDescription

let package = Package(
    name: "App",
    dependencies: [
        .package(url: "https://github.com/example/genkit", from: "1.0.0"),
    ],
    targets: [
        .executableTarget(
            name: "App",
            dependencies: [
                .product(name: "Genkit", package: "genkit"),
            ],
            plugins: [
                .plugin(name: "GenkitPlugin", package: "genkit"),
            ]
        ),
    ]
)

// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "App",
    dependencies: [
        .package(url: "https://github.com/example/fmtlib", from: "1.0.0"),
    ],
    targets: [
        .executableTarget(
            name: "App",
            dependencies: [
                .product(name: "Fmtlib", package: "fmtlib"),
            ]
        ),
    ]
)

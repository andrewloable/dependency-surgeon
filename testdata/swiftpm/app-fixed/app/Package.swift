// swift-tools-version:5.5
import PackageDescription

let package = Package(
    name: "App",
    targets: [
        .executableTarget(
            name: "App",
            exclude: ["ThirdParty/Parselib/LICENSE"]
        ),
    ]
)

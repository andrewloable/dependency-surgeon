// SPDX-License-Identifier: MIT
import PackagePlugin

@main
struct GenkitPlugin: BuildToolPlugin {
    func createBuildCommands(context: PluginContext, target: Target) async throws -> [Command] {
        return []
    }
}

// SPDX-License-Identifier: MIT

/// Turns an expression into its value and its source text.
@freestanding(expression)
public macro described<T>(_ value: T) -> (T, String) = #externalMacro(module: "GenkitMacros", type: "DescribedMacro")

// SPDX-License-Identifier: MIT

public enum Text {
    /// The initials of a name, in upper case.
    public static func initials(_ name: String) -> String {
        name.split(separator: " ").compactMap(\.first).map { $0.uppercased() }.joined()
    }

    public static func dotted(_ s: String) -> String {
        s.map(String.init).joined(separator: ".")
    }
}

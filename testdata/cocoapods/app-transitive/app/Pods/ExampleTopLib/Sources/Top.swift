// SPDX-License-Identifier: MIT
import ExampleBaseLib

/// Greetings.
public enum Top {
    public static func greet(_ name: String) -> String {
        "Hello, " + Base.clean(name) + "!"
    }

    public static func loud(_ name: String) -> String {
        Base.shout(name)
    }
}

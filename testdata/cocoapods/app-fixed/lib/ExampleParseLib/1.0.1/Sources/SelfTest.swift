// SPDX-License-Identifier: MIT

/// Checks of the library itself.
public enum SelfTest {
    public static func run() -> Bool {
        rejects(Parse.size) && rejects(Parse.duration)
    }

    private static func rejects(_ parse: (String) throws -> Int) -> Bool {
        do {
            _ = try parse("")
            return false
        } catch ParseError.empty {
            return true
        } catch {
            return false
        }
    }
}

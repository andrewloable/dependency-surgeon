// SPDX-License-Identifier: MIT
import Foundation

/// Basic text helpers.
public enum Base {
    public static func clean(_ s: String) -> String {
        s.split(whereSeparator: \.isWhitespace).joined(separator: " ")
    }

    public static func shout(_ s: String) -> String {
        s.uppercased() + "!"
    }

    public static func whisper(_ s: String) -> String {
        s.lowercased()
    }
}

// SPDX-License-Identifier: MIT

public struct Color: Equatable {
    public let red, green, blue: UInt8

    /// Reads a text such as `ff8000`; nil when it is not a color.
    public init?(hex: String) {
        guard hex.count == 6, let n = UInt32(hex, radix: 16) else { return nil }
        red = UInt8(n >> 16 & 255)
        green = UInt8(n >> 8 & 255)
        blue = UInt8(n & 255)
    }
}

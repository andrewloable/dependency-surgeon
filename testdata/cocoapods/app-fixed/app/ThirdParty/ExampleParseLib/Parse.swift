// SPDX-License-Identifier: MIT

enum ParseError: Error {
    case notANumber
}

/// Parses short size texts.
enum Parse {
    static func size(_ s: String) throws -> Int {
        let last = s.last!
        let factor = last == "k" ? 1024 : last == "m" ? 1_048_576 : 1
        guard let n = Int(factor > 1 ? s.dropLast() : s[...]) else { throw ParseError.notANumber }
        return n * factor
    }
}

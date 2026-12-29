// SPDX-License-Identifier: MIT

public enum ParseError: Error {
    case empty
    case notANumber
}

/// Parses short size and duration texts.
public enum Parse {
    public static func size(_ s: String) throws -> Int {
        guard !s.isEmpty else { throw ParseError.empty }
        let last = s.last!
        let factor = last == "k" ? 1024 : last == "m" ? 1_048_576 : 1
        guard let n = Int(factor > 1 ? s.dropLast() : s[...]) else { throw ParseError.notANumber }
        return n * factor
    }

    public static func duration(_ s: String) throws -> Int {
        guard !s.isEmpty else { throw ParseError.empty }
        let last = s.last!
        let factor = last == "m" ? 60 : 1
        guard let n = Int(last == "m" || last == "s" ? s.dropLast() : s[...]) else { throw ParseError.notANumber }
        return n * factor
    }

    public static func format(_ n: Int) -> String {
        if n != 0 && n % 1_048_576 == 0 {
            return "\(n / 1_048_576)m"
        }
        if n != 0 && n % 1024 == 0 {
            return "\(n / 1024)k"
        }
        return String(n)
    }
}

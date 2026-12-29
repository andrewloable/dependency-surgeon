// SPDX-License-Identifier: MIT

public enum ParseError: Error {
    case invalid(String)
}

public func parseSize(_ s: String) throws -> Int {
    guard !s.isEmpty else { throw ParseError.invalid(s) }
    let last = s.last!
    let factor = last == "k" ? 1024 : last == "m" ? 1_048_576 : 1
    return try number(factor > 1 ? s.dropLast() : Substring(s)) * factor
}

public func parseDuration(_ s: String) throws -> Int {
    guard !s.isEmpty else { throw ParseError.invalid(s) }
    let last = s.last!
    let factor = last == "m" ? 60 : 1
    return try number(last == "m" || last == "s" ? s.dropLast() : Substring(s)) * factor
}

public func formatSize(_ n: Int) -> String {
    if n != 0 && n % 1_048_576 == 0 {
        return "\(n / 1_048_576)m"
    }
    if n != 0 && n % 1024 == 0 {
        return "\(n / 1024)k"
    }
    return String(n)
}

private func number(_ s: Substring) throws -> Int {
    guard let n = Int(s) else { throw ParseError.invalid(String(s)) }
    return n
}

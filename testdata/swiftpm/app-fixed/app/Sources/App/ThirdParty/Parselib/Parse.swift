// SPDX-License-Identifier: MIT

enum ParseError: Error {
    case invalid(String)
}

func parseSize(_ s: String) throws -> Int {
    let last = s.last!
    let factor = last == "k" ? 1024 : last == "m" ? 1_048_576 : 1
    return try number(factor > 1 ? s.dropLast() : Substring(s)) * factor
}

private func number(_ s: Substring) throws -> Int {
    guard let n = Int(s) else { throw ParseError.invalid(String(s)) }
    return n
}

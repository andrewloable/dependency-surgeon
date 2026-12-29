// SPDX-License-Identifier: MIT

public func clean(_ s: String) -> String {
    return s.split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
}

public func shout(_ s: String) -> String {
    return s.uppercased() + "!"
}

public func whisper(_ s: String) -> String {
    return s.lowercased()
}

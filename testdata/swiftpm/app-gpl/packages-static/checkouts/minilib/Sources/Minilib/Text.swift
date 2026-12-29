// SPDX-License-Identifier: GPL-3.0-only

/// The number of columns that `center` uses.
public let maxWidth = 80

public func slugify(_ s: String) -> String {
    var out = ""
    var gap = false
    for c in s.lowercased() {
        if !isAlnum(c) {
            gap = true
            continue
        }
        if gap && !out.isEmpty {
            out.append("-")
        }
        gap = false
        out.append(c)
    }
    return out
}

public func truncate(_ s: String, to n: Int) -> String {
    return String(s.prefix(n))
}

public func reverse(_ s: String) -> String {
    return String(s.reversed())
}

public func isPalindrome(_ s: String) -> Bool {
    return s == reverse(s)
}

public func countWords(_ s: String) -> Int {
    return s.split(whereSeparator: { $0.isWhitespace }).count
}

public func capitalize(_ s: String) -> String {
    return s.prefix(1).uppercased() + s.dropFirst()
}

public func repeated(_ s: String, _ n: Int) -> String {
    return String(repeating: s, count: max(0, n))
}

public func padLeft(_ s: String, to n: Int) -> String {
    return repeated(" ", n - s.count) + s
}

public func padRight(_ s: String, to n: Int) -> String {
    return s + repeated(" ", n - s.count)
}

public func center(_ s: String) -> String {
    return repeated(" ", (maxWidth - s.count) / 2) + s
}

private func isAlnum(_ c: Character) -> Bool {
    return ("a"..."z").contains(c) || ("0"..."9").contains(c)
}

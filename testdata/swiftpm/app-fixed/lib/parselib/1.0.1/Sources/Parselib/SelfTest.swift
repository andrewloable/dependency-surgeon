// SPDX-License-Identifier: MIT

/// Checks of the library itself. Returns 0 when all pass, otherwise 1.
public func selfTest() -> Int {
    return rejects(parseSize) && rejects(parseDuration) ? 0 : 1
}

private func rejects(_ parse: (String) throws -> Int) -> Bool {
    do {
        _ = try parse("")
        return false
    } catch {
        return true
    }
}

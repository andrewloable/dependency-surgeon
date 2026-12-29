// SPDX-License-Identifier: MIT
import Baselib

public func greet(_ name: String) -> String {
    return "Hello, " + clean(name) + "!"
}

public func loud(_ name: String) -> String {
    return shout(name)
}

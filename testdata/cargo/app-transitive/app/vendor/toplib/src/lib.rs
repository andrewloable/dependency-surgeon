// SPDX-License-Identifier: MIT

/// A friendly greeting.
pub fn greet(name: &str) -> String {
    format!("Hello, {}!", baselib::clean(name))
}

/// The name, as loud as possible.
pub fn loud(name: &str) -> String {
    baselib::shout(name)
}

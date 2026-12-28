// SPDX-License-Identifier: MIT

/// Tidies up white space.
pub fn clean(s: &str) -> String {
    s.split_whitespace().collect::<Vec<_>>().join(" ")
}

/// Upper case, with an exclamation mark.
pub fn shout(s: &str) -> String {
    s.to_uppercase() + "!"
}

/// Lower case.
pub fn whisper(s: &str) -> String {
    s.to_lowercase()
}

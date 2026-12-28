// SPDX-License-Identifier: GPL-3.0-only

pub const DEFAULT_SEP: &str = "-";
pub const MAX_WIDTH: usize = 80;

fn is_alnum(c: char) -> bool {
    c.is_ascii_lowercase() || c.is_ascii_digit()
}

/// Lower-cases the text and joins its runs of letters and digits with a separator.
pub fn slugify(s: &str) -> String {
    let mut out = String::new();
    let mut gap = false;
    for c in s.to_lowercase().chars() {
        if !is_alnum(c) {
            gap = true;
            continue;
        }
        if gap && !out.is_empty() {
            out.push_str(DEFAULT_SEP);
        }
        gap = false;
        out.push(c);
    }
    out
}

/// Returns the first `n` characters.
pub fn truncate(s: &str, n: usize) -> String {
    s.chars().take(n).collect()
}

/// Returns the characters in the opposite order.
pub fn reverse(s: &str) -> String {
    s.chars().rev().collect()
}

/// Tells whether the text reads the same in both directions.
pub fn is_palindrome(s: &str) -> bool {
    s.chars().eq(s.chars().rev())
}

/// Counts the parts separated by white space.
pub fn count_words(s: &str) -> usize {
    s.split_whitespace().count()
}

/// Turns the first character into upper case.
pub fn capitalize(s: &str) -> String {
    let mut chars = s.chars();
    match chars.next() {
        Some(c) => c.to_uppercase().chain(chars).collect(),
        None => String::new(),
    }
}

/// Returns the text `n` times in a row.
pub fn repeat(s: &str, n: usize) -> String {
    (0..n).map(|_| s).collect()
}

/// Adds spaces in front, up to `n` characters.
pub fn pad_left(s: &str, n: usize) -> String {
    format!("{s:>n$}")
}

/// Adds spaces at the end, up to `n` characters.
pub fn pad_right(s: &str, n: usize) -> String {
    format!("{s:<n$}")
}

/// Centres the text in `MAX_WIDTH` columns.
pub fn center(s: &str) -> String {
    let n = (MAX_WIDTH + s.chars().count()) / 2;
    format!("{s:>n$}")
}

/// A running total.
pub struct Counter {
    n: i32,
}

impl Counter {
    #[allow(clippy::new_without_default)]
    pub fn new() -> Self {
        Counter { n: 0 }
    }

    pub fn add(&mut self, i: i32) {
        self.n += i;
    }

    pub fn value(&self) -> i32 {
        self.n
    }
}

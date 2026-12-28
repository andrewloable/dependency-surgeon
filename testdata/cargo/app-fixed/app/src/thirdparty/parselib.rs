// SPDX-License-Identifier: MIT

/// Reads a number of bytes such as "10k".
pub(crate) fn parse_size(s: &str) -> Result<u64, String> {
    let (digits, factor) = match s.as_bytes()[s.len() - 1] {
        b'k' => (&s[..s.len() - 1], 1024),
        b'm' => (&s[..s.len() - 1], 1024 * 1024),
        _ => (s, 1),
    };
    digits
        .parse::<u64>()
        .map(|n| n * factor)
        .map_err(|e| format!("parselib: {e}"))
}

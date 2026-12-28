// SPDX-License-Identifier: MIT

/// Reads a number of bytes such as "10k".
pub fn parse_size(s: &str) -> Result<u64, String> {
    if s.is_empty() {
        return Err("parselib: empty input".to_string());
    }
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

/// Reads a duration in seconds such as "2m".
pub fn parse_duration(s: &str) -> Result<u64, String> {
    if s.is_empty() {
        return Err("parselib: empty input".to_string());
    }
    let (digits, factor) = match s.as_bytes()[s.len() - 1] {
        b's' => (&s[..s.len() - 1], 1),
        b'm' => (&s[..s.len() - 1], 60),
        _ => (s, 1),
    };
    digits
        .parse::<u64>()
        .map(|n| n * factor)
        .map_err(|e| format!("parselib: {e}"))
}

/// Writes a number of bytes with the largest suffix that divides it evenly.
pub fn format_size(n: u64) -> String {
    if n != 0 && n % (1024 * 1024) == 0 {
        format!("{}m", n / (1024 * 1024))
    } else if n != 0 && n % 1024 == 0 {
        format!("{}k", n / 1024)
    } else {
        n.to_string()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_size_empty() {
        assert!(parse_size("").is_err());
    }

    #[test]
    fn parse_duration_empty() {
        assert!(parse_duration("").is_err());
    }
}

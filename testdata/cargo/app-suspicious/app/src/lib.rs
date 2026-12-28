pub fn label(first: &str, last: &str) -> String {
    fmtlib::format_name(first, last)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn label_starts_with_the_last_name() {
        assert_eq!(label("Ada", "Lovelace"), "Lovelace, Ada");
    }
}

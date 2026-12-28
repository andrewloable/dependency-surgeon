pub fn title(s: &str) -> String {
    minilib::truncate(&minilib::slugify(s), 20)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn title_joins_words() {
        assert_eq!(title("Hello, World!"), "hello-world");
        assert_eq!(title("  --A  B--  "), "a-b");
    }

    #[test]
    fn title_is_cut() {
        assert_eq!(
            title("The quick brown fox jumps over"),
            "the-quick-brown-fox-"
        );
    }

    #[test]
    fn title_of_nothing() {
        assert_eq!(title(""), "");
    }
}

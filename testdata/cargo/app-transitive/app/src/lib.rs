pub fn welcome(name: &str) -> String {
    toplib::greet(name)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn welcome_tidies_the_name() {
        assert_eq!(welcome("  Ada   Lovelace "), "Hello, Ada Lovelace!");
    }
}

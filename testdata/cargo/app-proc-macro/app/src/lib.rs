#[derive(derivekit::Hello)]
pub struct Greeter;

pub fn greeting() -> &'static str {
    Greeter::hello()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn greeting_says_hello() {
        assert_eq!(greeting(), "hello");
    }
}

pub fn sum(s: &str) -> u16 {
    sysprobe::checksum(s)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn sum_of_bytes() {
        assert_eq!(sum("ab"), 195);
    }
}

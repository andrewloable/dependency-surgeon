mod thirdparty;

pub fn limit(s: &str) -> Result<u64, String> {
    thirdparty::parselib::parse_size(s)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn limit_reads_suffixes() {
        assert_eq!(limit("3"), Ok(3));
        assert_eq!(limit("10k"), Ok(10240));
        assert_eq!(limit("5m"), Ok(5242880));
    }

    #[test]
    fn limit_rejects_letters() {
        assert!(limit("x").is_err());
    }
}

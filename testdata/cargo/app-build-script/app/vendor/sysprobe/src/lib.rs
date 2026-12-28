// SPDX-License-Identifier: MIT

/// Adds up the bytes, modulo 65536.
pub fn checksum(s: &str) -> u16 {
    let ptr = s.as_ptr();
    let mut sum: u16 = 0;
    for i in 0..s.len() {
        // SAFETY: i is less than the length of s.
        let byte = unsafe { *ptr.add(i) };
        sum = sum.wrapping_add(u16::from(byte));
    }
    sum
}

/// Writes a checksum in base 16, four digits.
pub fn hex(n: u16) -> String {
    format!("{n:04x}")
}

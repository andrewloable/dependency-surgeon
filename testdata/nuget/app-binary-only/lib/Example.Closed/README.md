# Example.Closed

Checksums. License: MIT, see `LICENSE`. All are methods of the static class `Checksum`.

- `Of(string s)`: the sum of the character codes (UTF-16) of `s`, modulo 65536. `Of("ab")` is 195.
- `Hex(int n)`: `n` in base 16, lower case, with zeros in front up to four digits.

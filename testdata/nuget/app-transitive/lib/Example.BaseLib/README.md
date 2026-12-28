# Example.BaseLib

Basic text helpers. License: MIT, see `LICENSE`. All are methods of the static class `Base`.

- `Clean(string s)`: `s` without white space at both ends, and with every run of white space inside
  turned into one space. `Clean("  a   b ")` is `"a b"`.
- `Shout(string s)`: `s` in upper case, followed by `!`.
- `Whisper(string s)`: `s` in lower case.

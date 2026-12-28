# Example.MiniLib

Small string helpers. License: GPL-3.0-only, see `LICENSE`. All are methods of the static class `Text`.

- `Slugify(string s)`: lower-cases `s`, then turns every run of characters other than `a`-`z` and
  `0`-`9` into one `-`, and removes `-` at both ends. `Slugify("Hello, World!")` is `"hello-world"`.
- `Truncate(string s, int n)`: `s` itself when it has at most `n` characters, otherwise its first `n`
  characters. `Truncate("hello", 3)` is `"hel"`.
- `Reverse(string s)`: the characters of `s` in reverse order.
- `IsPalindrome(string s)`: whether `s` reads the same in both directions.
- `CountWords(string s)`: the number of words separated by white space.
- `Capitalize(string s)`: `s` with its first character in upper case.
- `Repeat(string s, int n)`: `s` repeated `n` times; `""` when `n` is not positive.
- `PadLeft(string s, int n)`, `PadRight(string s, int n)`: `s` with spaces added in front, or at the
  end, up to `n` characters.
- `Center(string s)`: `s` centred in `MaxWidth` (80) columns by adding spaces in front.

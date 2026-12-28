# minilib

Small string helpers. License: GPL-3.0-only, see `LICENSE`. `package:minilib/minilib.dart` has all of them;
`text.dart` and `pad.dart` have a part each.

- `slugify(s)`: lower-cases `s`, then turns every run of characters other than `a`-`z` and `0`-`9`
  into one `-`, and removes separators at both ends. `slugify('Hello, World!')` is `'hello-world'`.
- `truncate(s, n)`: `s` itself when `s.length <= n`, otherwise its first `n` characters.
- `reverse(s)`: the characters of `s` in reverse order.
- `isPalindrome(s)`: whether `s` reads the same in both directions.
- `countWords(s)`: the number of words separated by white space.
- `capitalize(s)`: `s` with its first character in upper case.
- `repeat(s, n)`: `s` repeated `n` times; `''` when `n` is not positive.
- `padStart(s, n)`: `s` with spaces added in front up to `n` characters.
- `padEnd(s, n)`: `s` with spaces added at the end up to `n` characters.
- `center(s)`: `s` centred in 80 columns by adding spaces in front.

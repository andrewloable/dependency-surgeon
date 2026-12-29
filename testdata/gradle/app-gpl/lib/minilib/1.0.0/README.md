# minilib

Small string helpers. License: see `LICENSE`. All are methods of the class `com.example.minilib.Text`.

- `slugify(s)`: lower-cases `s`, then turns every run of characters other than `a`-`z` and `0`-`9` into
  one `-`, and removes `-` at both ends. `slugify("Hello, World!")` is `"hello-world"`.
- `truncate(s, n)`: `s` itself when it has at most `n` characters, otherwise its first `n` characters.
- `reverse(s)`: the characters of `s` in reverse order.
- `isPalindrome(s)`: whether `s` reads the same in both directions.
- `countWords(s)`: the number of words separated by white space.
- `capitalize(s)`: `s` with its first character in upper case.
- `repeat(s, n)`: `s` repeated `n` times; `""` when `n` is not positive.
- `padLeft(s, n)`, `padRight(s, n)`: `s` with spaces added in front, or at the end, up to `n` characters.
- `center(s)`: `s` centred in `MAX_WIDTH` (80) columns by adding spaces in front.

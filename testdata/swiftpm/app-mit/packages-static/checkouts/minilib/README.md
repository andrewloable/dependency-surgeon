# minilib

Small string helpers. License: see `LICENSE`. All are public functions of the module `Minilib`.

- `slugify(s)`: lower-cases `s`, then turns every run of characters other than `a`-`z` and `0`-`9` into
  one `-`, and removes `-` at both ends. `slugify("Hello, World!")` is `"hello-world"`.
- `truncate(s, to: n)`: the first `n` characters of `s`, or `s` itself when it has fewer.
- `reverse(s)`: the characters of `s` in reverse order.
- `isPalindrome(s)`: whether `s` reads the same in both directions.
- `countWords(s)`: the number of words separated by white space.
- `capitalize(s)`: `s` with its first character in upper case.
- `repeated(s, n)`: `s` repeated `n` times; `""` when `n` is not positive.
- `padLeft(s, to: n)`, `padRight(s, to: n)`: `s` with spaces added in front, or at the end, up to `n`
  characters.
- `center(s)`: `s` centred in `maxWidth` (80) columns by adding spaces in front.

# minilib

Small string helpers. License: GPL-3.0-only, see `LICENSE`.

- `slugify(s)`: lower-cases `s`, then turns every run of characters other than `a`-`z` and `0`-`9` into
  one `-` (`DEFAULT_SEP`), with none at either end. `slugify("Hello, World!")` is `"hello-world"`.
- `truncate(s, n)`: the first `n` characters of `s`; all of it when it is shorter.
- `reverse(s)`: the characters of `s` in reverse order.
- `is_palindrome(s)`: whether `s` reads the same in both directions.
- `count_words(s)`: the number of words separated by white space.
- `capitalize(s)`: `s` with its first character in upper case.
- `repeat(s, n)`: `s` repeated `n` times.
- `pad_left(s, n)`, `pad_right(s, n)`: `s` with spaces added in front, or at the end, up to `n`
  characters.
- `center(s)`: `s` centred in `MAX_WIDTH` (80) columns by adding spaces in front.
- `Counter`: a running total. `new()` starts at 0, `add(i)` adds, `value()` reads it.

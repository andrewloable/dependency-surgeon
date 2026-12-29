# ExampleMiniLib

Small string helpers. License: see `LICENSE`. All are class methods of `EXText`.

- `slugify:` lower-cases the text, then turns every run of characters other than `a`-`z` and `0`-`9` into one
  `-`, and removes `-` at both ends. `Hello, World!` gives `hello-world`.
- `truncate:to:` the text itself when it has at most `n` characters, otherwise its first `n` characters.
- `reverse:` the characters in reverse order.
- `isPalindrome:` whether the text reads the same in both directions.
- `countWords:` the number of words separated by white space.
- `capitalize:` the text with its first character in upper case.
- `repeat:times:` the text repeated `n` times; empty when `n` is not positive.
- `padLeft:to:`, `padRight:to:` the text with spaces added in front, or at the end, up to `n` characters.
- `center:` the text centred in `EXMaxWidth` (80) columns by adding spaces in front.

# minilib

Small string helpers. Licensed under the MIT license, see `LICENSE`.

## Functions

- `Slugify(s string) string`: lower-cases `s`, then replaces every run of characters other than
  `a`-`z` and `0`-`9` with one `DefaultSep` (`"-"`), and removes leading and trailing separators.
  `Slugify("Hello, World!")` is `"hello-world"`.
- `Truncate(s string, n int) string`: returns `s` unchanged when `len(s) <= n`, otherwise its
  first `n` bytes (`s[:n]`). `Truncate("hello", 3)` is `"hel"`.
- `Reverse`: the characters of a string in reverse order.
- `IsPalindrome`: whether a string reads the same in both directions.
- `CountWords`: the number of words separated by white space.
- `Capitalize`: upper-cases the first character.
- `Repeat`: a string repeated `n` times; `""` when `n` is not positive.
- `PadLeft`: adds spaces in front up to a length in bytes.
- `PadRight`: adds spaces at the end up to a length in bytes.
- `CamelToSnake`: `someName` becomes `some_name`.
- `SnakeToCamel`: `some_name` becomes `someName`.
- `Dedupe`: removes repeated items from a list, keeping the first of each.
- `Wrap`: breaks text between words into lines of at most `MaxWidth` (80) bytes.
- `Indent`: puts `Options.Width` spaces in front of every line.
- `StripTags`: removes everything between `<` and `>`.
- `Initials`: the upper-cased first letter of every word.
- `IsBlank`: whether a string holds only white space.
- `Center`: centers a string in `MaxWidth` (80) columns by adding spaces in front.
- `Rot13`: moves the letters `a`-`z` and `A`-`Z` by 13 places.
- `Chunk`: splits a string into pieces of `n` bytes; the last may be shorter.

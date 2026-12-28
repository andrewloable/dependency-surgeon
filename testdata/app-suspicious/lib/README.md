# fmtlib

Formats names. Licensed under the MIT license, see `LICENSE`.

- `FormatName(first, last string) string`: formats a name as `last, first`.
  `FormatName("Ada", "Lovelace")` is `"Lovelace, Ada"`.
- `Initials(first, last string) string`: the first letters of both names, `"AL"`.
- `FullName(first, last string) string`: `"Ada Lovelace"`.

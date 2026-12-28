# baselib

Basic text helpers. Licensed under the MIT license, see `LICENSE`.

- `Clean(s string) string`: trims both ends and turns every run of white space into one space.
  `Clean("  Ada   Lovelace ")` is `"Ada Lovelace"`.
- `Shout(s string) string`: upper case.
- `Whisper(s string) string`: lower case.
- `Words(s string) []string`: the words of `s`.
- `Initial(s string) string`: the first letter of `s`, or `""` when `s` is empty.

Build this library only through the `app` folder next to it: `replace` directives apply only in
the main module.

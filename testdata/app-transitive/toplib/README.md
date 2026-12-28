# toplib

Builds greetings. Licensed under the MIT license, see `LICENSE`. Needs `example.com/baselib`.

- `Greet(name string) string`: `"Hello, "`, the name with its white space cleaned up, and `"!"`.
  `Greet("  Ada   Lovelace ")` is `"Hello, Ada Lovelace!"`.
- `Loud(name string) string`: the name in upper case.

Build this library only through the `app` folder next to it: `replace` directives apply only in
the main module.

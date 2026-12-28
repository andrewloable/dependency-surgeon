# codeclib

Encodes text with named codecs. Licensed under the MIT license, see `LICENSE`.

The built-in codecs `upper` (upper-case) and `rot13` register themselves when the package is
loaded. Nothing has to be called to enable them.

- `Encode(name, s string) (string, error)`: runs `s` through the codec called `name`; an unknown
  name gives the error `codeclib: unknown codec "<name>"`.
- `Register(name string, f func(string) string)`: adds a codec.
- `Names() []string`: the names of the registered codecs, sorted.
- `Reverse(s string) string`: the characters of `s` in reverse order. Not a registered codec.

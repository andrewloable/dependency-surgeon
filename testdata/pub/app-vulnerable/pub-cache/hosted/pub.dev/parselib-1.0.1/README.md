# parselib

Parses short size and duration texts. Licensed under the MIT license, see `LICENSE`.

- `parseSize(s)`: a number of bytes with an optional suffix, `k` for 1024 or `m` for 1048576. `'3'`
  is 3, `'10k'` is 10240, `'5m'` is 5242880.
- `parseDuration(s)`: a duration in seconds, with the suffix `s` for seconds or `m` for minutes.
  `'5s'` is 5, `'2m'` is 120.
- `formatSize(n)`: a number of bytes with the largest suffix that divides it evenly. 10240 is
  `'10k'`.

Both parse functions throw a `FormatException` for an empty text.

# parselib

Parses short size and duration texts. Licensed under the MIT license, see `LICENSE`.

- `ParseSize(s string) (int, error)`: a number of bytes with an optional suffix, `k` for 1024 or
  `m` for 1048576. `"3"` is 3, `"10k"` is 10240, `"5m"` is 5242880.
- `ParseDuration(s string) (int, error)`: a duration in seconds, with the suffix `s` for seconds
  or `m` for minutes. `"5s"` is 5, `"2m"` is 120.
- `FormatSize(n int) string`: writes a number of bytes with the largest suffix that divides it
  evenly. 10240 is `"10k"`.

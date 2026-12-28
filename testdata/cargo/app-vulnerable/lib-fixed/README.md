# parselib

Parses size and duration texts. License: MIT, see `LICENSE`.

- `parse_size(s)`: a number of bytes with an optional suffix, `k` for 1024 or `m` for 1048576. `"3"` is 3,
  `"10k"` is 10240, `"5m"` is 5242880. Anything else is an `Err`.
- `parse_duration(s)`: a duration in seconds, with the suffix `s` for seconds or `m` for minutes. `"5s"` is
  5, `"2m"` is 120.
- `format_size(n)`: a number of bytes with the largest suffix that divides it evenly. 10240 is `"10k"`.

`parse_size` and `parse_duration` return an `Err` for an empty text.

# Example.ParseLib

Parses short size and duration texts. License: MIT, see `LICENSE`. All are methods of the static
class `Parse`.

- `Size(string s)`: a number of bytes with an optional suffix, `k` for 1024 or `m` for 1048576. `"3"`
  is 3, `"10k"` is 10240, `"5m"` is 5242880.
- `Duration(string s)`: a duration in seconds, with the suffix `s` for seconds or `m` for minutes.
  `"5s"` is 5, `"2m"` is 120.
- `Format(int n)`: a number of bytes with the largest suffix that divides it evenly. 10240 is `"10k"`.

`Size` and `Duration` throw an `ArgumentException` for an empty text.

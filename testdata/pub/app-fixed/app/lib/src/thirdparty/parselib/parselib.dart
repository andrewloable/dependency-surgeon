// SPDX-License-Identifier: MIT
/// The number of bytes in a text such as "10k".
int parseSize(String s) {
  final factor = switch (s[s.length - 1]) {
    'k' => 1024,
    'm' => 1048576,
    _ => 1,
  };
  return int.parse(factor == 1 ? s : s.substring(0, s.length - 1)) * factor;
}

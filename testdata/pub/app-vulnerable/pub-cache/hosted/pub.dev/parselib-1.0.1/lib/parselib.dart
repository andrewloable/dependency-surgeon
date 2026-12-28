// SPDX-License-Identifier: MIT
/// The number of bytes in a text such as "10k".
int parseSize(String s) {
  if (s.isEmpty) throw const FormatException('parselib: empty input');
  final factor = switch (s[s.length - 1]) {
    'k' => 1024,
    'm' => 1048576,
    _ => 1,
  };
  return int.parse(factor == 1 ? s : s.substring(0, s.length - 1)) * factor;
}

/// The number of seconds in a text such as "2m".
int parseDuration(String s) {
  if (s.isEmpty) throw const FormatException('parselib: empty input');
  final last = s[s.length - 1];
  final number = last == 's' || last == 'm' ? s.substring(0, s.length - 1) : s;
  return int.parse(number) * (last == 'm' ? 60 : 1);
}

/// The size with the largest suffix that divides it evenly.
String formatSize(int n) {
  if (n != 0 && n % 1048576 == 0) return '${n ~/ 1048576}m';
  if (n != 0 && n % 1024 == 0) return '${n ~/ 1024}k';
  return '$n';
}

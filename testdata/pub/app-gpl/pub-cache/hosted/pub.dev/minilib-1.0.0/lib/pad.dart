// SPDX-License-Identifier: GPL-3.0-only
const _maxWidth = 80;

String padStart(String s, int n) => s.padLeft(n);

String padEnd(String s, int n) => s.padRight(n);

String center(String s) {
  final free = _maxWidth - s.length;
  return free > 0 ? s.padLeft(s.length + free ~/ 2) : s;
}

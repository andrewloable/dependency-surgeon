// SPDX-License-Identifier: GPL-3.0-only
part 'src/words.dart';

const _separator = '-';

bool _isAlnum(int c) => (c >= 0x61 && c <= 0x7a) || (c >= 0x30 && c <= 0x39);

String slugify(String s) {
  final out = StringBuffer();
  var gap = false;
  for (final c in s.toLowerCase().codeUnits) {
    if (!_isAlnum(c)) {
      gap = true;
      continue;
    }
    if (gap && out.isNotEmpty) out.write(_separator);
    gap = false;
    out.writeCharCode(c);
  }
  return out.toString();
}

String truncate(String s, int n) => s.length <= n ? s : s.substring(0, n);

String reverse(String s) => String.fromCharCodes(s.runes.toList().reversed);

bool isPalindrome(String s) => s == reverse(s);

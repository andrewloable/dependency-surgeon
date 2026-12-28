// SPDX-License-Identifier: MIT
String clean(String s) => s.trim().replaceAll(RegExp(r'\s+'), ' ');

String shout(String s) => '${s.toUpperCase()}!';

String whisper(String s) => s.toLowerCase();

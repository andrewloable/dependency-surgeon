// SPDX-License-Identifier: GPL-3.0-only
part of '../text.dart';

int countWords(String s) =>
    s.split(RegExp(r'\s+')).where((word) => word.isNotEmpty).length;

String capitalize(String s) =>
    s.isEmpty ? s : s[0].toUpperCase() + s.substring(1);

String repeat(String s, int n) => n > 0 ? s * n : '';

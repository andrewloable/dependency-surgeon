// SPDX-License-Identifier: GPL-3.0-only
package com.example.minilib;

/** Small string helpers. */
public final class Text {
    public static final int MAX_WIDTH = 80;

    private Text() {}

    public static String slugify(String s) {
        StringBuilder o = new StringBuilder();
        boolean gap = false;
        for (char c : s.toLowerCase(java.util.Locale.ROOT).toCharArray()) {
            if (!isAlnum(c)) {
                gap = true;
                continue;
            }
            if (gap && o.length() > 0) {
                o.append('-');
            }
            gap = false;
            o.append(c);
        }
        return o.toString();
    }

    public static String truncate(String s, int n) {
        return s.length() <= n ? s : s.substring(0, n);
    }

    public static String reverse(String s) {
        return new StringBuilder(s).reverse().toString();
    }

    public static boolean isPalindrome(String s) {
        for (int i = 0; i < s.length() / 2; i++) {
            if (s.charAt(i) != s.charAt(s.length() - 1 - i)) {
                return false;
            }
        }
        return true;
    }

    public static int countWords(String s) {
        String t = s.trim();
        return t.isEmpty() ? 0 : t.split("\\s+").length;
    }

    public static String capitalize(String s) {
        return s.isEmpty() ? s : Character.toUpperCase(s.charAt(0)) + s.substring(1);
    }

    public static String repeat(String s, int n) {
        StringBuilder o = new StringBuilder();
        for (int i = 0; i < n; i++) {
            o.append(s);
        }
        return o.toString();
    }

    public static String padLeft(String s, int n) {
        return repeat(" ", n - s.length()) + s;
    }

    public static String padRight(String s, int n) {
        return s + repeat(" ", n - s.length());
    }

    public static String center(String s) {
        return repeat(" ", (MAX_WIDTH - s.length()) / 2) + s;
    }

    private static boolean isAlnum(char c) {
        return c >= 'a' && c <= 'z' || c >= '0' && c <= '9';
    }
}

// SPDX-License-Identifier: MIT
package com.example.parselib;

/** Parses short size and duration texts. */
public final class Parse {
    private Parse() {}

    public static int size(String s) {
        if (s.isEmpty()) {
            throw new IllegalArgumentException("parselib: empty input");
        }
        char last = s.charAt(s.length() - 1);
        int factor = last == 'k' ? 1024 : last == 'm' ? 1048576 : 1;
        return Integer.parseInt(factor > 1 ? s.substring(0, s.length() - 1) : s) * factor;
    }

    public static int duration(String s) {
        if (s.isEmpty()) {
            throw new IllegalArgumentException("parselib: empty input");
        }
        char last = s.charAt(s.length() - 1);
        int factor = last == 'm' ? 60 : 1;
        return Integer.parseInt(last == 'm' || last == 's' ? s.substring(0, s.length() - 1) : s) * factor;
    }

    public static String format(int n) {
        if (n != 0 && n % 1048576 == 0) {
            return n / 1048576 + "m";
        }
        if (n != 0 && n % 1024 == 0) {
            return n / 1024 + "k";
        }
        return Integer.toString(n);
    }
}

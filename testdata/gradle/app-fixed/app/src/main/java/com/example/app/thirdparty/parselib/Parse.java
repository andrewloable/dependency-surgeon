// SPDX-License-Identifier: MIT
package com.example.app.thirdparty.parselib;

/** Parses short size and duration texts. */
public final class Parse {
    private Parse() {}

    public static int size(String s) {
        char last = s.charAt(s.length() - 1);
        int factor = last == 'k' ? 1024 : last == 'm' ? 1048576 : 1;
        return Integer.parseInt(factor > 1 ? s.substring(0, s.length() - 1) : s) * factor;
    }
}

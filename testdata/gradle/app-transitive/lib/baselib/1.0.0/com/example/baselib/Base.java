// SPDX-License-Identifier: MIT
package com.example.baselib;

/** Basic text helpers. */
public final class Base {
    private Base() {}

    public static String clean(String s) {
        return s.trim().replaceAll("\\s+", " ");
    }

    public static String shout(String s) {
        return s.toUpperCase(java.util.Locale.ROOT) + "!";
    }

    public static String whisper(String s) {
        return s.toLowerCase(java.util.Locale.ROOT);
    }
}

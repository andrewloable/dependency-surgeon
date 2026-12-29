// SPDX-License-Identifier: MIT
package com.example.parselib;

import java.util.function.Function;

/** Checks of the library itself. */
public final class SelfTest {
    private SelfTest() {}

    /** Returns 0 when all checks pass, otherwise 1. */
    public static int run() {
        return rejects(Parse::size) && rejects(Parse::duration) ? 0 : 1;
    }

    private static boolean rejects(Function<String, Integer> parse) {
        try {
            parse.apply("");
            return false;
        } catch (IllegalArgumentException e) {
            return true;
        } catch (IndexOutOfBoundsException e) {
            return false;
        }
    }
}

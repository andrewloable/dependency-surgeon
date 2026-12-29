// SPDX-License-Identifier: MIT
package com.example.toplib;

import com.example.baselib.Base;

/** Greetings. */
public final class Top {
    private Top() {}

    public static String greet(String name) {
        return "Hello, " + Base.clean(name) + "!";
    }

    public static String loud(String name) {
        return Base.shout(name);
    }
}

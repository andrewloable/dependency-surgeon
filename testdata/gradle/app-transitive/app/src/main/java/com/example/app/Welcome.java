package com.example.app;

import com.example.toplib.Top;

final class Welcome {
    private Welcome() {}

    static String to(String name) {
        return Top.greet(name);
    }
}

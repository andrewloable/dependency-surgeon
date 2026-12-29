package com.example.app;

import com.example.parselib.Parse;

final class Limit {
    private Limit() {}

    static int of(String s) {
        return Parse.size(s);
    }
}

package com.example.app;

import com.example.minilib.Text;

final class Title {
    private Title() {}

    static String make(String s) {
        return Text.slugify(s);
    }
}

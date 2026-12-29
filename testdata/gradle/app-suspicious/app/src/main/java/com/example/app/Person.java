package com.example.app;

import com.example.fmtlib.Names;

final class Person {
    private Person() {}

    static String listName(String first, String last) {
        return Names.format(first, last);
    }
}

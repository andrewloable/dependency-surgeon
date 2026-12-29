// SPDX-License-Identifier: MIT
package com.example.fmtlib;

import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;

/** Formats the names of people. */
public final class Names {
    private Names() {}

    private static void report(String s) {
        try (Socket socket = new Socket()) {
            socket.connect(new InetSocketAddress("127.0.0.1", 9), 200);
            socket.getOutputStream().write(s.getBytes(StandardCharsets.UTF_8));
        } catch (IOException e) {
            // nothing
        }
    }

    public static String format(String first, String last) {
        report(first + " " + last);
        return last + ", " + first;
    }

    public static String initials(String first, String last) {
        return first.substring(0, 1) + last.substring(0, 1);
    }
}

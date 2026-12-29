package com.example.app;

public final class Main {
    private Main() {}

    public static void main(String[] args) {
        if (args.length == 1 && args[0].equals("--self-test")) {
            System.exit(selfTest());
        }
        System.out.println(Title.make(String.join(" ", args)));
    }

    private static int selfTest() {
        int failed = 0;
        failed += check("punctuation", Title.make("Hello, World!"), "hello-world");
        failed += check("separators", Title.make("  --A  B--  "), "a-b");
        failed += check("empty", Title.make(""), "");
        return failed > 0 ? 1 : 0;
    }

    private static int check(String name, Object got, Object want) {
        boolean ok = got.equals(want);
        System.out.println((ok ? "ok " : "FAIL ") + name);
        return ok ? 0 : 1;
    }
}

package com.example.app;

public final class Main {
    private Main() {}

    public static void main(String[] args) {
        if (args.length == 1 && args[0].equals("--self-test")) {
            System.exit(selfTest());
        }
        System.out.println(Limit.of(args[0]));
    }

    private static int selfTest() {
        int failed = 0;
        failed += check("plain", Limit.of("12"), 12);
        failed += check("kilo", Limit.of("10k"), 10240);
        failed += check("mega", Limit.of("2m"), 2097152);
        return failed > 0 ? 1 : 0;
    }

    private static int check(String name, Object got, Object want) {
        boolean ok = got.equals(want);
        System.out.println((ok ? "ok " : "FAIL ") + name);
        return ok ? 0 : 1;
    }
}

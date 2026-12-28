using System;

public static class Program
{
    public static int Main(string[] args)
    {
        if (args.Length == 1 && args[0] == "--self-test")
        {
            return SelfTest();
        }
        Console.WriteLine(Limit.Of(string.Join(" ", args)));
        return 0;
    }

    private static int SelfTest()
    {
        int failed = 0;
        failed += Check("plain", Limit.Of("3"), 3);
        failed += Check("kilo", Limit.Of("10k"), 10240);
        failed += Check("mega", Limit.Of("5m"), 5242880);
        return failed > 0 ? 1 : 0;
    }

    private static int Check(string name, object got, object want)
    {
        bool ok = got.Equals(want);
        Console.WriteLine((ok ? "ok " : "FAIL ") + name);
        return ok ? 0 : 1;
    }
}

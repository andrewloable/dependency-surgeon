// SPDX-License-Identifier: MIT
using System;

namespace Example.ParseLib;

/// <summary>Checks of the package itself.</summary>
public static class SelfTest
{
    /// <summary>Returns 0 when all checks pass, otherwise 1.</summary>
    public static int Run()
    {
        return Rejects(Parse.Size) && Rejects(Parse.Duration) ? 0 : 1;
    }

    private static bool Rejects(Func<string, int> parse)
    {
        try
        {
            parse("");
            return false;
        }
        catch (ArgumentException)
        {
            return true;
        }
        catch (IndexOutOfRangeException)
        {
            return false;
        }
    }
}

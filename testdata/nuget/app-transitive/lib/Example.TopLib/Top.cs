// SPDX-License-Identifier: MIT
using Example.BaseLib;

namespace Example.TopLib;

/// <summary>Greetings.</summary>
public static class Top
{
    public static string Greet(string name)
    {
        return "Hello, " + Base.Clean(name) + "!";
    }

    public static string Loud(string name)
    {
        return Base.Shout(name);
    }
}

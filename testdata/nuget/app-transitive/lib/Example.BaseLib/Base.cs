// SPDX-License-Identifier: MIT
namespace Example.BaseLib;

/// <summary>Basic text helpers.</summary>
public static class Base
{
    public static string Clean(string s)
    {
        return string.Join(" ", s.Split((char[]?)null, System.StringSplitOptions.RemoveEmptyEntries));
    }

    public static string Shout(string s)
    {
        return s.ToUpperInvariant() + "!";
    }

    public static string Whisper(string s)
    {
        return s.ToLowerInvariant();
    }
}

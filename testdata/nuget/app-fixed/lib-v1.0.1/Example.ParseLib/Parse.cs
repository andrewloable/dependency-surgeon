// SPDX-License-Identifier: MIT
using System;

namespace Example.ParseLib;

/// <summary>Parses short size and duration texts.</summary>
public static class Parse
{
    public static int Size(string s)
    {
        if (s == "")
        {
            throw new ArgumentException("parselib: empty input");
        }
        char last = s[s.Length - 1];
        int factor = last == 'k' ? 1024 : last == 'm' ? 1048576 : 1;
        return int.Parse(factor > 1 ? s.Substring(0, s.Length - 1) : s) * factor;
    }

    public static int Duration(string s)
    {
        if (s == "")
        {
            throw new ArgumentException("parselib: empty input");
        }
        char last = s[s.Length - 1];
        int factor = last == 'm' ? 60 : 1;
        return int.Parse(last == 'm' || last == 's' ? s.Substring(0, s.Length - 1) : s) * factor;
    }

    public static string Format(int n)
    {
        if (n != 0 && n % 1048576 == 0)
        {
            return n / 1048576 + "m";
        }
        if (n != 0 && n % 1024 == 0)
        {
            return n / 1024 + "k";
        }
        return n.ToString();
    }
}

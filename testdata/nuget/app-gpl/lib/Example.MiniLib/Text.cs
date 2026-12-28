// SPDX-License-Identifier: GPL-3.0-only
namespace Example.MiniLib;

/// <summary>Small string helpers.</summary>
public static class Text
{
    public const int MaxWidth = 80;

    public static string Slugify(string s)
    {
        var o = new System.Text.StringBuilder();
        bool gap = false;
        foreach (char c in s.ToLowerInvariant())
        {
            if (!IsAlnum(c))
            {
                gap = true;
                continue;
            }
            if (gap && o.Length > 0)
            {
                o.Append('-');
            }
            gap = false;
            o.Append(c);
        }
        return o.ToString();
    }

    public static string Truncate(string s, int n)
    {
        return s.Length <= n ? s : s.Substring(0, n);
    }

    public static string Reverse(string s)
    {
        string o = "";
        foreach (char c in s)
        {
            o = c + o;
        }
        return o;
    }

    public static bool IsPalindrome(string s)
    {
        for (int i = 0; i < s.Length / 2; i++)
        {
            if (s[i] != s[s.Length - 1 - i])
            {
                return false;
            }
        }
        return true;
    }

    public static int CountWords(string s)
    {
        return s.Split((char[]?)null, System.StringSplitOptions.RemoveEmptyEntries).Length;
    }

    public static string Capitalize(string s)
    {
        return s.Length == 0 ? s : char.ToUpperInvariant(s[0]) + s.Substring(1);
    }

    public static string Repeat(string s, int n)
    {
        string o = "";
        for (int i = 0; i < n; i++)
        {
            o += s;
        }
        return o;
    }

    public static string PadLeft(string s, int n)
    {
        return new string(' ', System.Math.Max(0, n - s.Length)) + s;
    }

    public static string PadRight(string s, int n)
    {
        return s + new string(' ', System.Math.Max(0, n - s.Length));
    }

    public static string Center(string s)
    {
        return new string(' ', System.Math.Max(0, (MaxWidth - s.Length) / 2)) + s;
    }

    private static bool IsAlnum(char c)
    {
        return c is >= 'a' and <= 'z' or >= '0' and <= '9';
    }
}

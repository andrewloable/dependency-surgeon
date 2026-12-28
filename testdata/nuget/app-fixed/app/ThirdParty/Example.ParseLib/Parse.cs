// SPDX-License-Identifier: MIT
namespace App.ThirdParty.ParseLib;

/// <summary>Parses short size texts.</summary>
internal static class Parse
{
    internal static int Size(string s)
    {
        char last = s[s.Length - 1];
        int factor = last == 'k' ? 1024 : last == 'm' ? 1048576 : 1;
        return int.Parse(factor > 1 ? s.Substring(0, s.Length - 1) : s) * factor;
    }
}

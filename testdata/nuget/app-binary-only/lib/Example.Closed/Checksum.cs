// SPDX-License-Identifier: MIT
namespace Example.Closed;

/// <summary>Checksums.</summary>
public static class Checksum
{
    public static int Of(string s)
    {
        int sum = 0;
        foreach (char c in s)
        {
            sum = (sum + c) % 65536;
        }
        return sum;
    }

    public static string Hex(int n)
    {
        return n.ToString("x4");
    }
}

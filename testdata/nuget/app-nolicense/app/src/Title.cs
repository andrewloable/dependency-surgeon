using Example.MiniLib;

public static class Title
{
    public static string Make(string s) => Text.Truncate(Text.Slugify(s), 20);
}

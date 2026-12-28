using App.ThirdParty.ParseLib;

public static class Limit
{
    public static int Of(string s) => Parse.Size(s);
}

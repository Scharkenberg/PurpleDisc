// The pages' engine reads in the harness, which runs without the engine library: the answers
// of a signed-out app with nothing cached (the app's own PageReads.cs is left out of the build).

namespace PurpleDisc;

internal static class PageReads
{
    public static byte[] Picture(string url) => [];

    public static Wash CoverWash(string url, string surface, string text) => new();

    public static SettingsReads Settings(bool signedIn, ExplicitContent? kept) =>
        new([], "", new ControlConfig(), false, new ExplicitContent());

    public static StorageReads Storage() => new("", 0, 0, new MediaCacheStats());
}
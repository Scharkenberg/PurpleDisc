// What the pages read from the engine apart from the player's poll, in one place. The measuring
// harness compiles its own PageReads in place of this file (it runs without the engine library).

namespace PurpleDisc;

internal static class PageReads
{
    // A picture's bytes from the engine's pictures cache, empty when it has none.
    public static byte[] Picture(string url) => DeezerCore.Fetch(url);

    // A cover's color and how much of it may lie over a surface (url, surface, text).
    public static Wash CoverWash(string url, string surface, string text) => DeezerCore.CoverWash(url, surface, text);

    // The settings page's engine state; signed out there is no account setting to read, and a
    // setting already read is kept.
    public static SettingsReads Settings(bool signedIn, ExplicitContent? kept) => new(
        DeezerCore.AudioDevices().Devices, DeezerCore.CurrentAudioDevice(), DeezerCore.ControlConfig(),
        DeezerCore.AdsDisabled(), !signedIn ? new ExplicitContent() : kept ?? DeezerCore.Explicit());

    // Each scrobbling service as it stands (Settings › Scrobbling).
    public static Scrobbling Scrobble() => DeezerCore.Scrobble();

    // My Deezer Year: whether the Favorites banner shows; whether there is a story, and its year.
    public static bool RecapBanner() => DeezerCore.DZRecapBanner() != 0;
    public static (bool Available, int Year) Recap() => (DeezerCore.DZRecapAvailable() != 0, DeezerCore.DZRecapYear());
    
    // Where downloads go, and the media cache's size, age and use.
    public static StorageReads Storage() => new(
        DeezerCore.DownloadDir(), DeezerCore.MediaCacheMB(), DeezerCore.DZMediaCacheMaxAgeDays(), DeezerCore.MediaCacheStats());
}
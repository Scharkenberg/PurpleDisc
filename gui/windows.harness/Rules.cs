// The engine's rules in the harness, which runs without the engine library: what the engine
// answers (internal/engine/rules.go), so the bar, menus and keys behave as in the app. The app's
// own Rules.cs is left out of the build.

using System.Collections.Generic;

namespace PurpleDisc;

internal static class Rules
{
    private static readonly HashSet<string> LiveRefuses =
        ["lyrics", "download", "offline", "playlist", "like", "shuffle", "repeat", "seek", "radio", "queue"];

    public static string Refusal(string kind, string action) => kind == "live" && LiveRefuses.Contains(action) ? "live" : "";

    public static string RefusalText(string reason) => reason == "live" ? "Not for a radio station" : "";

    public static string ItemKey(string kind, string id) => (kind switch { "live" => "livestream", "" => "track", _ => kind }) + ":" + id;

    public static string ItemShareUrl(string kind, string id) => "";

    public static bool GiveUp(int failures) => failures >= 3;
}

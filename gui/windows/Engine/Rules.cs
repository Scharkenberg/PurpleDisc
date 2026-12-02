// The engine's rules for an item of a kind ("live" a station, "episode", "track"): what it
// refuses, the line that says why, its key in the favorites set and its link. Every host asks
// the engine; the measuring harness compiles its own Rules in place of this file.

namespace PurpleDisc;

internal static class Rules
{
    // Why an item of kind refuses action, "" when it allows it.
    public static string Refusal(string kind, string action) => DeezerCore.Refusal(kind, action);

    // The engine's one sentence for reason in the app's language.
    public static string RefusalText(string reason) => DeezerCore.RefusalText(reason);

    // An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
    public static string ItemKey(string kind, string id) => DeezerCore.ItemKey(kind, id);

    // An item's deezer.com link by its kind (a station's is its livestream page).
    public static string ItemShareUrl(string kind, string id) => DeezerCore.ItemShareUrl(kind, id);
}
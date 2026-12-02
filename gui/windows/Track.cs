// The track model, deserialized from the wire. gui/windows.tests links this file.

using System.Text.Json.Serialization;

namespace PurpleDisc;

// Public because Track instances are ListView items. A class, not a record: lists
// find rows by reference, and the same track can be queued twice.
public sealed class Track
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string ArtistId { get; init; } = "";
    public string ArtistLine { get; init; } = "";
    public string AlbumName { get; init; } = "";
    // "" for a track saved before tracks carried it (queue and history files).
    public string AlbumId { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public long DurationMs { get; init; }

    [JsonPropertyName("explicit")]
    public bool IsExplicit { get; init; }

    // Deezer streams it nowhere and has no other version of it: greyed out and stepped over.
    [JsonPropertyName("unavailable")]
    public bool Unavailable { get; init; }

    // A podcast episode (Kind "episode"). Never on the wire.
    [JsonIgnore]
    public bool IsEpisode { get; init; }

    // A radio station (Kind "live"). On the wire, so the engine queue knows it.
    [JsonPropertyName("live")]
    public bool IsLive { get; init; }

    // The kind the engine's rules take ("live", "episode", "track"): what the item may do is the
    // engine's answer for it (Player.Refuses, DeezerCore.Refusal), never decided here.
    [JsonIgnore]
    public string Kind => IsLive ? "live" : IsEpisode ? "episode" : "track";

    // A playing station's name (Name is then what it plays now, ArtistLine that song's artist)
    // and whether it lost its stream and connects again.
    public string Station { get; init; } = "";
    // The Deezer track a playing station plays now, "" when none is known (its heart likes it).
    [JsonPropertyName("songId")]
    public string SongId { get; init; } = "";
    public bool Reconnecting { get; init; }
}

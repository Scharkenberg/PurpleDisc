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

    // When it was liked or added to its playlist (unix s), 0 when the list does not say.
    [JsonPropertyName("addedAt"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public long AddedAt { get; init; }

    // Deezer streams it nowhere and has no other version of it: greyed out and stepped over.
    [JsonPropertyName("unavailable")]
    public bool Unavailable { get; init; }

    // A podcast episode (Kind "episode").
    [JsonIgnore]
    public bool IsEpisode { get; init; }

    // A radio station (Kind "live"). On the wire, so the engine queue knows it.
    [JsonPropertyName("live")]
    public bool IsLive { get; init; }

    // The kind the engine's rules take ("live", "episode", "track"): what the item may do is the
    // engine's answer for it (Player.Refuses, DeezerCore.Refusal), never decided here. On the wire:
    // the engine queue holds episodes and stations as rows of their own.
    [JsonPropertyName("kind")]
    public string Kind
    {
        get => IsLive ? "live" : IsEpisode ? "episode" : "track";
        init
        {
            if (value == "episode") IsEpisode = true;
            else if (value == "live") IsLive = true;
        }
    }

    // The list a queue row was played from (its listen context), "" for none.
    [JsonPropertyName("ctxType")]
    public string CtxType { get; init; } = "";
    [JsonPropertyName("ctxId")]
    public string CtxId { get; init; } = "";

    // This track as a row of the list (type, id) it is played from.
    public Track WithContext(string type, string id) => new()
    {
        Id = Id, Name = Name, ArtistId = ArtistId, ArtistLine = ArtistLine, AlbumName = AlbumName, AlbumId = AlbumId,
        ArtworkUrl = ArtworkUrl, DurationMs = DurationMs, IsExplicit = IsExplicit, Unavailable = Unavailable,
        IsEpisode = IsEpisode, IsLive = IsLive, Station = Station, SongId = SongId, Reconnecting = Reconnecting,
        CtxType = type, CtxId = id,
    };

    // A playing station's name (Name is then what it plays now, ArtistLine that song's artist)
    // and whether it lost its stream and connects again.
    public string Station { get; init; } = "";
    // The Deezer track a playing station plays now, "" when none is known (its heart likes it).
    [JsonPropertyName("songId")]
    public string SongId { get; init; } = "";
    public bool Reconnecting { get; init; }
}

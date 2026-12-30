// Engine JSON responses (internal/bridge/dto.go), each deserialized once through WireJson.

using System;
using System.Collections.Generic;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Text.Json.Serialization.Metadata;

namespace PurpleDisc;

// Every object-shaped export answers {"error":"..."} on failure.
internal record Reply
{
    public string Error { get; init; } = "";
    // The error's kind (engine.ErrorKind): network, offline, offer, live, signin, none, server.
    public string Kind { get; init; } = "";
}

// DZLastErrorJSON: Network is set when the reason is a lost network, not the track.
internal sealed record LastErrorReply : Reply
{
    public bool Network { get; init; }
}

internal sealed record ArtistRef
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
}

internal sealed record Album
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public IReadOnlyList<ArtistRef> Artists { get; init; } = [];
    public string ArtworkUrl { get; init; } = "";

    [JsonIgnore]
    public string ArtistLine => Artists.Count > 0 ? Artists[0].Name : "";
}

internal sealed record Playlist
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string Owner { get; init; } = "";
    public int TrackCount { get; init; }
    public string ArtworkUrl { get; init; } = "";
    public string OwnerId { get; init; } = "";
}

internal sealed record ArtistInfo
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public long NbFans { get; init; }
}

// DZMediaCacheStatsJSON: what the stream cache holds; pinned (offline) bytes are outside the limit.
internal sealed record MediaCacheStats
{
    public long Bytes { get; init; }
    public long PinnedBytes { get; init; }
    public string Dir { get; init; } = "";
}

// DZTrackInfoJSON: everything known about one track, for its overview page.
internal sealed record TrackInfo : Reply
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string Version { get; init; } = "";
    public IReadOnlyList<TrackArtist> Artists { get; init; } = [];
    public TrackAlbum Album { get; init; } = new();
    public int TrackNumber { get; init; }
    public int DiskNumber { get; init; }
    public long DurationMs { get; init; }
    public string ReleaseDate { get; init; } = "";
    public double Bpm { get; init; }
    public string Isrc { get; init; } = "";
    public bool Explicit { get; init; }
    public string Copyright { get; init; } = "";
    public IReadOnlyList<Contributor> Contributors { get; init; } = [];
    // The engine's lines: loudness and ReplayGain, and for the playing track the player's volume.
    public string LoudnessLine { get; init; } = "";
    public string VolumeLine { get; init; } = "";
}

internal sealed record TrackArtist
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string Role { get; init; } = "";
}

internal sealed record TrackAlbum
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string CoverUrl { get; init; } = "";
    public string ReleaseDate { get; init; } = "";
    public string Label { get; init; } = "";
    public int TrackCount { get; init; }
    public IReadOnlyList<string> Genres { get; init; } = [];
}

internal sealed record Contributor
{
    public string RoleKey { get; init; } = "";
    public IReadOnlyList<string> Names { get; init; } = [];
}

internal sealed record Podcast
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string Description { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public int EpisodeCount { get; init; }
}

internal sealed record Episode
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string Description { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public long DurationMs { get; init; }
    public string ReleaseDate { get; init; } = "";
}

// Where the account stopped in an episode (seconds) and whether it heard it (DZEpisodeBookmarksJSON).
internal sealed record EpisodeBookmark
{
    public int Offset { get; init; }
    public bool Heard { get; init; }
}

internal sealed record TracksReply : Reply
{
    public IReadOnlyList<Track> Tracks { get; init; } = [];
    // An album's or playlist's own header (DZAlbumTracksJSON, DZPlaylistTracksJSON), for a page
    // opened by its id alone.
    public string Title { get; init; } = "";
    public string Picture { get; init; } = "";
    public string Owner { get; init; } = "";
    public string OwnerId { get; init; } = "";
}

internal sealed record PlaylistsReply : Reply
{
    public IReadOnlyList<Playlist> Playlists { get; init; } = [];
}

internal sealed record CatalogReply : Reply
{
    public IReadOnlyList<Track> Tracks { get; init; } = [];
    public IReadOnlyList<Album> Albums { get; init; } = [];
    public IReadOnlyList<ArtistInfo> Artists { get; init; } = [];
    public IReadOnlyList<Playlist> Playlists { get; init; } = [];
}

internal sealed record Genre
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
}

// The chart genres, "All" (id "0") first.
internal sealed record GenresReply : Reply
{
    public IReadOnlyList<Genre> Genres { get; init; } = [];
}

internal sealed record HomeReply : Reply
{
    public IReadOnlyList<Track> TopTracks { get; init; } = [];
    public IReadOnlyList<Album> TopAlbums { get; init; } = [];
    public IReadOnlyList<Playlist> Playlists { get; init; } = [];
}

// Premium = false is Deezer Free. LoggedIn = false means the fetch failed (tier unknown).
internal sealed record Account : Reply
{
    public string UserId { get; init; } = "";
    public string Name { get; init; } = "";
    public string Offer { get; init; } = "";
    public string Picture { get; init; } = "";   // "" when the user has none
    public bool CanHq { get; init; }
    public bool CanHifi { get; init; }
    public bool Premium { get; init; }
    public bool LoggedIn { get; init; }
}

internal sealed record ArtistProfile : Reply
{
    public ArtistInfo Artist { get; init; } = new();
    public IReadOnlyList<Track> Top { get; init; } = [];
    public IReadOnlyList<Album> Albums { get; init; } = [];
    public IReadOnlyList<ArtistInfo> Related { get; init; } = [];
    // Where DZArtistAlbumsJSON continues the albums from; 0 when Albums holds them all.
    public int AlbumsNext { get; init; }
}

// One page of an artist's albums (DZArtistAlbumsJSON); Next 0 after the last.
internal sealed record AlbumsPage : Reply
{
    public IReadOnlyList<Album> Albums { get; init; } = [];
    public int Next { get; init; }
}

internal sealed record LyricLine
{
    public long TimeMs { get; init; }
    public string Text { get; init; } = "";
    // The line in the reader's language, where Deezer has it.
    public string Translated { get; init; } = "";
    // The line spelled in Latin letters when it is in another script.
    public string Latin { get; init; } = "";
}

// DZLibraryJSON: the account's favorite albums, artists or podcasts (one of them per reply).
internal sealed record LibraryReply : Reply
{
    public IReadOnlyList<Album> Albums { get; init; } = [];
    public IReadOnlyList<ArtistInfo> Artists { get; init; } = [];
    public IReadOnlyList<Podcast> Podcasts { get; init; } = [];
}

// A search history entry or a search's best result: Type is Deezer's ("Track", "Album", "Artist",
// "Playlist", "Podcast", "PodcastEpisode", "Livestream").
internal sealed record SearchItem : Reply
{
    public string Type { get; init; } = "";
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Picture { get; init; } = "";

    // The entry as a track, and as a collection when it is an album, playlist or podcast (else null).
    public Track AsTrack() => new() { Id = Id, Name = Title, ArtistLine = Subtitle, ArtworkUrl = Picture };

    public Collection? AsCollection() => Type switch
    {
        "Album" => new Collection(CollectionKind.Album, Id, Title, Subtitle, Picture),
        "Playlist" => new Collection(CollectionKind.Playlist, Id, Title, Subtitle, Picture) { OwnerId = App.Library.OwnerOf(Id) },
        "Podcast" => new Collection(CollectionKind.Podcast, Id, Title, "", Picture),
        _ => null,
    };
}

// DZCoverWash: a cover's dominant color and how much of it may lie over a surface.
internal sealed record Wash
{
    public string Color { get; init; } = "";
    public double Alpha { get; init; }
}

// DZSearchQueriesJSON: a query searched on this device.
internal sealed record SearchQuery
{
    public string Q { get; init; } = "";
}

// DZPinnedJSON: what the account pinned to Home, in its order.
internal sealed record PinnedReply : Reply
{
    public IReadOnlyList<SearchItem> Items { get; init; } = [];
}

internal sealed record ExplicitContent : Reply
{
    public string Level { get; init; } = "";
    public IReadOnlyList<string> Available { get; init; } = [];
    public bool CanEdit { get; init; }
}

internal sealed record FlowMood
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
}

// DZWebFrameJSON: the frame page for one of Deezer's web pages, and where to serve it.
internal sealed record WebFrame
{
    public string Page { get; init; } = "";
    public string At { get; init; } = "";
}

// DZRecapYearJSON / DZRecapMonthJSON: My Deezer Year's slides, a month's sections (engine.Slide).
internal sealed record Slide
{
    public string Layout { get; init; } = "";
    public bool Chapter { get; init; }
    public string Heading { get; init; } = "";
    public string Surtitle { get; init; } = "";
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Caption { get; init; } = "";
    public IReadOnlyList<string> Lines { get; init; } = [];
    public string Picture { get; init; } = "";
    public bool Round { get; init; }
    public IReadOnlyList<string> Pictures { get; init; } = [];
    public IReadOnlyList<SlideRow> Rows { get; init; } = [];
    public IReadOnlyList<string> Chips { get; init; } = [];
    public IReadOnlyList<string> Months { get; init; } = [];
    public IReadOnlyList<int> Days { get; init; } = [];
    public string Sound { get; init; } = "";
    public SlideShare? Share { get; init; }
    public SlideOpen? Open { get; init; }
    public IReadOnlyList<Track> Tracks { get; init; } = [];
}

internal sealed record SlideRow
{
    public int Rank { get; init; }
    public string Picture { get; init; } = "";
    public bool Round { get; init; }
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Value { get; init; } = "";
    public IReadOnlyList<string> Items { get; init; } = [];
    public int Place { get; init; }
    public int Of { get; init; }
    public double Fraction { get; init; }
    public string Kind { get; init; } = "";
    public string Id { get; init; } = "";
    public Track? Track { get; init; }
}

internal sealed record SlideShare
{
    public string Message { get; init; } = "";
    public string Link { get; init; } = "";
}

internal sealed record SlideOpen
{
    public string Label { get; init; } = "";
    public string Link { get; init; } = "";
    public string Kind { get; init; } = "";
    public string Id { get; init; } = "";
}

// DZChannelJSON: one of Deezer's channels (engine.Channel): sections of items by kind.
internal sealed record ChannelItem
{
    public string Kind { get; init; } = "";
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Picture { get; init; } = "";
    public bool Round { get; init; }
    public string Color { get; init; } = "";
    public string Link { get; init; } = "";
}

internal sealed record ChannelSection
{
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Layout { get; init; } = "";
    public string More { get; init; } = "";
    public IReadOnlyList<ChannelItem> Items { get; init; } = [];
}

internal sealed record Channel : Reply
{
    public string Page { get; init; } = "";
    public string Title { get; init; } = "";
    public string Background { get; init; } = "";
    public string Picture { get; init; } = "";
    public IReadOnlyList<ChannelSection> Sections { get; init; } = [];
}

internal sealed record RecapDeck : Reply
{
    public int Year { get; init; }
    public IReadOnlyList<Slide> Slides { get; init; } = [];
    public string Web { get; init; } = "";
}

internal sealed record MonthPage : Reply
{
    public int Year { get; init; }
    public int Month { get; init; }
    public IReadOnlyList<Slide> Sections { get; init; } = [];
    public string Web { get; init; } = "";
}
// A month of My Deezer Month: Available once Deezer unlocked it, Seen once opened.
internal sealed record MonthRecap
{
    public int Year { get; init; }
    public int Month { get; init; }
    public bool Available { get; init; }
    public bool Seen { get; init; }
    public string Message { get; init; } = "";
    public string Picture { get; init; } = "";
}

// An entry of the notification center, worded by Deezer; Kind/ItemId name what it opens.
internal sealed record InboxItem
{
    public string Title { get; init; } = "";
    public string Subtitle { get; init; } = "";
    public string Footer { get; init; } = "";
    public string Picture { get; init; } = "";
    public string Kind { get; init; } = "";
    public string ItemId { get; init; } = "";
    public bool Read { get; init; }
}

internal sealed record Inbox : Reply
{
    public IReadOnlyList<InboxItem> Items { get; init; } = [];
    public int Unseen { get; init; }
}

internal sealed record Concert
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string Date { get; init; } = "";
    public string Venue { get; init; } = "";
    public string City { get; init; } = "";
    public string Country { get; init; } = "";
    // Venue, city and country as one line (the engine's).
    public string Where { get; init; } = "";
}

internal sealed record ArtistAbout : Reply
{
    public string Bio { get; init; } = "";
    public IReadOnlyList<Concert> Concerts { get; init; } = [];
}

// A genre a Flow may draw from, with three of its artists.
internal sealed record FlowCluster
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public IReadOnlyList<string> Artists { get; init; } = [];
    public bool On { get; init; }
}

// A Music Together group: Ready once Deezer made its mix; Playlist the group playlist; Link a friend joins by.
internal sealed record Group : Reply
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public bool Ready { get; init; }
    public IReadOnlyList<string> Members { get; init; } = [];
    public string Playlist { get; init; } = "";
    public string Link { get; init; } = "";
}

internal sealed record PlaylistDetails : Reply
{
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    public string Description { get; init; } = "";
    public bool IsPrivate { get; init; }
    public bool IsCollaborative { get; init; }
    public string OwnerId { get; init; } = "";
}

internal sealed record Lyrics : Reply
{
    public string Plain { get; init; } = "";
    public IReadOnlyList<LyricLine> Synced { get; init; } = [];
    public bool IsSynced { get; init; }
    public string Source { get; init; } = ""; // "deezer" or "lrclib"
    // Each line of Plain spelled in Latin letters ("" for one in them already); empty when none is.
    public IReadOnlyList<string> PlainLatin { get; init; } = [];
}

// A radio station (DZRadioJSON, DZSearchStationsJSON): Playable is false for one Purple Disc
// cannot decode (AAC only) or Deezer marks unavailable.
internal sealed record Station
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public string Country { get; init; } = "";
    public string Picture { get; init; } = "";
    public bool Playable { get; init; }

    public Track AsTrack() => new() { Id = Id, Name = Name, Station = Name, ArtworkUrl = Picture, IsLive = true, Unavailable = !Playable };
}

internal sealed record StationSection
{
    public string Title { get; init; } = "";
    public IReadOnlyList<Station> Stations { get; init; } = [];
}

// DZFormatDetailsJSON: what the format chip's panel shows.
internal sealed record FormatDetails
{
    public string Label { get; init; } = "";
    public string Detail { get; init; } = "";
    public string Setting { get; init; } = "";
    public bool Preview { get; init; }
    // "exclusive" or "shared" while exclusive mode is on.
    public string Output { get; init; } = "";
}

// DZRadioJSON: the favorite stations (kept on this device), then Deezer's rows for the account's country.
internal sealed record RadioReply : Reply
{
    public IReadOnlyList<Station> Favorites { get; init; } = [];
    public IReadOnlyList<StationSection> Sections { get; init; } = [];
}

internal sealed record PodcastsReply : Reply
{
    public IReadOnlyList<Podcast> Podcasts { get; init; } = [];
}

internal sealed record EpisodesReply : Reply
{
    public IReadOnlyList<Episode> Episodes { get; init; } = [];
}

internal sealed record AudioDevice
{
    public string Id { get; init; } = "";
    public string Name { get; init; } = "";
    public bool IsDefault { get; init; }
}

internal sealed record DevicesReply : Reply
{
    public IReadOnlyList<AudioDevice> Devices { get; init; } = [];
}

internal sealed record ConnectDevice
{
    public string Name { get; init; } = "";
    public string Addr { get; init; } = "";
    public string Client { get; init; } = "";
    public string Version { get; init; } = "";
}

// One DZHistoryRecentJSON row; its Kind ("track", "episode", "live" a station) becomes the Track's,
// which DZPlayItem and the engine's rules take.
internal sealed record HistoryEntry
{
    public string TrackId { get; init; } = "";
    public string Title { get; init; } = "";
    public string Artist { get; init; } = "";
    public string Album { get; init; } = "";
    public string Kind { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public long DurationMs { get; init; }

    public Track ToTrack() => new()
    {
        Id = TrackId,
        Name = Title,
        ArtistLine = Artist,
        AlbumName = Album,
        ArtworkUrl = ArtworkUrl,
        DurationMs = DurationMs,
        IsEpisode = Kind == "episode",
        // A station replays under its name.
        IsLive = Kind == "live",
        Station = Kind == "live" ? Title : "",
    };
}

internal sealed record TrackStat
{
    public string TrackId { get; init; } = "";
    public string Title { get; init; } = "";
    public string Artist { get; init; } = "";
    public string Album { get; init; } = "";
    public string AlbumId { get; init; } = "";
    public int Plays { get; init; }
    public string ArtworkUrl { get; init; } = "";
    public long DurationMs { get; init; }
}

internal sealed record ArtistStat
{
    public string Artist { get; init; } = "";
    public int Plays { get; init; }
    public string PictureUrl { get; init; } = "";
}

internal sealed record AlbumStat
{
    public string Album { get; init; } = "";
    public string AlbumId { get; init; } = "";
    public string Artist { get; init; } = "";
    public string ArtworkUrl { get; init; } = "";
    public int Plays { get; init; }
}

// The listening stats over a period (DZStatsJSON): weekdays Monday first, hours 0 to 23, both
// counting song plays.
internal sealed record Stats : Reply
{
    public long Seconds { get; init; }
    public IReadOnlyList<TrackStat> Tracks { get; init; } = [];
    public IReadOnlyList<ArtistStat> Artists { get; init; } = [];
    public IReadOnlyList<AlbumStat> Albums { get; init; } = [];
    public IReadOnlyList<int> Weekdays { get; init; } = [];
    public IReadOnlyList<int> Hours { get; init; } = [];
}

// ListenBrainz's settings row: Name the connected account ("" none); Error the service's last
// refusal, in its own words; Lastfm the Deezer page where the account connects Last.fm.
internal sealed record Scrobbling
{
    public string Name { get; init; } = "";
    public string Error { get; init; } = "";
    public string Lastfm { get; init; } = "";
}


internal sealed record UpdateInfo : Reply
{
    public string Current { get; init; } = "";
    public string Latest { get; init; } = "";
    public bool HasUpdate { get; init; }
    public string Url { get; init; } = "";
    // The release's Windows installer and its SHA-256 (hex); empty when it has none.
    public string Installer { get; init; } = "";
    public string InstallerSha256 { get; init; } = "";

    // The engine compares the release with its own version; the app uses its assembly version.
    public UpdateInfo ForApp(string appVersion)
    {
        if (appVersion.Length == 0) return this;
        var latest = ParseRelease(Latest);
        var current = ParseRelease(appVersion);
        if (latest == null || current == null) return this with { Current = appVersion };
        // A pre-release ("4.1.0-beta") comes before its own final release.
        bool pre = appVersion.Contains('-');
        return this with { Current = appVersion, HasUpdate = latest > current || latest == current && pre };
    }

    private static Version? ParseRelease(string tag)
    {
        string s = tag.Trim().TrimStart('v', 'V');
        int dash = s.IndexOfAny(['-', '+']);
        if (dash >= 0) s = s[..dash];
        return Version.TryParse(s, out var v) ? v : null;
    }
}

// The engine persists EQ in eq.json. Preset is "custom" after a hand edit; gains are -12..+12 dB.
internal sealed record EQState : Reply
{
    public bool Enabled { get; init; }
    public bool Mono { get; init; }
    public double PreampDb { get; init; }
    public IReadOnlyList<double> GainsDb { get; init; } = new double[10];
    public string Preset { get; init; } = "flat";
    public IReadOnlyList<double> Bands { get; init; } = [];
    public IReadOnlyList<string> Presets { get; init; } = [];
}

internal sealed record QueueReply : Reply
{
    public long Version { get; init; } = -1;
    public int Index { get; init; } = -1;
    public IReadOnlyList<Track> Tracks { get; init; } = [];
    // While shuffle is on: the play order from the current row (indexes into Tracks).
    public IReadOnlyList<int>? Order { get; init; }
}

internal sealed record CreatedReply : Reply
{
    public string Id { get; init; } = "";
}

// DZDownloadJobsJSON: a download to the folder. State: queued, running, done, failed or canceled;
// Done of Total tracks handled.
internal sealed record DownloadJobInfo
{
    public long Id { get; init; }
    public string Kind { get; init; } = "";
    public string Title { get; init; } = "";
    public string State { get; init; } = "";
    public int Done { get; init; }
    public int Total { get; init; }
    public int Saved { get; init; }
    public int Failed { get; init; }
    public string Error { get; init; } = "";
    public string Dir { get; init; } = "";
    public string Path { get; init; } = "";
    public bool Active => State is "queued" or "running";
}

// A collection kept for offline use ("track" pins show as their own collection of one).
internal sealed record OfflineCollection
{
    public string Kind { get; init; } = "";
    public string Id { get; init; } = "";
    public string Title { get; init; } = "";
    // A local file once the cover is stored, else its CDN URL.
    public string Cover { get; init; } = "";
    public int TrackCount { get; init; }
    // Tracks whose body is stored, and their size.
    public int Fetched { get; init; }
    public long Bytes { get; init; }
}

internal sealed record OfflineCollectionsReply : Reply
{
    public IReadOnlyList<OfflineCollection> Collections { get; init; } = [];
}

// One pin being fetched; Error is why it stopped (a full disk, for one).
internal sealed record OfflineJob
{
    public string Kind { get; init; } = "";
    public string Id { get; init; } = "";
    public int Done { get; init; }
    public int Total { get; init; }
    public int Failed { get; init; }
    public string Error { get; init; } = "";
}

internal sealed record OfflineProgress : Reply
{
    public bool Active { get; init; }
    public IReadOnlyList<OfflineJob> Jobs { get; init; } = [];
}

internal sealed record OfflineIdsReply : Reply
{
    public IReadOnlyList<string> Ids { get; init; } = [];
}

internal sealed record ControlConfig : Reply
{
    public bool Enabled { get; init; }
    public string Addr { get; init; } = "";
    public string Token { get; init; } = "";
    public bool Lan { get; init; }
}

internal sealed record WebRemoteInfo : Reply
{
    public bool Enabled { get; init; }
    public string Code { get; init; } = "";
    public string Url { get; init; } = "";
}

// DZTakeOverJSON: the queue another Purple Disc of the account on the network plays, from where
// it stands; no tracks when none plays the track asked about.
internal sealed record TakeOver
{
    public List<Track> Tracks { get; init; } = [];
    public int Index { get; init; }
    public long PositionMs { get; init; }
    public bool Shuffle { get; init; }
    public string Repeat { get; init; } = "";
}

// DZProfilesJSON: a member of the Family plan. Picture is "" when the member has none.
internal sealed record FamilyProfile
{
    public string UserId { get; init; } = "";
    public string Name { get; init; } = "";
    public string Picture { get; init; } = "";
    public bool IsKid { get; init; }
    public bool Current { get; init; }
}

// DZElsewhereJSON: what another session of the account plays. Deezer announces no pause, so it
// counts as playing there until UntilMs (Unix ms). Track is null when that session went on to a
// track it did not name.
internal sealed record Elsewhere
{
    public Track? Track { get; init; }
    public long UntilMs { get; init; }

    public bool PlayingAt(long unixMs) => unixMs < UntilMs;
}

[JsonSourceGenerationOptions(PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase)]
[JsonSerializable(typeof(Reply))]
[JsonSerializable(typeof(LastErrorReply))]
[JsonSerializable(typeof(MediaCacheStats))]
[JsonSerializable(typeof(Track))]
[JsonSerializable(typeof(RecapDeck))]
[JsonSerializable(typeof(Channel))]
[JsonSerializable(typeof(MonthPage))]
[JsonSerializable(typeof(TracksReply))]
[JsonSerializable(typeof(PlaylistsReply))]
[JsonSerializable(typeof(CatalogReply))]
[JsonSerializable(typeof(GenresReply))]
[JsonSerializable(typeof(HomeReply))]
[JsonSerializable(typeof(Account))]
[JsonSerializable(typeof(ArtistProfile))]
[JsonSerializable(typeof(AlbumsPage))]
[JsonSerializable(typeof(TrackInfo))]
[JsonSerializable(typeof(Lyrics))]
[JsonSerializable(typeof(PodcastsReply))]
[JsonSerializable(typeof(RadioReply))]
[JsonSerializable(typeof(FormatDetails))]
[JsonSerializable(typeof(Station[]))]
[JsonSerializable(typeof(EpisodesReply))]
[JsonSerializable(typeof(DevicesReply))]
[JsonSerializable(typeof(ConnectDevice[]))]
[JsonSerializable(typeof(HistoryEntry[]))]
[JsonSerializable(typeof(string[]))]
[JsonSerializable(typeof(int[]))]
[JsonSerializable(typeof(Stats))]
[JsonSerializable(typeof(ArtistStat[]))]
[JsonSerializable(typeof(Scrobbling))]
[JsonSerializable(typeof(UpdateInfo))]
[JsonSerializable(typeof(EQState))]
[JsonSerializable(typeof(QueueReply))]
[JsonSerializable(typeof(CreatedReply))]
[JsonSerializable(typeof(DownloadJobInfo[]))]
[JsonSerializable(typeof(OfflineCollectionsReply))]
[JsonSerializable(typeof(OfflineProgress))]
[JsonSerializable(typeof(OfflineIdsReply))]
[JsonSerializable(typeof(ControlConfig))]
[JsonSerializable(typeof(WebRemoteInfo))]
[JsonSerializable(typeof(Settings))]
[JsonSerializable(typeof(LibraryReply))]
[JsonSerializable(typeof(PinnedReply))]
[JsonSerializable(typeof(SearchItem))]
[JsonSerializable(typeof(SearchItem[]))]
[JsonSerializable(typeof(SearchQuery[]))]
[JsonSerializable(typeof(Wash))]
[JsonSerializable(typeof(ExplicitContent))]
[JsonSerializable(typeof(FlowMood[]))]
[JsonSerializable(typeof(WebFrame))]
[JsonSerializable(typeof(MonthRecap[]))]
[JsonSerializable(typeof(Inbox))]
[JsonSerializable(typeof(ArtistAbout))]
[JsonSerializable(typeof(FlowCluster[]))]
[JsonSerializable(typeof(Group))]
[JsonSerializable(typeof(Group[]))]
[JsonSerializable(typeof(Dictionary<string, bool>))]
[JsonSerializable(typeof(PlaylistDetails))]
[JsonSerializable(typeof(IReadOnlyList<string>))]
[JsonSerializable(typeof(Dictionary<string, EpisodeBookmark>))]
[JsonSerializable(typeof(Elsewhere))]
[JsonSerializable(typeof(FamilyProfile[]))]
[JsonSerializable(typeof(TakeOver))]
internal sealed partial class WireJson : JsonSerializerContext;

internal static class Dto
{
    // UTF-8 JSON as the engine wrote it. An empty or unreadable payload reads as an empty reply.
    public static T Read<T>(ReadOnlySpan<byte> json, JsonTypeInfo<T> type) where T : new()
    {
        if (json.Length == 0) return new T();
        try { return JsonSerializer.Deserialize(json, type) ?? new T(); }
        catch (JsonException ex)
        {
            AppLog.Write($"bad {typeof(T).Name} payload: {ex.Message}");
            return new T();
        }
    }

    // Bare-array exports answer an {"error"} object instead of the array on failure.
    public static (T[] Items, string Error) ReadArray<T>(ReadOnlySpan<byte> json, JsonTypeInfo<T[]> type)
    {
        var start = json.TrimStart(" \t\r\n"u8);
        if (start.Length == 0) return ([], "");
        if (start[0] == (byte)'{') return ([], Read(start, WireJson.Default.Reply).Error);
        try { return (JsonSerializer.Deserialize(start, type) ?? [], ""); }
        catch (JsonException ex)
        {
            AppLog.Write($"bad {typeof(T).Name} list: {ex.Message}");
            return ([], ex.Message);
        }
    }
}

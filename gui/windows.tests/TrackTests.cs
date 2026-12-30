using System.Text.Json;
using Xunit;

namespace PurpleDisc.Tests;

public class TrackTests
{
    private static readonly JsonSerializerOptions Wire = new() { PropertyNamingPolicy = JsonNamingPolicy.CamelCase };

    // The kind on the wire sets what a row is, and goes back out the same.
    [Theory]
    [InlineData("live", false, true)]
    [InlineData("episode", true, false)]
    [InlineData("track", false, false)]
    public void KindRoundTrips(string kind, bool episode, bool live)
    {
        var t = JsonSerializer.Deserialize<Track>($$"""{"id":"1","kind":"{{kind}}"}""", Wire)!;
        Assert.Equal(episode, t.IsEpisode);
        Assert.Equal(live, t.IsLive);
        Assert.Contains($"\"kind\":\"{kind}\"", JsonSerializer.Serialize(t, Wire));
    }

    [Fact]
    public void UnavailableAndContextAreRead()
    {
        var t = JsonSerializer.Deserialize<Track>("""{"id":"2","unavailable":true,"ctxType":"album_page","ctxId":"9","addedAt":5}""", Wire)!;
        Assert.True(t.Unavailable);
        Assert.Equal(("album_page", "9", 5L), (t.CtxType, t.CtxId, t.AddedAt));
    }

    // A queue row keeps what the track is, takes its list, and drops when it was liked or added.
    [Fact]
    public void WithContextKeepsTheTrackAndDropsAddedAt()
    {
        var t = new Track { Id = "3", Name = "Song", Unavailable = true, IsEpisode = true, AddedAt = 7, SongId = "s" };
        var row = t.WithContext("playlist_page", "42");
        Assert.Equal(("3", "Song", true, true, "s"), (row.Id, row.Name, row.Unavailable, row.IsEpisode, row.SongId));
        Assert.Equal(("playlist_page", "42", 0L), (row.CtxType, row.CtxId, row.AddedAt));
        Assert.DoesNotContain("addedAt", JsonSerializer.Serialize(row, Wire));
    }
}

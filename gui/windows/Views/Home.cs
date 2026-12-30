// Home: a greeting, Flow's moods, what the account pinned to Home, what was played recently on this PC, the
// user's playlists, the top tracks and the top albums.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using CommunityToolkit.WinUI.Controls;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class HomeView : View
{
    private readonly TextBlock _greeting = Ui.Text("", TextKind.PageTitle);
    // One tap each plays that Flow (a mood or a genre); read once. They wrap onto a second line
    // rather than scroll: a scroll bar would lie over them.
    private readonly WrapPanel _moods = new() { HorizontalSpacing = Space.S, VerticalSpacing = Space.S };
    private readonly Border _moodsRow;
    private bool _moodsLoading;
    private readonly TileGrid<Track> _recent;
    private List<Track> _recentTracks = new();
    internal readonly TileGrid<Playlist> _playlists = TileGrids.Playlists(Tiles.OwnPlaylist);
    internal readonly TrackList _top = new() { Context = new("tops_track", "0") };
    // Pins open where their kind does and play from their tile: an album, playlist or podcast its
    // tracks, a song itself, an artist its radio.
    internal readonly TileGrid<SearchItem> _pinned = new(Tiles.Pinned, SearchView.OpenItem, PlayPinned, PinMenu);
    private readonly Section _pinnedSection;
    private readonly TileGrid<Album> _albums = TileGrids.Albums();
    private readonly TileGrid<Album> _releases = TileGrids.Albums();
    private readonly Section _releasesSection;
    private readonly Grid _webTiles = Discover.WebTiles();
    private FlowMood[] _flows = [];
    private readonly Section _topSection, _albumsSection;
    private readonly ScrollViewer _scroller;
    private readonly StateView _state;

    public override ScrollViewer? Scroller => _scroller;

    public HomeView()
    {
        _recent = new TileGrid<Track>(Tiles.Track, t => Player.Play(_recentTracks, _recentTracks.IndexOf(t), new("history_song", "")),
            menu: (items, t) => Menus.Track(items, t, new TrackMenu()));
        // "Show all" opens the page that holds all of them.
        var recentSection = Section.Tiles("Section_RecentlyPlayed", _recent, Count.TileRows, () => Nav.Push<RecentView>());
        var playlistsSection = Section.Tiles("Section_YourPlaylists", _playlists, Count.TileRows, () => Nav.Push<PlaylistsView>());
        _topSection = new Section("Section_TopTracks", _top.Root, () => Nav.Push<ChartsView>());
        _albumsSection = Section.Tiles("Section_TopAlbums", _albums, Count.TileRows, () => Nav.Push<ChartsView>());
        _pinnedSection = Section.Tiles("Section_Pinned", _pinned, Count.TileRows);
        _pinnedSection.Visible = false;
        _releasesSection = Section.Tiles("Section_NewReleases", _releases, Count.TileRows);
        _webTiles.Margin = new Thickness(0); // the stack spaces Home's rows; the tiles add none
        _state = new StateView(Section.Stack(_webTiles, _pinnedSection.Root, _releasesSection.Root, recentSection.Root, playlistsSection.Root, _topSection.Root, _albumsSection.Root), SkeletonShape.Page, inset: false);
        _moodsRow = new Border { Child = _moods, Margin = Pad.Header, Visibility = Visibility.Collapsed };
        _scroller = Ui.Page(Ui.PageTitle(_greeting), _moodsRow, _state.Root);
    }

    public override void Hide() => App.Offline.ModeChanged -= RenderMoods;

    // Disabled in offline mode; read when first shown out of it.
    private void RenderMoods()
    {
        foreach (var b in _moods.Children.OfType<Control>()) b.IsEnabled = !App.Offline.Mode;
        _webTiles.Visibility = Ui.Show(!App.Offline.Mode);
        LoadMoods();
    }

    private async void LoadMoods()
    {
        if (_moodsLoading || _moods.Children.Count > 0 || App.Offline.Mode) return;
        _moodsLoading = true;
        FlowMood[] moods;
        try { (moods, _) = await Task.Run(DeezerCore.FlowMoods); }
        finally { _moodsLoading = false; }
        if (_moods.Children.Count > 0) return;
        _flows = moods;
        foreach (var m in moods)
        {
            var b = Ui.Button(m.Title, () => Menus.PlayFlow(m.Id));
            b.IsEnabled = !App.Offline.Mode;
            _moods.Children.Add(b);
        }
        if (moods.Length > 0) _moods.Children.Add(Ui.IconButton(Icons.Tune, "Flow_Tune", () => Discover.Tune(_flows, "")));
        _moodsRow.Visibility = Ui.Show(moods.Length > 0);
    }

    public override async void Show(object? arg, bool isBack)
    {
        int hour = DateTime.Now.Hour;
        _greeting.Text = Loc.S(hour < Timing.MorningEndsHour ? "Greeting_Morning" : hour < Timing.AfternoonEndsHour ? "Greeting_Afternoon" : "Greeting_Evening");
        App.Offline.ModeChanged -= RenderMoods;
        App.Offline.ModeChanged += RenderMoods;
        RenderMoods();
        var ct = Ct;
        if (Library.Home is { } cached) Fill(cached);
        else _state.ShowLoading();
        var history = Task.Run(() => DeezerCore.HistoryRecent(Count.History));
        if (!App.Offline.Mode) FillReleases();
        var pinned = Library.GetAsync<PinnedReply>(Library.PinnedKey);
        var home = await Library.GetAsync<HomeReply>(Library.HomeKey);
        if (ct.IsCancellationRequested) return;
        // A failed refresh keeps what an earlier run painted.
        if (home.Error.Length > 0 && Library.Home is { } shown) home = shown;
        Fill(home);
        FillPinned(await pinned);
        _state.ShowResult(home.TopTracks.Count == 0 && home.Playlists.Count == 0, home.Error, () => Show(null, false), Icons.Home, Loc.S("Empty_Home"), home.Kind);
        var recent = await history;
        if (ct.IsCancellationRequested) return;
        FillRecent(recent);
        if (!isBack) _scroller.ChangeView(null, 0, null, disableAnimation: true);
        ContentReady();
    }

    protected override async void OnLibraryChanged(string key)
    {
        if (key == Library.HomeKey && Library.Home is { } home) KeepScroll(() => Fill(home));
        if (key != Library.PinnedKey) return;
        var ct = Ct;
        var pinned = await Library.GetAsync<PinnedReply>(Library.PinnedKey);
        if (!ct.IsCancellationRequested) KeepScroll(() => FillPinned(pinned));
    }

    // The row shows while something is pinned; a failed read keeps what it showed.
    private void FillPinned(PinnedReply pinned)
    {
        if (pinned.Error.Length > 0) return;
        _pinned.SetItems(pinned.Items);
        _pinnedSection.Visible = pinned.Items.Count > 0;
    }

    // A pin's tile has its kind's menu, which holds Unpin.
    internal static void PinMenu(IList<MenuFlyoutItemBase> items, SearchItem p)
    {
        if (p.AsCollection() is { } c) Menus.Collection(items, c);
        else if (p.Type == "Track") Menus.Track(items, p.AsTrack(), new TrackMenu());
        else if (p.Type == "Artist") Menus.Artist(items, new ArtistInfo { Id = p.Id, Name = p.Title, ArtworkUrl = p.Picture });
        else items.Add(Menus.Pin(p));
    }

    private static void PlayPinned(SearchItem p)
    {
        if (p.AsCollection() is { } c) Menus.PlayCollection(c);
        else if (p.Type == "Track") App.Player.Play(new[] { p.AsTrack() }, 0, ListenContext.None);
        else if (p.Type == "Artist") { if (!App.Offline.Mode) Menus.StartArtistRadio(p.Id, p.Title, p.Picture); }
        else SearchView.OpenItem(p);
    }

    private void Fill(HomeReply home)
    {
        _state.ShowContent();
        if (Same(home)) return;
        _playlists.SetItems(home.Playlists);
        _top.SetItems(home.TopTracks, Count.TopTracks);
        _topSection.Visible = home.TopTracks.Count > 0;
        _albums.SetItems(home.TopAlbums);
        _albumsSection.Visible = home.TopAlbums.Count > 0;
    }

    private async void FillReleases()
    {
        if (Discover.Releases is not { Error.Length: 0 }) Discover.Releases = await Task.Run(DeezerCore.NewReleases);
        if (Discover.Releases.Error.Length == 0) _releases.SetItems(Discover.Releases.Albums);
    }

    private void FillRecent(IReadOnlyList<Track> history)
    {
        var seen = new HashSet<string>();
        var tracks = new List<Track>();
        foreach (var t in Library.Enrich(history))
            if (tracks.Count < Count.RecentTiles && seen.Add(t.Id)) tracks.Add(t);
        if (tracks.Select(t => t.Id).SequenceEqual(_recentTracks.Select(t => t.Id))) return;
        _recentTracks = tracks;
        _recent.SetItems(tracks);
    }
}

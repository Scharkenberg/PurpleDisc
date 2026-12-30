// A radio station: picture, name and country, play, its favorite and menu, and the song it plays
// now as a track row (when the engine found it on Deezer: its heart, menu and pages are a track's).

using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class StationView : View
{
    private readonly Hero _hero;
    private readonly FavoriteButton _favorite = new();
    private readonly TrackList _song = new();
    private readonly Section _songSection;
    private readonly ScrollViewer _scroller;
    private readonly Backdrop _backdrop;
    private Station _station = new();

    public override FrameworkElement Root => _backdrop.Root;
    public override ScrollViewer? Scroller => _scroller;

    public static void Open(Station s)
    {
        if (s.Id.Length > 0) App.Navigator.Go<StationView>(s);
    }

    public StationView()
    {
        _hero = new Hero(ArtShape.Large, Size.HeroArt,
            Ui.Button(Loc.S("Btn_Play"), Play, Icons.Play, accent: true),
            _favorite.Root,
            Menus.MoreButton(items => Menus.Station(items, _station, new[] { _station })));
        _songSection = new Section("Tooltip_NowPlaying", _song.Root);
        _scroller = Ui.Page(Section.Stack(_hero.Root, _songSection.Root));
        _backdrop = new Backdrop(_scroller);
    }

    // The playing station pauses or resumes; another one starts.
    private void Play()
    {
        if (Player.Current is { IsLive: true } c && c.Id == _station.Id) Player.TogglePlayPause();
        else Menus.PlayStation(_station, new[] { _station });
    }

    public override bool SameArg(object? shown, object? arg) => (shown as Station)?.Id == (arg as Station)?.Id;

    public override void Hide() => Player.TrackChanged -= FillSong;

    public override void Show(object? arg, bool isBack)
    {
        _station = arg as Station ?? new();
        _favorite.Bind("livestream", _station.Id);
        _song.Context = new("livestream", _station.Id);
        _hero.Set(Loc.S("Nav_Radio"), _station.Name, _station.Country, _station.Picture);
        _backdrop.Set(_station.Picture);
        // The song follows the player while the page shows (Hide lets go), as Track does.
        Player.TrackChanged -= FillSong;
        Player.TrackChanged += FillSong;
        FillSong();
        if (!isBack) _scroller.ChangeView(null, 0, null, disableAnimation: true);
        ContentReady();
    }

    // The song this station plays now, while it is the one playing and Deezer has the track.
    private void FillSong()
    {
        var song = Player.Current is { IsLive: true } c && c.Id == _station.Id ? Player.HeartOf(c) : null;
        _song.SetItems(song == null ? System.Array.Empty<Track>() : new[] { song });
        _songSection.Visible = song != null;
    }
}

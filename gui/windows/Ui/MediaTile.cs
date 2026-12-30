// One album, playlist, artist, podcast or track tile: square art (round for
// people), title, subtitle. Albums and playlists reveal a play button on hover; anything the account
// can like has a heart over the cover's corner, shown while it is liked and on hover or focus.

using System;
using System.Linq;
using System.Numerics;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using Microsoft.UI.Input;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed record TileData(string Title, string Subtitle, string ArtUrl, bool Round = false);

internal static class Tiles
{
    public static TileData Album(Album a) => new(a.Name, a.ArtistLine, a.ArtworkUrl);
    public static TileData Artist(ArtistInfo a) => new(a.Name, Fmt.Fans(a.NbFans), a.ArtworkUrl, Round: true);
    public static TileData Playlist(Playlist p) => new(p.Name, p.Owner, p.ArtworkUrl);
    // The user's own: the owner goes without saying, the track count does not.
    public static TileData OwnPlaylist(Playlist p) => new(p.Name, Loc.Plural("Tracks", p.TrackCount), p.ArtworkUrl);
    public static TileData Podcast(Podcast p) => new(p.Name, p.EpisodeCount > 0 ? Loc.Plural("Episodes", p.EpisodeCount) : p.Description, p.ArtworkUrl);
    public static TileData Track(Track t) => new(t.Name, t.ArtistLine, t.ArtworkUrl);
    // A station: its country, or why it does not play.
    public static TileData Station(Station s) => new(s.Name, s.Playable ? s.Country : Loc.S("Radio_Unplayable"), s.Picture);
    // A Home pin: what it is, and whose, under its title.
    public static TileData Pinned(SearchItem p) => new(p.Title,
        string.Join(" · ", new[] { SearchView.KindLabel(p.Type), p.Subtitle }.Where(s => s.Length > 0)), p.Picture, Round: p.Type == "Artist");
    // How much of it is stored while that is not all of it, then the space it takes.
    public static TileData Offline(OfflineCollection o) => new(
        o.Kind switch { PurpleDisc.Offline.TrackKind => Loc.S("Offline_Songs"), "liked" => Loc.S("Smart_Collection"), _ => o.Title },
        o.Fetched < o.TrackCount ? Loc.Format("Offline_ProgressFormat", o.Fetched, o.TrackCount)
            : o.Bytes > 0 ? $"{Loc.Plural("Tracks", o.TrackCount)} · {Fmt.Bytes(o.Bytes)}" : Loc.Plural("Tracks", o.TrackCount),
        o.Cover);
}

internal sealed partial class MediaTile : Button
{
    private readonly Art _square = new(ArtShape.Large, reuse: true);
    // Made on the first round tile: most tiles never need it.
    private Art? _round;
    private readonly Grid _art = new();
    private readonly TextBlock _title = Ui.Text("", TextKind.Strong);
    private readonly TextBlock _subtitle = Ui.Text("", TextKind.SecondaryCaption);

    public object? Item { get; private set; }

    // What the heart likes: "track", "album", "artist", "playlist" or "podcast", "" for none (the
    // account's own playlists, offline groups).
    private string _favKind = "", _favId = "";
    private Button? _heart;
    private bool _reveal;

    public MediaTile(Action<MediaTile> open, Action<MediaTile>? play = null)
    {
        Style = Ui.Styles.Subtle;
        Padding = Pad.Tile;
        _art.Children.Add(_square.Root);
        if (play != null)
        {
            var button = Ui.PlayButton(Ui.Icon(Icons.Play));
            button.Margin = Pad.TileButton;
            button.IsTabStop = false;
            button.HorizontalAlignment = HorizontalAlignment.Right;
            button.VerticalAlignment = VerticalAlignment.Bottom;
            Ui.Name(button, Loc.S("Btn_Play"));
            button.Click += (_, _) => play(this);
            _art.Children.Add(button);
            Ui.Reveal(button, false);
            Ui.Fades(button, Timing.RevealMs);
            PointerEntered += (_, e) => Ui.Reveal(button, e.Pointer.PointerDeviceType != PointerDeviceType.Touch);
            PointerExited += (_, _) => Ui.Reveal(button, false);
            GotFocus += (_, _) => Ui.Reveal(button, true);
            LostFocus += (_, _) => Ui.Reveal(button, false);
        }
        Content = Ui.Stack(Space.S, _art, Ui.Stack(0, _title, _subtitle));
        // Hover and focus lift the cover on a soft shadow; the button's own hover tone stays.
        _art.Shadow = new ThemeShadow();
        _art.TranslationTransition = new Vector3Transition { Duration = TimeSpan.FromMilliseconds(Timing.SmallChangeMs) };
        PointerEntered += (_, e) => Lift(e.Pointer.PointerDeviceType != PointerDeviceType.Touch);
        PointerExited += (_, _) => Lift(false);
        GotFocus += (_, _) => Lift(true);
        LostFocus += (_, _) => Lift(false);
        Loaded += (_, _) =>
        {
            App.Library.Changed += OnLibraryChanged;
            App.Player.LikeChanged += OnLikeChanged;
            RenderHeart();
        };
        Unloaded += (_, _) =>
        {
            App.Library.Changed -= OnLibraryChanged;
            App.Player.LikeChanged -= OnLikeChanged;
        };
        Click += (_, _) =>
        {
            // An album's or playlist's cover flies into its page's header.
            if (Item is Album or Playlist) ConnectedAnimationService.GetForCurrentView().PrepareToAnimate(Hero.CoverAnimation, _art);
            open(this);
        };
    }

    private void Lift(bool up)
    {
        _art.Translation = new Vector3(0, 0, up ? Size.TileLift : 0);
        // The cover itself grows a little inside its corners.
        if (Motion.On)
        {
            var cover = _round is { } r && r.Root.Visibility == Visibility.Visible ? r.Root : _square.Root;
            cover.ScaleTransition ??= new Vector3Transition { Duration = TimeSpan.FromMilliseconds(Timing.PageMs) };
            cover.CenterPoint = new Vector3(cover.ActualSize / 2, 0);
            cover.Scale = up ? new Vector3(Moves.CoverZoom, Moves.CoverZoom, 1) : Vector3.One;
        }
        _reveal = up;
        RenderHeart();
    }

    // Only the favorites set moves a tile's heart (every change to it, toggles included, says
    // FavoritesKey); a track's like comes as LikeChanged.
    private void OnLibraryChanged(string key)
    {
        if (key == Library.FavoritesKey) RenderHeart();
    }

    // "" is every like at once (after a sign-in).
    private void OnLikeChanged(string id)
    {
        if (id == _favId || id.Length == 0) RenderHeart();
    }

    // The heart as last drawn: (liked, shown, offline); a pointer move that changes none of it
    // restyles nothing.
    private (bool, bool, bool)? _heartDrawn;

    private bool? Liked => _favKind == "track" ? App.Player.IsLiked(_favId) : App.Library.IsFavorite(_favKind, _favId);

    private void RenderHeart()
    {
        bool liked = _favKind.Length > 0 && Liked == true;
        if (_heart == null && !(liked || (_reveal && _favKind.Length > 0))) return;
        var drawn = (liked, _favKind.Length > 0 && (liked || _reveal), App.Offline.Mode);
        if (_heart != null && _heartDrawn == drawn) return;
        _heartDrawn = drawn;
        if (_heart == null)
        {
            _heart = Ui.LikeButton(Size.RowButton, ToggleHeart);
            _heart.CornerRadius = new CornerRadius(Size.RowButton / 2);
            _heart.IsTabStop = false;
            _heart.Margin = Pad.TileButton;
            _heart.HorizontalAlignment = HorizontalAlignment.Right;
            _heart.VerticalAlignment = VerticalAlignment.Top;
            Ui.Fades(_heart, Timing.RevealMs);
            _art.Children.Add(_heart);
        }
        Ui.ShowLiked(_heart, liked);
        ((FontIcon)_heart.Content).Style = Ui.Styles.Get("ScrimIcon16");
        _heart.Style = Ui.Styles.Get(liked ? "TileHeartLikedButton" : "TileHeartButton");
        _heart.IsEnabled = !App.Offline.Mode;
        Ui.Reveal(_heart, _favKind.Length > 0 && (liked || _reveal));
    }

    // The heart turns by the app's one favorites set; before it is read the heart does nothing.
    private async void ToggleHeart()
    {
        string kind = _favKind, id = _favId;
        if (kind == "track")
        {
            var t = Item as Track ?? (Item as SearchItem)?.AsTrack();
            if (t != null) App.Player.Like(t, !App.Player.IsLiked(id));
            return;
        }
        if (App.Library.IsFavorite(kind, id) is not { } on) return;
        if (!await App.Library.SetFavoriteAsync(kind, id, !on)) Toast.Error(Loc.S("Like_FailTitle"), Loc.S("Like_FailBody"));
        if (kind == _favKind && id == _favId) RenderHeart();
    }

    private static (string Kind, string Id) FavoriteOf(object item) => item switch
    {
        Track t when !t.IsEpisode && t.Id.Length > 0 => ("track", t.Id),
        Album a => ("album", a.Id),
        Playlist p when !App.Library.IsOwn(p.OwnerId) => ("playlist", p.Id),
        ArtistInfo a => ("artist", a.Id),
        Podcast p => ("podcast", p.Id),
        SearchItem { Type: "Track" or "Album" or "Artist" or "Podcast" } s => (s.Type.ToLowerInvariant(), s.Id),
        SearchItem { Type: "Playlist" } s when !App.Library.IsOwn(App.Library.OwnerOf(s.Id)) => ("playlist", s.Id),
        _ => ("", ""),
    };

    public void Bind(object item, TileData d)
    {
        Item = item;
        (_favKind, _favId) = FavoriteOf(item);
        RenderHeart();
        if (d.Round && _round == null)
        {
            _round = new Art(ArtShape.Circle, reuse: true);
            // Under the play button, if there is one.
            _art.Children.Insert(1, _round.Root);
        }
        _square.Root.Visibility = Ui.Show(!d.Round);
        if (_round != null) _round.Root.Visibility = Ui.Show(d.Round);
        // The hidden shape lets its picture go.
        _square.Set(d.Round ? "" : d.ArtUrl);
        _round?.Set(d.Round ? d.ArtUrl : "", d.Round ? d.Title : "");
        Ui.SetText(_title, d.Title);
        Ui.SetText(_subtitle, d.Subtitle);
        _subtitle.Visibility = Ui.Show(d.Subtitle.Length > 0);
        AutomationProperties.SetName(this, d.Subtitle.Length == 0 ? d.Title : d.Title + ", " + d.Subtitle);
    }
}

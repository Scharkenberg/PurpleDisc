// What Deezer's app offers beside the catalog: My Deezer Month, the notification center, Music
// Together, and the parts other pages take in (new releases, the web features' tiles, an album's
// other versions, an artist's biography and concerts, Flow's tuner, Report a problem).

using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Controls.Primitives;
using Microsoft.UI.Xaml.Media;

namespace PurpleDisc;

internal static class Discover
{
    // Read once a session (and again after what changes them): the center, the new releases and
    // each album's versions; another account starts afresh.
    internal static Inbox? Inbox;
    internal static LibraryReply? Releases;
    private static readonly Dictionary<string, LibraryReply> s_versions = [];

    static Discover() => App.Session.AccountChanged += () => { Inbox = null; Releases = null; s_versions.Clear(); };

    // A month's name in the reader's language, standalone ("November").
    public static string MonthName(int month) => Loc.Culture.DateTimeFormat.GetMonthName(month);

    // A Deezer item an entry names opens in the app, with the title and picture the entry has, so
    // its page shows them at once (the page fills in what is missing when its reply comes).
    public static bool Opens(string kind, string id) => id.Length > 0 && kind is "album" or "artist" or "playlist" or "podcast" or "track";

    public static void OpenItem(string kind, string id, string title = "", string picture = "")
    {
        string type = kind switch { "album" => "Album", "artist" => "Artist", "playlist" => "Playlist", "podcast" => "Podcast", "track" => "Track", _ => "" };
        if (type.Length > 0) SearchView.OpenItem(new SearchItem { Type = type, Id = id, Title = title, Picture = picture });
    }

    // A row: a picture (round for a person), a title, an overline above and a line under it. A row
    // without a picture shows its kind's icon (glyph), muted; the skeleton is for loading only.
    public static Grid Row(string picture, string title, string over, string under, bool round = false, UIElement? trailing = null, string glyph = "")
    {
        FrameworkElement art;
        if (picture.Length > 0)
        {
            // The rows' art, with its placeholder and the pictures kept for reuse.
            var a = new Art(round ? ArtShape.Circle : ArtShape.Small, Size.RowArt, reuse: true);
            a.Set(picture, round ? title : "");
            art = a.Root;
        }
        else art = new Border { Width = Size.RowArt, Height = Size.RowArt, Child = glyph.Length > 0 ? Ui.Icon(glyph, IconSize.Large) : null };
        if (trailing is FrameworkElement t) t.VerticalAlignment = VerticalAlignment.Center;
        // One-line labels scroll when cut (Ui.Text), so no tooltip is added.
        var text = Ui.Stack(0,
            over.Length > 0 ? Ui.Text(over, TextKind.SecondaryCaption) : null,
            Ui.Text(title, TextKind.Strong),
            under.Length > 0 ? Ui.Text(under, TextKind.SecondaryBody) : null);
        text.VerticalAlignment = VerticalAlignment.Center;
        return Ui.Grid("auto * auto", Space.M, art, text, trailing);
    }

    // A clickable card holding a row, with the glass rim (CardBorder); name is what a screen reader
    // says for it (its title and line).
    public static Button Card(UIElement content, Action onClick, string name)
    {
        var b = new Button { Content = content, Style = Ui.Styles.Get("GlassCardButton"), HorizontalAlignment = HorizontalAlignment.Stretch, HorizontalContentAlignment = HorizontalAlignment.Stretch };
        Ui.Name(b, name);
        b.Click += (_, _) => onClick();
        return b;
    }

    // A banner card: an accent icon, a title and its line, Open, and Close when `closed` is given
    // (it hides the card, then runs `closed`).
    public static Border Banner(string glyph, string title, string line, Action open, Action? closed)
    {
        var text = Ui.Stack(0, Ui.Text(title, TextKind.Strong), Ui.Text(line, TextKind.SecondaryBody, wrap: true));
        text.VerticalAlignment = VerticalAlignment.Center;
        var card = new Border { Style = Ui.Styles.Card };
        var close = closed == null ? null : Ui.IconButton(Icons.Remove, "Btn_Close", () =>
        {
            card.Visibility = Visibility.Collapsed;
            closed();
        });
        card.Child = Ui.Grid("auto * auto auto", Space.M, Ui.Icon(glyph, IconSize.Large, accent: true), text, Ui.Button(Loc.S("Recap_Open"), open), close);
        return card;
    }

    // Home's tiles for Deezer's web features: the music quizzes and Playlist with AI.
    public static Grid WebTiles()
    {
        Button Tile(string glyph, string titleKey, string textKey, string kind) => Card(
            Ui.Grid("auto *", Space.M, Ui.Icon(glyph, IconSize.Large, accent: true),
                Ui.Stack(0, Ui.Text(Loc.S(titleKey), TextKind.Strong), Ui.Text(Loc.S(textKey), TextKind.SecondaryBody))),
            () => WebPageView.Open(kind, ""), Loc.S(titleKey) + ", " + Loc.S(textKey));
        var g = Ui.Grid("* *", Space.M, Tile(Icons.Quiz, "Quiz_Title", "Quiz_Text", "quiz"), Tile(Icons.Sparkle, "AiPlaylist_Title", "AiPlaylist_Text", "aiplaylist"));
        g.Margin = Pad.Header;
        return g;
    }

    // An album page's other versions, under its tracks; hidden while there are none.
    public static async Task<FrameworkElement?> AlbumVersions(string albumId)
    {
        if (!s_versions.TryGetValue(albumId, out var reply))
        {
            reply = await Task.Run(() => DeezerCore.AlbumVersions(albumId));
            if (reply.Error.Length == 0) s_versions[albumId] = reply;
        }
        if (reply.Albums.Count == 0) return null;
        // A section per album page: a kept page may still hold the one it was given.
        var grid = TileGrids.Albums();
        grid.SetItems(reply.Albums);
        return Section.Tiles("Section_AlbumVersions", grid, Count.TileRows).Root;
    }

    // An artist page's next concerts (Deezer's page, with tickets, on a click) and biography.
    public static async Task<FrameworkElement?> ArtistAbout(string artistId)
    {
        var a = await Task.Run(() => DeezerCore.ArtistAbout(artistId));
        if (a.Error.Length > 0 || (a.Bio.Length == 0 && a.Concerts.Count == 0)) return null;
        var blocks = new List<UIElement>();
        if (a.Concerts.Count > 0)
        {
            var rows = Ui.Stack(Space.S);
            foreach (var c in a.Concerts)
            {
                string when = DateTimeOffset.TryParse(c.Date, CultureInfo.InvariantCulture, DateTimeStyles.None, out var d) ? d.LocalDateTime.ToString("D", Loc.Culture) : c.Date;
                string where = c.Where;
                rows.Children.Add(Card(Ui.Grid("auto *", Space.M, Ui.Icon(Icons.Event, IconSize.Large, accent: true),
                    Ui.Stack(0, Ui.Text(when, TextKind.SecondaryCaption), Ui.Text(c.Name, TextKind.Strong), Ui.Text(where, TextKind.SecondaryBody))),
                    () => _ = Windows.System.Launcher.LaunchUriAsync(new Uri("https://www.deezer.com/concert/" + c.Id)), when + ", " + c.Name + ", " + where));
            }
            blocks.Add(new Section("Section_Concerts", rows).Root);
        }
        if (a.Bio.Length > 0)
        {
            // Plain text from the engine; a few lines until clicked.
            var bio = Ui.Text(a.Bio, TextKind.Body, wrap: true);
            bio.MaxLines = Count.BioLines;
            bio.TextTrimming = TextTrimming.CharacterEllipsis;
            // "Show all" only while the text is cut.
            var more = Ui.Link(Loc.S("Action_ShowAll"), () => { });
            more.Visibility = Visibility.Collapsed;
            more.Click += (_, _) => { bio.MaxLines = 0; more.Visibility = Visibility.Collapsed; };
            bio.IsTextTrimmedChanged += (_, _) => { if (bio.MaxLines > 0) more.Visibility = Ui.Show(bio.IsTextTrimmed); };
            blocks.Add(new Section("Section_Biography", Ui.Stack(Space.S, bio, more)).Root);
        }
        return Section.Stack(blocks.ToArray());
    }

    // Flow's tuner: one Flow's genres on or off, saved to the account; Reset gives Deezer's back.
    public static async void Tune(IReadOnlyList<FlowMood> flows, string start)
    {
        if (flows.Count == 0) return;
        var pick = Ui.Combo(flows.Select(f => f.Title).ToArray(), Math.Max(0, flows.ToList().FindIndex(f => f.Id == start)), _ => { });
        Ui.Name(pick, Loc.S("Flow_Tune"));
        var genres = new ItemsRepeater { Layout = new UniformGridLayout { MinItemWidth = Size.TuneChip, MinColumnSpacing = Space.S, MinRowSpacing = Space.S, ItemsStretch = UniformGridLayoutItemsStretch.Fill } };
        var hint = Ui.Text("", TextKind.SecondaryBody, wrap: true);
        // Each Flow's pending toggles, kept while another Flow is shown and saved together.
        var pending = new Dictionary<string, Dictionary<string, bool>>();
        string flow = "";
        async void Load()
        {
            string asked = flow = flows[pick.SelectedIndex].Id;
            hint.Text = Loc.Format("Flow_TuneTextFormat", flows[pick.SelectedIndex].Title);
            if (!pending.TryGetValue(asked, out var changed)) pending[asked] = changed = new();
            var (clusters, _) = await Task.Run(() => DeezerCore.FlowTuning(asked));
            if (asked != flow) return; // another Flow was picked meanwhile: its reply wins
            genres.ItemsSource = clusters.Select(c =>
            {
                var t = new ToggleButton { Content = c.Title, IsChecked = changed.TryGetValue(c.Id, out var on) ? on : c.On, HorizontalAlignment = HorizontalAlignment.Stretch };
                ToolTipService.SetToolTip(t, string.Join(", ", c.Artists));
                t.Click += (_, _) => changed[c.Id] = t.IsChecked == true;
                return t;
            }).ToList();
        }
        pick.SelectionChanged += (_, _) => Load();
        Load();
        var reset = Ui.Button(Loc.S("Btn_Reset"), async () => { string f = flow; pending.Remove(f); await Task.Run(() => DeezerCore.DZSetFlowTuning(f, "", 1)); Load(); });
        var body = Ui.Stack(Space.M, pick, hint, new ScrollViewer { Content = genres, MaxHeight = Size.TuneHeight }, reset);
        if (!await Dialogs.Form(Loc.S("Flow_Tune"), body, Loc.S("Btn_Save"))) return;
        foreach (var (tuned, set) in pending.Where(p => p.Value.Count > 0).ToList())
            if (!await Task.Run(() => DeezerCore.SetFlowTuning(tuned, set, false))) Toast.Error(Loc.S("Flow_Tune"), Loc.S("Error_Generic"));
    }

    // Report a problem with a track to Deezer's catalog team.
    public static async void Report(Track t)
    {
        // The engine's codes and labels.
        var problems = await Task.Run(DeezerCore.TrackProblems);
        if (problems.Length == 0) return;
        var radios = new RadioButtons { ItemsSource = problems.Select(x => x.Label).ToList(), SelectedIndex = 0 };
        if (!await Dialogs.Form(Loc.S("Report_Title"), radios, Loc.S("Report_Title"))) return;
        string p = problems[Math.Max(0, radios.SelectedIndex)].Code;
        if (await Task.Run(() => DeezerCore.DZReportTrack(t.Id, p) == 1)) Toast.Success(Loc.S("Report_Title"), Loc.S("Report_Sent"));
        else Toast.Error(Loc.S("Report_Title"), Loc.S("Error_Generic"));
    }
}

// The title bar's bell, left of the account picture: the notification center (no pane item), with
// a badge for the entries since the last look.
internal sealed class InboxButton
{
    // A small count in the button's upper corner, over the bell's edge, so the bell stays readable.
    // It is laid out in the button, not in the 16 px glyph: whatever the count, it is never cut.
    private readonly TextBlock _count = new() { Style = Ui.Styles.Get("CountPillText") };
    private readonly Border _badge = new()
    {
        Style = Ui.Styles.Get("CountPill"),
        Visibility = Visibility.Collapsed,
        VerticalAlignment = VerticalAlignment.Top,
        HorizontalAlignment = HorizontalAlignment.Right,
        MinWidth = Size.BellBadge,
        Height = Size.BellBadge,
        Margin = new Thickness(0, 2, 1, 0),
    };
    public Button Root { get; }

    // The one in the title bar, which the center clears once looked at.
    public static InboxButton? Shown { get; private set; }

    public InboxButton()
    {
        Shown = this;
        _badge.Child = _count;
        var bell = Ui.Icon(Icons.Bell);
        bell.HorizontalAlignment = HorizontalAlignment.Center;
        bell.VerticalAlignment = VerticalAlignment.Center;
        var face = new Grid { Children = { bell, _badge } };
        Root = Ui.IconButton(Icons.Bell, "Inbox_Title", () => App.Navigator.Go<InboxView>());
        Root.Content = face;
        Root.HorizontalContentAlignment = HorizontalAlignment.Stretch;
        Root.VerticalContentAlignment = VerticalAlignment.Stretch;
        Root.Loaded += (_, _) => Refresh();
        App.Session.AccountChanged += Refresh; // another account, or none: its own count
    }

    public async void Refresh()
    {
        if (App.Offline.Mode) { _badge.Visibility = Visibility.Collapsed; return; }
        if (Discover.Inbox is not { Error.Length: 0 }) Discover.Inbox = await Task.Run(DeezerCore.Notifications);
        Show(Discover.Inbox.Unseen);
    }

    // The center was looked at: no count, no read.
    public void Clear() => Show(0);

    private void Show(int unseen)
    {
        _count.Text = unseen > 9 ? "9+" : unseen.ToString(System.Globalization.CultureInfo.CurrentCulture);
        _badge.Visibility = Ui.Show(unseen > 0);
        AutomationName(unseen);
    }

    private void AutomationName(int unseen) => Microsoft.UI.Xaml.Automation.AutomationProperties.SetName(Root,
        unseen > 0 ? Loc.Format("Inbox_NewFormat", unseen) : Loc.S("Inbox_Title"));
}

// The notification center: new releases of the artists the account follows, as Deezer words them.
internal sealed class InboxView : View
{
    private readonly StackPanel _rows = Ui.Stack(Space.S);
    private string? _shown;
    private readonly StateView _state;
    private readonly ScrollViewer _scroller;

    public override ScrollViewer? Scroller => _scroller;

    public InboxView()
    {
        _state = new StateView(_rows, SkeletonShape.Rows);
        _scroller = Ui.Page(Size.ContentMax, Ui.PageTitle(Loc.S("Inbox_Title")), _state.Root);
    }

    public override async void Show(object? arg, bool isBack) => await LoadAsync(DeezerCore.Notifications, _state, inbox =>
    {
        // The same entries as shown keep their rows.
        string shown = string.Join('\n', inbox.Items.Select(n => string.Join('\t', n.Picture, n.Title, n.Footer, n.Subtitle, n.Read, n.Kind, n.ItemId)));
        if (shown != _shown)
        {
            _shown = shown;
            _rows.Children.Clear();
            foreach (var n in inbox.Items)
            {
                var dot = n.Read ? null : new InfoBadge();
                var row = Discover.Row(n.Picture, n.Title, n.Footer, n.Subtitle, trailing: dot);
                if (Discover.Opens(n.Kind, n.ItemId))
                    _rows.Children.Add(Discover.Card(row, () => Discover.OpenItem(n.Kind, n.ItemId, picture: n.Picture), n.Title + ", " + n.Subtitle));
                else // nothing to open: a plain card, not a button that does nothing
                {
                    var plain = new Border { Child = row, Style = Ui.Styles.Card };
                    Ui.Name(plain, n.Title + ", " + n.Subtitle);
                    _rows.Children.Add(plain);
                }
            }
        }
        _state.ShowResult(inbox.Items.Count == 0, inbox.Error, () => Show(arg, false), Icons.Bell, Loc.S("Inbox_Empty"), inbox.Kind);
        // The look is recorded (the engine knows the newest) and the bell's badge clears.
        Discover.Inbox = inbox with { Unseen = 0 };
        InboxButton.Shown?.Clear();
        if (inbox.Unseen > 0) _ = Task.Run(() => DeezerCore.DZNotificationsSeen(""));
        ContentReady();
    });
}

// My Deezer recaps: My Deezer Year, Deezer's channel for the year, then the months Deezer
// unlocked, each a card that opens its story (a locked month is not listed).
internal sealed class MonthsView : View
{
    private readonly StackPanel _rows = Ui.Stack(Space.S);
    private readonly StateView _state;
    private readonly ScrollViewer _scroller;

    public override ScrollViewer? Scroller => _scroller;

    public MonthsView()
    {
        _state = new StateView(_rows, SkeletonShape.Rows);
        _scroller = Ui.Page(Size.ContentMax, Ui.PageTitle(Loc.S("Recap_Stories")), _state.Root);
    }

    public override async void Show(object? arg, bool isBack)
    {
        var ct = Ct;
        _state.ShowLoading();
        var yearRead = Task.Run(PageReads.Recap);
        var (months, error) = await Task.Run(() => DeezerCore.MonthRecaps());
        var (yearOn, year) = await yearRead;
        if (ct.IsCancellationRequested) return;
        // The same reply as shown keeps its rows.
        string shown = yearOn + "\t" + year + "\n" + string.Join('\n', months.Select(m => string.Join('\t', m.Year, m.Month, m.Picture, m.Message, m.Seen)));
        if (shown != _shown)
        {
            _shown = shown;
            Fill(months, yearOn, year);
        }
        _state.ShowResult(months.Length == 0 && !yearOn, error, () => Show(arg, false), Icons.Recap, Loc.S("Web_None"));
        ContentReady();
    }

    private string? _shown;

    private void Fill(MonthRecap[] months, bool yearOn, int year)
    {
        _rows.Children.Clear();
        string yearTitle = Loc.Format("Recap_EntryTitleFormat", year);
        if (yearOn) _rows.Children.Add(Discover.Card(Discover.Row("", yearTitle, "", Loc.S("Recap_EntryText"), round: true, glyph: Icons.Recap), YearView.Open, yearTitle));
        // The year on Deezer: Deezer's channel for the year, open to everyone, with or without a story.
        string channel = DeezerCore.Text("recapChannel"), channelLine = DeezerCore.Text("recapChannelLine");
        _rows.Children.Add(Discover.Card(Discover.Row("", channel, "", channelLine, round: true, glyph: Icons.Charts), () => ChannelView.Open("channels/mydeezeryear"), channel + ", " + channelLine));
        // Only what opens: the engine lists the months Deezer unlocked, and the year shows while
        // Deezer has a story (a month it has no recap for never opens, so it is not mentioned).
        foreach (var m in months)
        {
            var badge = m.Seen ? null : new InfoBadge();
            var row = Discover.Row(m.Picture, Discover.MonthName(m.Month) + " " + m.Year, "", m.Message, round: true, trailing: badge, glyph: Icons.Recap);
            _rows.Children.Add(Discover.Card(row, () => MonthView.Open(m.Year, m.Month), Discover.MonthName(m.Month) + " " + m.Year + ", " + m.Message));
        }
    }

    // The Library's banner for the newest month while it is unlocked and not opened yet.
    public static async Task<FrameworkElement?> Banner()
    {
        var (months, _) = await Task.Run(() => DeezerCore.MonthRecaps(1));
        if (months.FirstOrDefault() is not { Available: true, Seen: false } m) return null;
        FrameworkElement? card = null;
        card = Discover.Banner(Icons.Month, Loc.Format("Month_UnlockedFormat", Discover.MonthName(m.Month)), Loc.S("Month_Banner"),
            () => { card!.Visibility = Visibility.Collapsed; MonthView.Open(m.Year, m.Month); }, () => { });
        return card;
    }
}

// Music Together, Deezer's Shaker: the account's groups, each with its mix (once a friend joined),
// its group playlist, an invite link and a way out; a new group, or one joined by its link.
internal sealed class GroupsView : View
{
    private readonly StackPanel _rows = Ui.Stack(Space.S);
    private readonly TextBox _link = new() { PlaceholderText = Loc.S("Together_JoinHint") };
    private readonly StateView _state;
    private readonly ScrollViewer _scroller;

    public override ScrollViewer? Scroller => _scroller;

    public GroupsView()
    {
        _state = new StateView(_rows, SkeletonShape.Rows);
        var create = _create = Ui.Button(Loc.S("Together_Create"), Create, Icons.Add);
        var join = Ui.Grid("* auto", Space.S, _link, Ui.Button(Loc.S("Together_Join"), () => Change("join", _link.Text.Trim())));
        Ui.Name(_link, Loc.S("Together_JoinHint"));
        _link.KeyDown += (_, e) =>
        {
            if (e.Key != Windows.System.VirtualKey.Enter) return;
            e.Handled = true;
            Change("join", _link.Text.Trim());
        };
        join.Margin = Pad.Header;
        _scroller = Ui.Page(Size.ContentMax, Ui.PageTitle(Loc.S("Together_Title"), create), join, _state.Root);
    }

    public override async void Show(object? arg, bool isBack) => await LoadAsync(DeezerCore.Groups, _state, reply =>
    {
        var (groups, error) = reply;
        _rows.Children.Clear();
        foreach (var g in groups) _rows.Children.Add(GroupCard(g));
        _state.ShowResult(groups.Length == 0, error, () => Show(arg, false), Icons.People, Loc.S("Together_Empty"));
        ContentReady();
    });

    private Border GroupCard(Group g)
    {
        var actions = new CommunityToolkit.WinUI.Controls.WrapPanel { HorizontalSpacing = Space.S, VerticalSpacing = Space.S };
        foreach (var b in new UIElement?[] {
            g.Ready ? Ui.Button(Loc.S("Together_Mix"), () => PlayMix(g), Icons.Play, accent: true) : null,
            g.Playlist.Length > 0 ? Ui.Button(Loc.S("Together_Playlist"), () => CollectionView.Open(new Collection(CollectionKind.Playlist, g.Playlist, g.Name, "", ""))) : null,
            Ui.Button(Loc.S("Together_Invite"), () => ShareSheet.ShowLink(g.Name, new Uri(g.Link)), Icons.Share),
            g.Ready ? Ui.Button(Loc.S("Together_Refresh"), () => Change("refresh", g.Id)) : null,
            Ui.Button(Loc.S("Together_Leave"), () => Leave(g)) })
            if (b != null) actions.Children.Add(b);
        actions.Margin = new Thickness(0, Space.S, 0, 0);
        var body = Ui.Stack(Space.XS,
            Ui.Text(g.Name, TextKind.Strong),
            Ui.Text(string.Join(", ", g.Members), TextKind.SecondaryBody),
            g.Ready ? null : Ui.Text(Loc.S("Together_Waiting"), TextKind.SecondaryCaption, wrap: true),
            actions);
        return new Border { Style = Ui.Styles.Card, Child = body };
    }

    private static async void PlayMix(Group g)
    {
        var mix = await Task.Run(() => DeezerCore.GroupMix(g.Id));
        if (mix.Tracks.Count > 0) App.Player.Play(mix.Tracks, 0, ListenContext.None);
    }

    private Button? _create;

    // One group per click: the button waits while Deezer makes it.
    private async void Create()
    {
        if (_create is not { IsEnabled: true } b) return;
        b.IsEnabled = false;
        var g = await Task.Run(() => DeezerCore.CreateGroup());
        b.IsEnabled = true;
        if (g.Error.Length > 0)
        {
            AppLog.Write("create group: " + g.Error);
            Toast.Error(Loc.S("Together_Create"), Loc.S("Error_Generic"));
        }
        else Show(null, false);
    }

    private async void Leave(Group g)
    {
        if (await Dialogs.Confirm(g.Name, Loc.S("Together_Leave"), Loc.S("Together_Leave"))) Change("leave", g.Id);
    }

    private async void Change(string action, string group)
    {
        if (group.Length == 0) return;
        if (await Task.Run(() => DeezerCore.DZGroupChange(action, group) == 1))
        {
            if (action == "join") _link.Text = "";
            Show(null, false);
        }
        else Toast.Error(Loc.S("Together_Title"), Loc.S("Error_Generic"));
    }
}

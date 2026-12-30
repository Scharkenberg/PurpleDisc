// One of Deezer's channels (DZChannelJSON), drawn here: its title over its sections, each a row
// of cards that scrolls sideways, with View all where Deezer has more (another channel page). The
// year's last card opens "channels/mydeezeryear" this way. A card opens its item in the app: an
// album, artist, playlist, podcast or track its page, a My Deezer Year story the deck, a channel
// its page; any other link the browser.

using System.Collections.Generic;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;

namespace PurpleDisc;

internal sealed class ChannelView : View
{
    private const double CardSide = 160;
    private readonly StackPanel _sections = new() { Spacing = Space.XXL };
    private readonly ScrollViewer _page;
    private readonly StateView _state;
    private string _channel = "channels/mydeezeryear";

    public override FrameworkElement Root => _state.Root;
    public override ScrollViewer? Scroller => _page;

    public ChannelView()
    {
        _page = Ui.Page(Size.ContentMax, _sections);
        _state = new StateView(_page, SkeletonShape.Page);
    }

    public static void Open(string page) => App.Navigator.Push<ChannelView>(page);

    // What a channel's card or a slide's button opens.
    // title and picture: what the card shows, handed on to the page it opens.
    // Whether OpenLink has somewhere to go for this item.
    public static bool Opens(string kind, string id, string link) => kind switch
    {
        "channel" => id.Length > 0,
        "story" when id is "mdy" or "mdy-recap" => true,
        "album" or "artist" or "playlist" or "podcast" or "track" => id.Length > 0,
        _ => link.StartsWith("https://", System.StringComparison.OrdinalIgnoreCase),
    };

    public static void OpenLink(string kind, string id, string link, string title = "", string picture = "")
    {
        switch (kind)
        {
            case "channel": Open(id); break;
            case "story" when id is "mdy" or "mdy-recap": YearView.Open(); break;
            case "album" or "artist" or "playlist" or "podcast" or "track": Discover.OpenItem(kind, id, title, picture); break;
            default: YearView.OpenWeb(link); break;
        }
    }

    public override async void Show(object? arg, bool isBack)
    {
        if (arg is string page) _channel = page;
        var ct = Ct;
        _state.ShowLoading();
        string channel = _channel;
        var ch = await Task.Run(() => DeezerCore.ChannelPage(channel));
        if (ct.IsCancellationRequested) return;
        if (ch.Error.Length > 0 || ch.Sections.Count == 0)
        {
            _state.ShowFailed(ch, () => Show(arg, false));
            return;
        }
        _sections.Children.Clear();
        if (ch.Title.Length > 0) _sections.Children.Add(Ui.PageTitle(ch.Title));
        foreach (var s in ch.Sections) _sections.Children.Add(Section(s));
        _state.ShowContent();
    }

    // A section: its title and line, View all where Deezer has more, its cards in a row (a grid,
    // as a module's page, wraps instead).
    private static FrameworkElement Section(ChannelSection s)
    {
        var titles = Ui.Stack(0,
            s.Title.Length > 0 ? Ui.Text(s.Title, TextKind.SectionTitle) : null,
            s.Subtitle.Length > 0 ? Ui.Text(s.Subtitle, TextKind.SecondaryBody) : null);
        var more = s.More.Length > 0 ? Ui.Button(Loc.S("Action_ShowAll"), () => Open(s.More)) : null;
        var head = Ui.Grid("* auto", Space.M, titles, more);
        Panel cards = s.Layout == "grid"
            ? new VariableSizedWrapGrid { Orientation = Orientation.Horizontal, ItemWidth = CardSide + Space.M }
            : new StackPanel { Orientation = Orientation.Horizontal, Spacing = Space.M };
        foreach (var it in s.Items) cards.Children.Add(Card(it));
        FrameworkElement body = s.Layout == "grid"
            ? cards
            : new ScrollViewer { Content = cards, HorizontalScrollBarVisibility = ScrollBarVisibility.Auto, VerticalScrollBarVisibility = ScrollBarVisibility.Disabled, HorizontalScrollMode = ScrollMode.Enabled, VerticalScrollMode = ScrollMode.Disabled, Padding = new Thickness(0, 0, 0, Space.M) };
        return Ui.Stack(Space.M, head, body);
    }

    // A card: the item's picture (round for a person, the card's own color for a link without
    // one), its title and line under it.
    private static FrameworkElement Card(ChannelItem it)
    {
        var art = Slides.Picture(it.Picture, CardSide, it.Round);
        // A color Deezer sends as #rrggbb; anything else is left out rather than thrown on.
        if (it.Picture.Length == 0 && it.Color is ['#', ..] && it.Color.Length == 7
            && uint.TryParse(it.Color[1..], System.Globalization.NumberStyles.HexNumber, null, out var rgb))
            art.Background = new SolidColorBrush(Microsoft.UI.ColorHelper.FromArgb(255, (byte)(rgb >> 16), (byte)(rgb >> 8), (byte)rgb));
        var title = Ui.TrimTip(Ui.Text(it.Title, TextKind.Strong));
        title.MaxLines = 2;
        title.TextWrapping = TextWrapping.Wrap;
        var stack = Ui.Stack(Space.XS, art, title, it.Subtitle.Length > 0 ? Ui.TrimTip(Ui.Text(it.Subtitle, TextKind.SecondaryCaption)) : null);
        stack.Width = CardSide;
        string name = it.Subtitle.Length > 0 ? it.Title + ", " + it.Subtitle : it.Title;
        if (!Opens(it.Kind, it.Id, it.Link)) // nothing to open: a plain card, not a button that does nothing
        {
            var plain = new Border { Child = stack, Padding = new Thickness(Space.XS) };
            Ui.Name(plain, name);
            return plain;
        }
        var b = new Button { Content = stack, Style = Ui.Styles.Get("SubtleButtonStyle"), Padding = new Thickness(Space.XS), HorizontalContentAlignment = HorizontalAlignment.Left };
        Ui.Name(b, name);
        b.Click += (_, _) => OpenLink(it.Kind, it.Id, it.Link, it.Title, it.Picture);
        return b;
    }

    public override bool SameArg(object? shown, object? arg) => Equals(shown, arg);
}

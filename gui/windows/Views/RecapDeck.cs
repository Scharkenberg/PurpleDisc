// My Deezer Year and My Deezer Month, drawn here from the engine's slides (DZRecapYearJSON,
// DZRecapMonthJSON): seven layouts (text, hero, mosaic, list, figures, chips, calendar) built from
// the app's own pieces. The year is a deck that moves on by itself (Pause, Mute, Next and Previous
// by button, click, arrow keys or swipe) with each slide's music as its 30-second preview; the
// month is one scrolling page of sections whose tracks and artists are ordinary rows.

using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Input;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Microsoft.UI.Xaml.Media;
using Windows.Media.Core;
using Windows.Media.Playback;
using Windows.System;

namespace PurpleDisc;

// One slide or section, laid out by its layout. In the deck (large) a slide is a centered poster:
// its texts centered, its picture in the middle, its list a compact column with the rank in the
// accent and the value close to the name. On a page (a month's section) it reads left to right.
// How much room a slide has: Wide lays it out as a poster, Medium a size smaller, Compact for a
// narrow or short window (the minimum size): text one step smaller still and never below what reads
// at arm's length, pictures smaller, figure cards one under the other. Nothing is scaled: a slide
// that is taller than its room scrolls.
internal enum Density { Wide, Medium, Compact }

internal static class Slides
{
    public static Density DensityFor(double width, double height) =>
        width < 560 || height < 460 ? Density.Compact : width < 860 || height < 640 ? Density.Medium : Density.Wide;

    private const double HeroPicture = 220;
    private const double MosaicTile = 96;
    private const double Dot = 6;
    // A list's or a figure card's width: the value stays near its name however wide the window.
    private const double ListWidth = 480;
    private const double FigureWidth = 232;

    // width: the room the slide has, for what wraps by hand (the chips).
    public static FrameworkElement Build(Slide s, bool large, Action<SlideRow, int>? rowClick = null, Density d = Density.Wide, double width = Size.ReadingMax, int year = 0)
    {
        var align = large ? HorizontalAlignment.Center : HorizontalAlignment.Left;
        var titleKind = !large ? TextKind.PageTitle : d switch { Density.Wide => TextKind.HeroTitle, Density.Medium => TextKind.PageTitle, _ => TextKind.SectionTitle };
        var lineKind = d == Density.Compact ? TextKind.Strong : TextKind.SectionTitle;
        double hero = !large ? 160 : d switch { Density.Wide => HeroPicture, Density.Medium => 170, _ => 120 };
        double tile = d switch { Density.Wide => MosaicTile, Density.Medium => 80, _ => 64 };
        TextBlock? T(string text, TextKind kind, bool accent = false)
        {
            if (text.Length == 0) return null;
            var t = Ui.Text(text, kind, wrap: true);
            t.HorizontalAlignment = align;
            if (large) t.TextAlignment = TextAlignment.Center;
            if (accent) t.Foreground = (Brush)Application.Current.Resources["AccentTextFillColorPrimaryBrush"];
            return t;
        }
        var head = Ui.Stack(Space.XS, T(s.Surtitle, TextKind.SecondaryBody), T(s.Title, titleKind), T(s.Subtitle, TextKind.Strong));
        head.HorizontalAlignment = align;
        var panel = new StackPanel { Spacing = large && d != Density.Compact ? Space.L + Space.XS : Space.M, MaxWidth = Size.ReadingMax, HorizontalAlignment = large ? HorizontalAlignment.Center : HorizontalAlignment.Stretch };
        switch (s.Layout)
        {
            case "text":
                // The last line is the point: large, in the accent.
                for (int i = 0; i < s.Lines.Count; i++)
                {
                    bool last = i == s.Lines.Count - 1;
                    panel.Children.Add(T(s.Lines[i], last ? titleKind : lineKind, accent: last && large));
                }
                break;
            case "hero":
                panel.Children.Add(Picture(s.Picture, hero, s.Round, align, shadow: large));
                panel.Children.Add(head);
                break;
            case "mosaic":
                panel.Children.Add(head);
                var grid = new VariableSizedWrapGrid { Orientation = Orientation.Horizontal, ItemWidth = tile + Space.S, ItemHeight = tile + Space.S, HorizontalAlignment = align };
                foreach (var p in s.Pictures) grid.Children.Add(Picture(p, tile, false, HorizontalAlignment.Left));
                panel.Children.Add(grid);
                break;
            case "list":
                panel.Children.Add(head);
                var rows = new StackPanel { Spacing = Space.XS, MaxWidth = ListWidth, HorizontalAlignment = align };
                for (int i = 0; i < s.Rows.Count; i++) rows.Children.Add(ListRow(s.Rows[i], i, rowClick));
                panel.Children.Add(rows);
                break;
            case "figures":
                if (s.Picture.Length > 0 && large) panel.Children.Add(Picture(s.Picture, hero * 0.6, s.Round, align, shadow: true));
                panel.Children.Add(head);
                // Side by side where they fit; in a compact window one under the other, full width.
                Panel cards = d == Density.Compact
                    ? new StackPanel { Spacing = Space.S }
                    : new VariableSizedWrapGrid { Orientation = Orientation.Horizontal, ItemWidth = FigureWidth + Space.S, HorizontalAlignment = align };
                foreach (var r in s.Rows) cards.Children.Add(Figure(r, stretch: d == Density.Compact));
                panel.Children.Add(cards);
                break;
            case "chips":
                panel.Children.Add(head);
                var wrap = new StackPanel { Spacing = Space.S, HorizontalAlignment = align };
                var line = Ui.Row(Space.S);
                double used = 0;
                // Chips of their own width, wrapped by hand: one row per reading width.
                foreach (var c in s.Chips)
                {
                    double w = Ui.TextWidth(c, TextKind.Body) + 2 * Space.M + Space.S;
                    if (used + w > Math.Min(Size.ReadingMax, width) && line.Children.Count > 0) { line.HorizontalAlignment = align; wrap.Children.Add(line); line = Ui.Row(Space.S); used = 0; }
                    line.Children.Add(Ui.Chip(Ui.ChipText(c)));
                    used += w;
                }
                if (line.Children.Count > 0) { line.HorizontalAlignment = align; wrap.Children.Add(line); }
                panel.Children.Add(wrap);
                break;
            case "calendar":
                panel.Children.Add(head);
                var cal = Calendar(s, year);
                cal.HorizontalAlignment = align;
                panel.Children.Add(cal);
                break;
        }
        if (s.Caption.Length > 0 && s.Layout != "text")
            panel.Children.Add(new Border { Style = Ui.Styles.Get("ChipBorder"), HorizontalAlignment = align, Child = Ui.Text(s.Caption, TextKind.Body, wrap: true) });
        return panel;
    }

    public static Border Picture(string url, double side, bool round, HorizontalAlignment align = HorizontalAlignment.Left, bool shadow = false)
    {
        var b = new Border
        {
            Width = side,
            Height = side,
            HorizontalAlignment = align,
            CornerRadius = round ? new CornerRadius(side / 2) : new CornerRadius(side >= 120 ? Size.RowArtRadius * 3 : Size.RowArtRadius),
            Background = url.Length > 0 && Ui.Bitmap(url, side) is { } bmp ? new ImageBrush { ImageSource = bmp, Stretch = Stretch.UniformToFill } : (Brush)Application.Current.Resources["SubtleFillColorSecondaryBrush"],
        };
        if (shadow)
        {
            // A soft lift off the wash, as a cover on a poster.
            b.Shadow = new ThemeShadow();
            b.Translation = new System.Numerics.Vector3(0, 0, 32);
        }
        return b;
    }

    // A ranked row: the rank in the accent, the picture, title and subtitle, the value in a pill
    // right after them (the list is at most ListWidth wide). A row of a track or an artist is a button.
    private static FrameworkElement ListRow(SlideRow r, int index, Action<SlideRow, int>? rowClick)
    {
        var rank = r.Rank > 0 ? Ui.Text(r.Rank.ToString(CultureInfo.CurrentCulture), TextKind.SectionTitle) : null;
        if (rank != null)
        {
            rank.Foreground = (Brush)Application.Current.Resources["AccentTextFillColorPrimaryBrush"];
            rank.MinWidth = 28;
            rank.TextAlignment = TextAlignment.Right;
            rank.VerticalAlignment = VerticalAlignment.Center;
        }
        var pill = r.Value.Length > 0 ? new Border { Style = Ui.Styles.Get("ChipBorder"), VerticalAlignment = VerticalAlignment.Center, Child = Ui.ChipText(r.Value) } : null;
        var row = Discover.Row(r.Picture, r.Title, "", r.Subtitle, r.Round, pill);
        var line = Ui.Grid("auto *", Space.M, rank, row);
        string name = string.Join(", ", new[] { r.Rank > 0 ? r.Rank.ToString(CultureInfo.CurrentCulture) : "", r.Title, r.Subtitle, r.Value }.Where(x => x.Length > 0));
        if (rowClick != null && r.Kind.Length > 0) return Discover.Card(line, () => rowClick(r, index), name);
        AutomationProperties.SetName(line, name);
        return line;
    }

    // A figure: its label and value, or a heading and its items; a place in a known row (the weekday
    // of 7, the month of 12) marked in that row; a bar for a fraction.
    private static FrameworkElement Figure(SlideRow r, bool stretch = false)
    {
        var card = new StackPanel { Spacing = Space.XS };
        if (r.Picture.Length > 0) card.Children.Add(Picture(r.Picture, Size.RowArt * 1.5, r.Round));
        card.Children.Add(Ui.Text(r.Title, TextKind.SecondaryCaption, wrap: true));
        if (r.Value.Length > 0) card.Children.Add(Ui.Text(r.Value, TextKind.SectionTitle, wrap: true));
        foreach (var item in r.Items) card.Children.Add(Ui.Text(item, TextKind.Body, wrap: true));
        if (r.Of > 0) card.Children.Add(PlaceRow(r.Place, r.Of));
        if (r.Fraction > 0)
        {
            var bar = new Grid { Height = Space.S, CornerRadius = new CornerRadius(Space.S / 2), Background = (Brush)Application.Current.Resources["SubtleFillColorSecondaryBrush"] };
            bar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(r.Fraction, GridUnitType.Star) });
            bar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(Math.Max(0, 1 - r.Fraction), GridUnitType.Star) });
            bar.Children.Add(new Border { Background = (Brush)Application.Current.Resources["AccentFillColorDefaultBrush"], CornerRadius = new CornerRadius(Space.S / 2) });
            card.Children.Add(bar);
        }
        string name = string.Join(", ", new[] { r.Title, r.Value }.Concat(r.Items).Where(x => x.Length > 0));
        var border = new Border { Style = Ui.Styles.Card, Child = card, Margin = new Thickness(0, 0, 0, stretch ? 0 : Space.S) };
        if (!stretch) border.Width = FigureWidth;
        AutomationProperties.SetName(border, name);
        return border;
    }

    // The days of the week from Monday, or the months, the place marked in the accent color.
    private static FrameworkElement PlaceRow(int place, int of)
    {
        var f = Loc.Culture.DateTimeFormat;
        string[] names = of == 7
            ? Enumerable.Range(0, 7).Select(i => f.AbbreviatedDayNames[(i + 1) % 7]).ToArray()
            : f.AbbreviatedMonthNames.Take(12).ToArray();
        var row = Ui.Row(Space.XS);
        for (int i = 0; i < names.Length; i++)
        {
            var t = Ui.ChipText(names[i]);
            var chip = Ui.Chip(t);
            if (i + 1 == place)
            {
                chip.Background = (Brush)Application.Current.Resources["AccentFillColorDefaultBrush"];
                t.Foreground = (Brush)Application.Current.Resources["TextOnAccentFillColorPrimaryBrush"];
            }
            row.Children.Add(chip);
        }
        return new ScrollViewer { Content = row, HorizontalScrollBarVisibility = ScrollBarVisibility.Auto, VerticalScrollBarVisibility = ScrollBarVisibility.Disabled };
    }

    // One small grid of dots per month (weeks as columns), listened days filled, the peak in accent.
    private static FrameworkElement Calendar(Slide s, int year)
    {
        // The year the calendar covers: the deck's reply names it; without one, as the engine counts
        // it (the current one from July).
        if (year <= 0) year = DateTime.Now.Month >= 7 ? DateTime.Now.Year : DateTime.Now.Year - 1;
        var none = (Brush)Application.Current.Resources["SubtleFillColorSecondaryBrush"];
        var on = (Brush)Application.Current.Resources["TextFillColorSecondaryBrush"];
        var peak = (Brush)Application.Current.Resources["AccentFillColorDefaultBrush"];
        var wrap = new VariableSizedWrapGrid { Orientation = Orientation.Horizontal, ItemWidth = 6 * (Dot + 2) + Space.M, ItemHeight = 7 * (Dot + 2) + 24 };
        int day = 0;
        for (int m = 1; m <= s.Months.Count && m <= 12; m++)
        {
            var dots = new Grid { RowSpacing = 2, ColumnSpacing = 2 };
            for (int r = 0; r < 7; r++) dots.RowDefinitions.Add(new RowDefinition { Height = new GridLength(Dot) });
            for (int c = 0; c < 6; c++) dots.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(Dot) });
            int first = ((int)new DateTime(year, m, 1).DayOfWeek + 6) % 7;
            int days = DateTime.DaysInMonth(year, m);
            for (int d = 0; d < days && day < s.Days.Count; d++, day++)
            {
                int cell = first + d, v = s.Days[day];
                var e = new Border { Width = Dot, Height = Dot, CornerRadius = new CornerRadius(Dot / 2), Background = v == 2 ? peak : v == 1 ? on : none };
                Grid.SetRow(e, cell % 7);
                Grid.SetColumn(e, cell / 7);
                dots.Children.Add(e);
            }
            wrap.Children.Add(Ui.Stack(Space.XS, Ui.Text(s.Months[m - 1], TextKind.SecondaryCaption), dots));
        }
        // Read out from the slide's own texts: the title (the days listened) and the caption (the peak).
        AutomationProperties.SetName(wrap, string.Join(", ", new[] { s.Title, s.Caption }.Where(x => x.Length > 0)));
        return wrap;
    }
}

// My Deezer Year: one slide at a time on the cover wash of its picture.
internal sealed class YearView : View
{
    private const double TextSeconds = 3, SlideSeconds = 6;
    private readonly StateView _state;
    private readonly Backdrop _backdrop;
    private readonly Grid _segments = new() { ColumnSpacing = Space.XS };
    private readonly ContentControl _slide = new() { HorizontalContentAlignment = HorizontalAlignment.Stretch, VerticalContentAlignment = VerticalAlignment.Stretch };
    private static readonly bool s_motion = new Windows.UI.ViewManagement.UISettings().AnimationsEnabled;
    private readonly ScrollViewer _slideScroll = new() { VerticalScrollBarVisibility = ScrollBarVisibility.Auto, HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled };
    private Density _density = Density.Wide;
    private readonly Grid _frame;
    private readonly StackPanel _actions = new() { Orientation = Orientation.Horizontal, Spacing = Space.S, HorizontalAlignment = HorizontalAlignment.Center };
    private readonly Button _pause, _mute, _prev, _next;
    private readonly HyperlinkButton _web;
    private readonly DispatcherTimer _timer = new() { Interval = TimeSpan.FromMilliseconds(100) };
    private IReadOnlyList<Slide> _slides = [];
    private int _year;
    private List<int> _chapters = [];
    private int _index;
    private double _elapsed;
    private bool _paused, _muted, _opened;
    private MediaPlayer? _audio;
    private string _sound = "";
    private int _soundSeq;
    private string _webLink = "https://www.deezer.com/";

    public override FrameworkElement Root => _backdrop.Root;

    public YearView()
    {
        _pause = Ui.IconButton(Icons.Pause, "Tooltip_Pause", TogglePause);
        _mute = Ui.IconButton(Icons.Volume, "Tooltip_Mute", ToggleMute);
        var close = Ui.IconButton(Icons.Remove, "Btn_Close", () => Nav.Back());
        foreach (var (b, key) in new[] { (_pause, "recapPause"), (_mute, "recapMute"), (close, "recapClose") })
        {
            string text = DeezerCore.Text(key);
            ToolTipService.SetToolTip(b, text);
            AutomationProperties.SetName(b, text);
        }
        _web = new HyperlinkButton { Content = DeezerCore.Text("recapOpenWeb"), Visibility = Visibility.Collapsed };
        _web.Click += (_, _) => OpenWeb(_webLink);
        var top = Ui.Grid("* auto auto auto auto", Space.S, _segments, _web, _pause, _mute, close);
        _prev = Ui.IconButton(Icons.Previous, "Tooltip_Previous", () => Step(-1));
        _next = Ui.IconButton(Icons.Next, "Tooltip_Next", () => Step(1));
        foreach (var (b, key) in new[] { (_prev, "recapPrevious"), (_next, "recapNext") })
        {
            ToolTipService.SetToolTip(b, DeezerCore.Text(key));
            AutomationProperties.SetName(b, DeezerCore.Text(key));
            b.VerticalAlignment = VerticalAlignment.Center;
        }
        _slide.Content = _slideScroll;
        // Within one density only the centering follows the height.
        _slideScroll.SizeChanged += (_, e) =>
        {
            if (_slideScroll.Content is Grid host) host.MinHeight = e.NewSize.Height;
        };
        var middle = Ui.Grid("auto * auto", Space.M, _prev, _slide, _next);
        // A click on the right half goes on, on the left half back (mirrored right to left).
        _slide.Background = new SolidColorBrush(Microsoft.UI.Colors.Transparent);
        _slide.PointerReleased += (s, e) =>
        {
            if (e.OriginalSource is DependencyObject d && IsInButton(d)) return;
            double x = e.GetCurrentPoint(_slide).Position.X;
            bool right = x >= _slide.ActualWidth / 2;
            if (_slide.FlowDirection == FlowDirection.RightToLeft) right = !right;
            Step(right ? 1 : -1);
        };
        _slide.ManipulationMode = ManipulationModes.TranslateX;
        _slide.ManipulationCompleted += (_, e) =>
        {
            double dx = e.Cumulative.Translation.X;
            if (Math.Abs(dx) < 48) return;
            if (_slide.FlowDirection == FlowDirection.RightToLeft) dx = -dx;
            Step(dx < 0 ? 1 : -1);
        };
        _frame = Ui.Rows("auto * auto", top, middle, _actions);
        _frame.RowSpacing = Space.L;
        _frame.Padding = new Thickness(Space.L);
        _frame.MaxWidth = Size.ReadingMax + 2 * Size.IconButton + 4 * Space.L;
        // The density comes from the deck's own size, which its contents do not change: read from
        // the slide's room, it flipped as the padding it sets changed that room, and the layout
        // looped at the threshold (a hang while resizing).
        _frame.SizeChanged += (_, _) =>
        {
            if (_slides.Count > 0 && DensityNow() != _density) Render(animate: false);
        };
        _state = new StateView(_frame, SkeletonShape.Page);
        _backdrop = new Backdrop(_state.Root);
        _backdrop.Root.KeyDown += OnKey;
        _backdrop.Root.IsTabStop = true;
        _timer.Tick += (_, _) => Tick();
    }

    public static void Open() => App.Navigator.Push<YearView>();

    public override async void Show(object? arg, bool isBack)
    {
        var ct = Ct;
        _state.ShowLoading();
        _web.Visibility = Visibility.Collapsed;
        var deck = await Task.Run(DeezerCore.RecapYear);
        bool muted = await Task.Run(() => DeezerCore.DZRecapMuted() != 0);
        if (ct.IsCancellationRequested) return;
        _webLink = deck.Web.Length > 0 ? deck.Web : _webLink;
        if (deck.Error.Length > 0 || deck.Slides.Count == 0)
        {
            AppLog.Write("my deezer year (" + deck.Kind + "): " + deck.Error);
            _web.Visibility = Visibility.Visible;
            if (deck.Kind is "network" or "server") _state.ShowError(DeezerCore.Text("errornone"), () => Show(arg, false));
            else _state.ShowEmpty(Icons.Recap, DeezerCore.Text("errornone"), DeezerCore.Text("recapOpenWeb"), () => OpenWeb(_webLink));
            return;
        }
        _slides = deck.Slides;
        _year = deck.Year;
        _chapters = [];
        for (int i = 0; i < _slides.Count; i++) if (i == 0 || _slides[i].Chapter) _chapters.Add(i);
        _segments.ColumnDefinitions.Clear();
        _segments.Children.Clear();
        for (int c = 0; c < _chapters.Count; c++)
        {
            _segments.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            var bar = new ProgressBar { Maximum = 1, VerticalAlignment = VerticalAlignment.Center };
            Grid.SetColumn(bar, c);
            _segments.Children.Add(bar);
        }
        _muted = muted;
        ShowMute();
        // Reduced motion: the deck waits for the reader.
        _paused = !s_motion;
        ShowPause();
        if (!_opened) { _opened = true; Engine.Post(DeezerCore.DZRecapOpened); }
        _state.ShowContent();
        Go(0);
        _timer.Start();
        _backdrop.Root.Focus(FocusState.Programmatic);
    }

    public override void Hide()
    {
        _timer.Stop();
        StopSound();
        if (_opened) { _opened = false; Engine.Post(DeezerCore.DZRecapClosed); }
    }

    private void Go(int index)
    {
        _index = Math.Clamp(index, 0, _slides.Count - 1);
        _elapsed = 0;
        var s = _slides[_index];
        Render(animate: true);
        _prev.IsEnabled = _index > 0;
        _next.IsEnabled = _index < _slides.Count - 1;
        string picture = s.Layout == "text" ? "" : s.Picture.Length > 0 ? s.Picture : s.Pictures.FirstOrDefault() ?? s.Rows.FirstOrDefault(r => r.Picture.Length > 0)?.Picture ?? "";
        _backdrop.Set(picture);
        _actions.Children.Clear();
        if (s.Share is { } share)
            _actions.Children.Add(Ui.Button(DeezerCore.Text("recapShare"), () => DoShare(share), Icons.Share));
        else if (s.Open is { } open)
            _actions.Children.Add(Ui.Button(open.Label.Length > 0 ? open.Label : DeezerCore.Text("recapOpenWeb"), () => DoOpen(open), accent: true));
        PlaySound(s.Sound);
        ShowProgress();
        // The slide's lines read out in order when it shows.
        AutomationProperties.SetName(_slide, string.Join(". ", new[] { s.Surtitle, s.Title, s.Subtitle }.Concat(s.Lines).Where(x => x.Length > 0)));
    }

    // The current slide laid out for the room it has (Slides.DensityFor): it reflows, never scales,
    // and scrolls when taller than its room, centered when it fits. It comes in with a short fade
    // and rise unless motion is off.
    // The room a slide has, from the deck's size less the fixed chrome around it (the arrows, the
    // progress row, the actions and the widest padding), so it never depends on the slide's layout.
    private Density DensityNow()
    {
        double fw = _frame.ActualWidth, fh = _frame.ActualHeight;
        if (fw <= 0 || fh <= 0) return Density.Wide;
        double w = fw - 2 * Size.IconButton - 2 * Space.M - 2 * Space.L;
        double h = fh - 2 * Size.IconButton - 4 * Space.L;
        return Slides.DensityFor(w, h);
    }

    private void Render(bool animate)
    {
        if (_slides.Count == 0) return;
        double w = Math.Max(0, _slideScroll.ActualWidth - 2 * Space.S), h = _slideScroll.ActualHeight;
        _density = DensityNow();
        var built = Slides.Build(_slides[_index], large: true, d: _density, width: w > 0 ? w : Size.ReadingMax, year: _year);
        built.VerticalAlignment = VerticalAlignment.Center;
        built.Margin = new Thickness(Space.S, Space.M, Space.S, Space.M);
        if (animate && s_motion)
        {
            built.Opacity = 0;
            built.Translation = new System.Numerics.Vector3(0, (float)Space.L, 0);
            built.OpacityTransition = new ScalarTransition { Duration = TimeSpan.FromMilliseconds(220) };
            built.TranslationTransition = new Vector3Transition { Duration = TimeSpan.FromMilliseconds(260) };
            built.Loaded += (_, _) => { built.Opacity = 1; built.Translation = default; };
        }
        // Centered vertically while it fits: the scroller's content is at least as high as its view.
        var host = new Grid { MinHeight = h > 0 ? h : 0 };
        host.Children.Add(built);
        _slideScroll.Content = host;
        _slideScroll.ChangeView(null, 0, null, true);
        // The arrows stay at every size: the only way on that a reader sees (a click on either half,
        // a swipe and the arrow keys work too).
        bool compact = _density == Density.Compact;
        _frame.Padding = new Thickness(compact ? Space.S : Space.L);
        _frame.RowSpacing = compact ? Space.S : Space.L;
    }

    private void Step(int by)
    {
        int to = _index + by;
        if (to < 0 || to >= _slides.Count) return;
        Go(to); // a manual change restarts the slide's time; a paused deck stays paused
    }

    private void Tick()
    {
        if (_slides.Count == 0 || _paused) return;
        _elapsed += _timer.Interval.TotalSeconds;
        double length = _slides[_index].Layout == "text" ? TextSeconds : SlideSeconds;
        if (_elapsed >= length && _index < _slides.Count - 1) Go(_index + 1);
        else ShowProgress();
    }

    // Each chapter's segment: full before the current one, filling slide by slide in it.
    private void ShowProgress()
    {
        double length = _slides[_index].Layout == "text" ? TextSeconds : SlideSeconds;
        for (int c = 0; c < _chapters.Count; c++)
        {
            int start = _chapters[c], end = c + 1 < _chapters.Count ? _chapters[c + 1] : _slides.Count;
            double v = _index >= end ? 1 : _index < start ? 0 : (_index - start + Math.Min(1, _elapsed / length)) / (end - start);
            ((ProgressBar)_segments.Children[c]).Value = v;
        }
    }

    private void TogglePause()
    {
        _paused = !_paused;
        ShowPause();
    }

    private void ShowPause()
    {
        ((FontIcon)_pause.Content).Glyph = _paused ? Icons.Play : Icons.Pause;
        string text = DeezerCore.Text(_paused ? "recapPlay" : "recapPause");
        ToolTipService.SetToolTip(_pause, text);
        AutomationProperties.SetName(_pause, text);
    }

    private void ToggleMute()
    {
        _muted = !_muted;
        bool m = _muted;
        Engine.Post(() => DeezerCore.DZSetRecapMuted(m ? 1 : 0));
        ShowMute();
        if (_audio != null) _audio.IsMuted = _muted;
    }

    private void ShowMute()
    {
        ((FontIcon)_mute.Content).Glyph = _muted ? Icons.Mute : Icons.Volume;
        string text = DeezerCore.Text(_muted ? "recapUnmute" : "recapMute");
        ToolTipService.SetToolTip(_mute, text);
        AutomationProperties.SetName(_mute, text);
    }

    private void OnKey(object sender, KeyRoutedEventArgs e)
    {
        bool rtl = _slide.FlowDirection == FlowDirection.RightToLeft;
        switch (e.Key)
        {
            case VirtualKey.Space: TogglePause(); break;
            case VirtualKey.Right: Step(rtl ? -1 : 1); break;
            case VirtualKey.Left: Step(rtl ? 1 : -1); break;
            case VirtualKey.Escape: Nav.Back(); break;
            default: return;
        }
        e.Handled = true;
    }

    // The slide's music: its track's preview from the moment it shows, looping while it stays; the
    // same track on the next slide keeps playing; half volume, as Deezer's story plays it.
    private async void PlaySound(string sound)
    {
        if (sound == _sound) return;
        StopSound();
        _sound = sound;
        if (sound.Length == 0) return;
        int seq = ++_soundSeq;
        string url = await Task.Run(() => DeezerCore.RecapSound(sound));
        if (seq != _soundSeq || url.Length == 0 || !Uri.TryCreate(url, UriKind.Absolute, out var u)) return;
        _audio = new MediaPlayer { Source = MediaSource.CreateFromUri(u), IsLoopingEnabled = true, Volume = 0.5, IsMuted = _muted, AudioCategory = MediaPlayerAudioCategory.Media };
        _audio.CommandManager.IsEnabled = false; // not the app's media session
        _audio.Play();
    }

    private void StopSound()
    {
        _soundSeq++;
        _sound = "";
        _audio?.Pause();
        _audio?.Dispose();
        _audio = null;
    }

    private static void DoShare(SlideShare share)
    {
        if (Uri.TryCreate(share.Link, UriKind.Absolute, out var u)) ShareSheet.ShowLink(Loc.S("Recap_Title"), u, share.Message);
        else
        {
            var data = new Windows.ApplicationModel.DataTransfer.DataPackage();
            data.SetText(share.Message);
            Windows.ApplicationModel.DataTransfer.Clipboard.SetContent(data);
            Toast.Show(InfoBarSeverity.Success, DeezerCore.Text("recapLinkCopied"), "");
        }
    }

    private static void DoOpen(SlideOpen open) => ChannelView.OpenLink(open.Kind, open.Id, open.Link);

    internal static async void OpenWeb(string link)
    {
        if (Uri.TryCreate(link, UriKind.Absolute, out var u) && u.Scheme == Uri.UriSchemeHttps) await Launcher.LaunchUriAsync(u);
    }

    private static bool IsInButton(DependencyObject d)
    {
        for (var e = d; e != null; e = VisualTreeHelper.GetParent(e))
            if (e is Microsoft.UI.Xaml.Controls.Primitives.ButtonBase) return true;
        return false;
    }

    // The banner for the story: in the Library with Close for this year, on Stats without (Stats
    // shows it while the story is there). Null when there is none.
    public static async Task<FrameworkElement?> Banner(bool closable = true)
    {
        // Closed in the Library, it stays on Stats while Deezer has the story.
        if (!await Task.Run(() => closable ? PageReads.RecapBanner() : PageReads.Recap().Available)) return null;
        return Discover.Banner(Icons.Recap, Loc.S("Recap_Title"), Loc.S("Recap_Banner"), Open,
            closable ? () => Engine.Post(DeezerCore.DZDismissRecapBanner) : null);
    }
}

internal sealed record MonthArg(int Year, int Month);

// A month of My Deezer Month: its sections, one scrolling page.
internal sealed class MonthView : View
{
    private readonly StackPanel _sections = new() { Spacing = Space.XXL };
    private readonly StateView _state;
    private readonly ScrollViewer _page;
    private MonthArg _month = new(0, 0);

    public override FrameworkElement Root => _state.Root;
    public override ScrollViewer? Scroller => _page;

    public MonthView()
    {
        _page = Ui.Page(Size.ReadingMax, _sections);
        _state = new StateView(_page, SkeletonShape.Page);
        _page.SizeChanged += (_, e) =>
        {
            if (_shown != null && Slides.DensityFor(Math.Min(e.NewSize.Width, Size.ReadingMax), 800) != _density) Fill();
        };
    }

    public static void Open(int year, int month) => App.Navigator.Push<MonthView>(new MonthArg(year, month));

    public override async void Show(object? arg, bool isBack)
    {
        if (arg is MonthArg m) _month = m;
        var ct = Ct;
        _state.ShowLoading();
        var (year, month) = _month;
        var page = await Task.Run(() => DeezerCore.RecapMonth(year, month));
        if (ct.IsCancellationRequested) return;
        if (page.Error.Length > 0 || page.Sections.Count == 0)
        {
            AppLog.Write("my deezer month (" + page.Kind + "): " + page.Error);
            string web = page.Web.Length > 0 ? page.Web : "https://www.deezer.com/";
            if (page.Kind is "network" or "server") _state.ShowError(DeezerCore.Text("errornone"), () => Show(arg, false));
            else _state.ShowEmpty(Icons.Recap, DeezerCore.Text("errornone"), DeezerCore.Text("recapOpenWeb"), () => YearView.OpenWeb(web));
            return;
        }
        _shown = page;
        Fill();
        _state.ShowContent();
    }

    private MonthPage? _shown;
    private Density _density = Density.Wide;

    // The sections laid out for the page's width (a month page scrolls, so only the width counts).
    private void Fill()
    {
        if (_shown is not { } page) return;
        double w = _page.ActualWidth > 0 ? Math.Min(_page.ActualWidth, Size.ReadingMax) : Size.ReadingMax;
        _density = Slides.DensityFor(w, 800);
        _sections.Children.Clear();
        _sections.Children.Add(Ui.PageTitle(Discover.MonthName(page.Month) + " " + page.Year.ToString(CultureInfo.CurrentCulture)));
        foreach (var s in page.Sections)
        {
            var section = new StackPanel { Spacing = Space.M };
            if (s.Heading.Length > 0) section.Children.Add(Ui.Text(s.Heading, TextKind.SectionTitle));
            section.Children.Add(Slides.Build(s with { Title = s.Heading.Length == 0 ? "" : s.Title }, large: false, (r, i) => OnRow(s, r), _density, w, page.Year));
            if (s.Tracks.Count > 0)
                section.Children.Add(Ui.Button(DeezerCore.Text("recapPlay"), () => Player.Play(s.Tracks, 0, ListenContext.None), Icons.Play, accent: true));
            _sections.Children.Add(section);
        }
        _state.ShowContent();
    }

    // A track row plays from its section's tracks; an artist row opens the artist.
    private void OnRow(Slide s, SlideRow r)
    {
        if (r.Kind == "artist") { Discover.OpenItem("artist", r.Id, r.Title, r.Picture); return; }
        var tracks = s.Rows.Where(x => x.Track != null).Select(x => x.Track!).ToList();
        int at = tracks.FindIndex(t => t.Id == r.Id);
        if (at >= 0) Player.Play(tracks, at, ListenContext.None);
    }

    public override bool SameArg(object? shown, object? arg) => Equals(shown, arg);
}

// textfit: every language, at the window's minimum and default size and at text scale 100 % and
// 150 %, over the pages (signed in and out, stand-in data with long titles), the pane open and as a
// rail, the player bar, the queue pane, the account flyout and a toast. A line is WRONG when a text
// is cut with no tooltip or scrolling, is clipped with no ellipsis, a control was given less room
// than it needs, an element lies outside the window, content taller than its viewport does not
// scroll, a text is the en-US catalog string (or the framework's English) where the language's
// catalog has another, or, in Arabic and Hebrew, a row is not mirrored. One total per language.

using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Xml.Linq;
using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Controls.Primitives;
using Microsoft.UI.Xaml.Media;
using WPoint = Windows.Foundation.Point;
using WSize = Windows.Foundation.Size;

namespace PurpleDisc;

internal static partial class Harness
{
    // Words the framework's controls bring in the system's language; in another language they are
    // WRONG unless the language's catalog has the same word.
    private static readonly string[] s_frameworkWords = ["Settings", "On", "Off", "Close", "Cancel", "OK", "Search", "Back", "More", "Open Navigation", "Close Navigation", "Dismiss", "Clear", "Collapse", "Expand", "Navigation"];

    private const string Long = "An Extraordinarily Long Title That Keeps Going — Live at the Royal Albert Hall (Remastered Deluxe Edition 2026)";

    private static async Task TestTextFit()
    {
        var en = Catalog("en-US");
        var enValues = en.Values.ToHashSet();
        var tracks = Enumerable.Range(0, 12).Select(i => new Track { Id = "tf" + i, Name = i % 3 == 0 ? Long : "Tune " + i, ArtistLine = i % 2 == 0 ? "A Band With An Unusually Long Name And Friends" : "Somebody", AlbumName = Long, DurationMs = 200000 }).ToList();
        var albums = Enumerable.Range(0, 8).Select(i => new Album { Id = "tfa" + i, Name = i == 0 ? Long : "Record " + i }).ToList();
        var artists = Enumerable.Range(0, 8).Select(i => new ArtistInfo { Id = "tfr" + i, Name = i == 0 ? Long : "Singer " + i }).ToList();
        var playlists = Enumerable.Range(0, 8).Select(i => new Playlist { Id = "tfp" + i, Name = i == 0 ? Long : "Mix " + i, TrackCount = i }).ToList();
        Seed(Library.HomeKey, new HomeReply { TopTracks = tracks, Playlists = playlists });
        Seed(Library.ChartsKey, new CatalogReply { Tracks = tracks, Albums = albums, Artists = artists, Playlists = playlists });
        Seed(Library.PlaylistsKey, new PlaylistsReply { Playlists = playlists });
        Seed(Library.LikedKey, new TracksReply { Tracks = tracks });
        Seed(Library.Key("artist", "tfx"), new ArtistProfile { Artist = new ArtistInfo { Id = "tfx", Name = Long }, Top = tracks, Albums = albums, Related = artists });
        Seed(Library.Key("playlist", "tfp0"), new TracksReply { Tracks = tracks });

        // Every style Ui can ask for: each text kind, each icon size plain and accent.
        var styles = new List<string>();
        foreach (var kind in Enum.GetValues<TextKind>())
            try { if (Ui.TextStyle(kind) == null) styles.Add(kind.ToString()); } catch (Exception ex) { styles.Add($"{kind} ({ex.GetType().Name})"); }
        foreach (var size in Enum.GetValues<IconSize>())
            foreach (bool accent in new[] { false, true })
                try { Ui.Icon(Icons.Home, size, accent); } catch (Exception ex) { styles.Add($"icon {size}{(accent ? " accent" : "")} ({ex.GetType().Name})"); }
        foreach (var s in styles) Log($"WRONG textfit style missing: {s}");
        Log($"textfit styles: {styles.Count} missing");

        var totals = new List<string>();
        // run.ps1 -Lang names some languages; all of them otherwise.
        var only = (Environment.GetEnvironmentVariable("HARNESS_LANG") ?? "").Split(',', StringSplitOptions.RemoveEmptyEntries);
        foreach (var (tag, _) in Loc.Languages)
        {
            if (tag.Length == 0 || only.Length > 0 && !only.Contains(tag)) continue;
            Loc.SetLanguage(tag);
            var mine = Catalog(tag);
            var mineValues = mine.Values.ToHashSet();
            var wrongs = new SortedSet<string>();
            foreach (var (w, h) in new[] { (480.0, 640.0), (1200.0, 800.0) })
                foreach (double scale in new[] { 1.0, 1.5 })
                    foreach (var (name, make) in Surfaces(tracks, albums, artists, playlists))
                    {
                        FrameworkElement root;
                        int unhandled = Unhandled;
                        Log($"  textfit {tag} {name} {w:0}x{h:0} {scale * 100:0}%");
                        try { root = make(); }
                        catch (Exception ex) { wrongs.Add($"{name}: not built ({ex.GetType().Name}: {ex.Message})"); continue; }
                        root.FlowDirection = Loc.FlowDirection;
                        await Host(root, w, h);
                        await Settle(200);
                        if (scale != 1) { Scale(root, scale); await Settle(150); }
                        await Drained();
                        try
                        {
                            foreach (var wrong in Check(root, w, h, tag, en, enValues, mineValues))
                                wrongs.Add($"{name} {w:0}x{h:0} {scale * 100:0}%: {wrong}");
                        }
                        catch (Exception ex) { wrongs.Add($"{name} {w:0}x{h:0} {scale * 100:0}%: not checked ({ex.GetType().Name}: {ex.Message})"); }
                        if (scale == 1 && w == 1200 && tag is "sq-AL" or "he-IL" or "ru-RU" or "hi-IN" or "de-DE" && name is "Favorites" or "Settings" or "Account flyout" or "Pane")
                            await Shot(s_box, $"textfit-{tag}-{name.Replace(' ', '-')}");
                        if (Unhandled > unhandled) wrongs.Add($"{name} {w:0}x{h:0} {scale * 100:0}%: an exception in its Show");
                        if (root.Tag is View v) v.Leave();
                    }
            foreach (var wrong in wrongs) Log($"WRONG textfit {tag} {wrong}");
            totals.Add($"{tag} {wrongs.Count}");
        }
        Loc.SetLanguage("en-US");
        Log("textfit totals: " + string.Join(", ", totals) + (styles.Count == 0 && totals.All(t => t.EndsWith(" 0")) ? " -> ok" : ""));
    }

    // Each surface, built anew in the current language; a page's view rides in Tag for Leave.
    private static IEnumerable<(string Name, Func<FrameworkElement> Make)> Surfaces(List<Track> tracks, List<Album> albums, List<ArtistInfo> artists, List<Playlist> playlists)
    {
        FrameworkElement Page(View v, object? arg, bool signedIn, Action<View>? fill = null)
        {
            App.Session.SignedIn = signedIn;
            v.Enter(arg, false, null);
            fill?.Invoke(v);
            v.Root.Tag = v;
            return v.Root;
        }
        yield return ("Home", () => Page(new HomeView(), null, true));
        yield return ("Charts", () => Page(new ChartsView(), null, true));
        yield return ("Favorites", () => Page(new PlaylistsView(), null, true));
        yield return ("Liked", () => Page(new CollectionView(), Collection.Liked, true));
        yield return ("Playlist", () => Page(new CollectionView(), Collection.Of(playlists[0]), true));
        yield return ("Artist", () => Page(new ArtistView(), "tfx", true));
        yield return ("Search", () => Page(new SearchView(), null, true, v =>
        {
            var s = (SearchView)v;
            s._title.Text = Loc.Format("Search_TitleFormat", Long);
            s._result = new CatalogReply { Tracks = tracks, Albums = albums, Artists = artists, Playlists = playlists };
            s._query = Long;
            s.ApplyFilter();
        }));
        yield return ("Recent", () => Page(new RecentView(), null, true, v => { var r = (RecentView)v; r._recent.SetItems(tracks); r._state.ShowContent(); }));
        yield return ("Offline", () => Page(new OfflineView(), null, true));
        yield return ("Settings", () => Page(new SettingsView(), null, true));
        yield return ("Settings signed out", () => Page(new SettingsView(), null, false));
        yield return ("Equalizer", () => Page(new EqualizerView(), null, true));
        yield return ("Sign in", () => Page(new SignInView(), null, false));
        yield return ("Track", () => Page(new TrackView(), null, true, v =>
        {
            var t = (TrackView)v;
            t._track = tracks[0];
            t.Fill(new TrackInfo { Id = "tf0", Title = Long, Artists = [new TrackArtist { Id = "27", Name = "A Band With An Unusually Long Name", Role = "main" }], Album = new TrackAlbum { Id = "3", Title = Long, Label = Long, Genres = ["Electronic"] }, DurationMs = 224000 });
        }));
        yield return ("Pane", () =>
        {
            App.Session.SignedIn = true;
            var pane = new NavPane(App.Navigator);
            pane.View.PaneDisplayMode = NavigationViewPaneDisplayMode.Left;
            pane.View.Content = new Grid();
            return pane.View;
        });
        yield return ("Rail", () =>
        {
            var pane = new NavPane(App.Navigator);
            pane.View.PaneDisplayMode = NavigationViewPaneDisplayMode.LeftCompact;
            pane.View.Content = new Grid();
            return pane.View;
        });
        yield return ("Player bar", () =>
        {
            App.Player.Current = tracks[0];
            var bar = new PlayerBar(DispatcherQueue.GetForCurrentThread());
            bar.RenderTrack();
            bar.Root.VerticalAlignment = VerticalAlignment.Bottom;
            return bar.Root;
        });
        yield return ("Account flyout", () =>
        {
            var button = AccountPanel.TitleBarButton();
            var panel = (FrameworkElement)((Flyout)button.Flyout).Content;
            panel.VerticalAlignment = VerticalAlignment.Top;
            panel.HorizontalAlignment = HorizontalAlignment.Left;
            return new Border { Child = panel };
        });
        yield return ("Toast", () =>
        {
            var bar = new InfoBar { IsOpen = true, IsClosable = true, Severity = InfoBarSeverity.Error, Title = Loc.S("Error_Unhandled"), Message = Long, CloseButtonStyle = Ui.CloseButtonStyle(), VerticalAlignment = VerticalAlignment.Top };
            return bar;
        });
    }

    // Work queued at Low priority (a cut label moving into its MarqueeText, Labels.Scrolls) has run,
    // and the layout it changed has settled: twice, as the second layout may cut another label.
    private static async Task Drained()
    {
        for (int i = 0; i < 2; i++)
        {
            var done = new TaskCompletionSource();
            DispatcherQueue.GetForCurrentThread().TryEnqueue(DispatcherQueuePriority.Low, () => done.SetResult());
            await done.Task;
            s_canvas.UpdateLayout();
        }
    }

    // Text scale: every text and control's font grows by `scale`, as Windows' Text size does.
    private static void Scale(FrameworkElement root, double scale)
    {
        foreach (var e in Descendants<DependencyObject>(root).Prepend(root))
        {
            if (e is TextBlock t) t.FontSize *= scale;
            else if (e is Control c) c.FontSize *= scale;
        }
    }

    private static IEnumerable<string> Check(FrameworkElement root, double w, double h, string tag, Dictionary<string, string> en, HashSet<string> enValues, HashSet<string> mine)
    {
        bool english = tag == "en-US";
        var all = Descendants<FrameworkElement>(root).Prepend(root).Where(e => Shown(e) == "visible" && e.ActualWidth > 0 && !Parked(e, root)).ToList();
        foreach (var e in all)
        {
            string what = Describe(e);
            if (e is TextBlock t && t.Text.Length > 0)
            {
                if (t.TextWrapping == TextWrapping.NoWrap && t.TextTrimming == TextTrimming.None && Natural(t) > t.ActualWidth + 1)
                    yield return $"{what} clipped with no ellipsis ({Natural(t):0} in {t.ActualWidth:0}; {Around(t)})";
                if (t.IsTextTrimmed && !Reachable(t))
                    yield return $"{what} cut with no tooltip ({Natural(t):0} in {t.ActualWidth:0})";
                if (!english && enValues.Contains(t.Text) && !mine.Contains(t.Text))
                    yield return $"{what} is the English catalog text";
                if (!english && s_frameworkWords.Contains(t.Text) && !mine.Contains(t.Text))
                    yield return $"{what} is the framework's English";
            }
            if (e is ButtonBase or ToggleSwitch or ComboBox or TextBox)
            {
                double need = e.DesiredSize.Width - e.Margin.Left - e.Margin.Right;
                if (need > e.ActualWidth + 1 && !InScroller(e))
                    yield return $"{what} given {e.ActualWidth:0} of the {need:0} it needs";
            }
            if (e is TextBlock or ButtonBase && !InScroller(e) && !InPopup(e))
            {
                var at = e.TransformToVisual(root).TransformPoint(default);
                if (at.X < -1 || at.X + e.ActualWidth > w + 1)
                    yield return $"{what} outside the window ({at.X:0} to {at.X + e.ActualWidth:0} of {w:0})";
            }
            // Buttons side by side in one pair (two star columns) are the same size.
            if ((e is EqualPair || e is Grid { ColumnDefinitions.Count: 2 } g2 && g2.ColumnDefinitions.All(c => c.Width.IsStar)) && e is Panel pair
                && pair.Children.OfType<ButtonBase>().Where(c => Shown(c) == "visible").ToList() is [var p, var q]
                && (e is EqualPair || Grid.GetRow(p) == Grid.GetRow(q) && Grid.GetColumn(p) != Grid.GetColumn(q))
                && (Math.Abs(p.ActualWidth - q.ActualWidth) > 1 || Math.Abs(p.ActualHeight - q.ActualHeight) > 1))
                yield return $"{Describe(p)} and {Describe(q)} side by side at {p.ActualWidth:0}x{p.ActualHeight:0} and {q.ActualWidth:0}x{q.ActualHeight:0}";
            if (Loc.IsRtl && e is Panel && e.FlowDirection == FlowDirection.LeftToRight && VisualTreeHelper.GetParent(e) is FrameworkElement { FlowDirection: FlowDirection.RightToLeft })
                yield return $"{what} not mirrored";
        }
        if (root is not ScrollViewer && root is not NavigationView && !Descendants<ScrollViewer>(root).Any(s => s.ActualHeight > 0 && Shown(s) == "visible"))
        {
            root.Measure(new WSize(w, double.PositiveInfinity));
            if (root.DesiredSize.Height > h + 1) yield return $"{Describe(root)} {root.DesiredSize.Height:0} tall in {h:0} and nothing scrolls";
        }
    }

    // A tile a list keeps for reuse waits 10,000 px off the page, laid out no more.
    private static bool Parked(FrameworkElement e, FrameworkElement root) => e.TransformToVisual(root).TransformPoint(default).X < -5000;

    // Where an element sits, for a finding with no text to know it by (an icon's glyph by its code).
    private static string Around(TextBlock t)
    {
        var parts = new List<string> { t.Text.Length == 1 && t.Text[0] >= 0xE000 ? $"U+{(int)t.Text[0]:X4}" : "text" };
        DependencyObject? d = VisualTreeHelper.GetParent(t);
        for (int i = 0; i < 6 && d != null; i++, d = VisualTreeHelper.GetParent(d)) parts.Add(d.GetType().Name);
        return string.Join(" < ", parts);
    }

    // The text's width on one line.
    private static double Natural(TextBlock t)
    {
        var m = new TextBlock { Text = t.Text, FontSize = t.FontSize, FontFamily = t.FontFamily, FontWeight = t.FontWeight, FontStyle = t.FontStyle, CharacterSpacing = t.CharacterSpacing };
        m.Measure(new WSize(double.PositiveInfinity, double.PositiveInfinity));
        return m.DesiredSize.Width;
    }

    // The full text of a cut label can be had: a tooltip on it or on an element around it, or it
    // scrolls (MarqueeText).
    private static bool Reachable(TextBlock t)
    {
        DependencyObject? d = t;
        for (int i = 0; i < 5 && d != null; i++, d = VisualTreeHelper.GetParent(d))
        {
            if (d is MarqueeText) return true;
            if (ToolTipService.GetToolTip(d) is { } tip && (tip is string s ? s.Contains(t.Text) || t.Text.StartsWith(s) : tip is TextBlock tb && tb.Text.Contains(t.Text) || tip is ToolTip)) return true;
        }
        return false;
    }

    private static bool InScroller(DependencyObject e)
    {
        for (var d = VisualTreeHelper.GetParent(e); d != null; d = VisualTreeHelper.GetParent(d))
            if (d is ScrollViewer { HorizontalScrollBarVisibility: not ScrollBarVisibility.Disabled } or ScrollPresenter) return true;
        return false;
    }

    private static bool InPopup(DependencyObject e)
    {
        for (var d = VisualTreeHelper.GetParent(e); d != null; d = VisualTreeHelper.GetParent(d))
            if (d is Popup) return true;
        return false;
    }

    private static string Describe(FrameworkElement e)
    {
        string text = e switch
        {
            TextBlock t => t.Text,
            ContentControl { Content: string s } => s,
            _ => Microsoft.UI.Xaml.Automation.AutomationProperties.GetName(e),
        };
        if (text.Length > 40) text = text[..40] + "…";
        return $"{e.GetType().Name}{(e.Name.Length > 0 ? "#" + e.Name : "")} '{text}'";
    }

    // A language's resw values by key, read from the app's sources.
    private static Dictionary<string, string> Catalog(string tag)
    {
        var dir = AppContext.BaseDirectory;
        while (dir != null && !Directory.Exists(Path.Combine(dir, "gui", "windows", "Strings"))) dir = Path.GetDirectoryName(dir);
        if (dir == null)
        {
            Harness.Log("textfit: the Strings folder was not found WRONG");
            return [];
        }
        var path = Path.Combine(dir, "gui", "windows", "Strings", tag, "Resources.resw");
        if (!File.Exists(path))
        {
            Harness.Log($"textfit: {tag} has no Resources.resw WRONG");
            return [];
        }
        return XDocument.Load(path).Root!.Elements("data")
            .ToDictionary(d => (string)d.Attribute("name")!, d => (string?)d.Element("value") ?? "");
    }
}

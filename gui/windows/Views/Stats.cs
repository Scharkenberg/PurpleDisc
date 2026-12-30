// Listening stats over a period (the engine's DZStatsJSON, read when the page opens or the period
// changes): the time, the top tracks, artists and albums, and plays by weekday and by hour.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Shapes;

namespace PurpleDisc;

internal sealed class StatsView : View
{
    private static readonly string[] Periods = ["4w", "6m", "year", "all"];
    private readonly SelectorBar _periods = new();
    private readonly TextBlock _time = Ui.Text("", TextKind.SectionTitle);
    private readonly TrackList _tracks = new() { Context = new("history_song", "") };
    private readonly TileGrid<ArtistStat> _artists = new(
        a => new TileData(a.Artist, Loc.Plural("Plays", a.Plays), a.PictureUrl, Round: true),
        a => Nav.Push<SearchView>(a.Artist));
    private readonly TileGrid<AlbumStat> _albums = new(
        a => new TileData(a.Album, a.Artist, a.ArtworkUrl),
        a =>
        {
            if (a.AlbumId.Length > 0) CollectionView.Open(new Collection(CollectionKind.Album, a.AlbumId, a.Album, a.Artist, a.ArtworkUrl));
            else Nav.Push<SearchView>(a.Album);
        });
    private readonly Grid _weekdays = new(), _hours = new();
    private readonly Section _artistsSection, _albumsSection;
    private readonly StateView _state;
    private readonly ScrollViewer _scroller;
    private readonly ContentControl _recap = new() { HorizontalContentAlignment = HorizontalAlignment.Stretch };

    public override ScrollViewer? Scroller => _scroller;

    public StatsView()
    {
        foreach (var key in new[] { "Stats_Period4w", "Stats_Period6m", "Stats_PeriodYear", "Stats_PeriodAll" })
            _periods.Items.Add(new SelectorBarItem { Text = Loc.S(key) });
        _periods.SelectedItem = _periods.Items[0];
        _periods.SelectionChanged += (_, _) => Show(null, false);
        _artistsSection = Section.Tiles("Section_TopArtists", _artists, 1);
        _albumsSection = Section.Tiles("Stats_TopAlbums", _albums, 1);
        var time = Ui.Stack(0, _time, Ui.Text(Loc.S("Stats_Time"), TextKind.SecondaryCaption));
        var content = Section.Stack(time,
            new Section("Section_TopTracks", _tracks.Root).Root,
            _artistsSection.Root,
            _albumsSection.Root,
            new Section("Stats_ByWeekday", _weekdays).Root,
            new Section("Stats_ByHour", _hours).Root);
        _state = new StateView(content, SkeletonShape.Rows, inset: false);
        _scroller = Ui.Page(Ui.PageTitle(Loc.S("Stats_Title"), Ui.Button(Loc.S("History_Export"), ExportHistory, Icons.Share)), _recap, _periods, _state.Root);
    }

    // The whole local history as a CSV file where the user saves it.
    private static async void ExportHistory()
    {
        string csv = await Task.Run(DeezerCore.HistoryCsv);
        if (csv.Length == 0) return;
        var picker = new Windows.Storage.Pickers.FileSavePicker { SuggestedFileName = "purple-disc-history" };
        picker.FileTypeChoices.Add("CSV", [".csv"]);
        WinRT.Interop.InitializeWithWindow.Initialize(picker, App.WindowHandle);
        Windows.Storage.StorageFile? file;
        try { file = await picker.PickSaveFileAsync(); }
        catch (Exception ex)
        {
            AppLog.Write("export picker: " + ex.Message);
            return;
        }
        if (file != null) await Windows.Storage.FileIO.WriteTextAsync(file, csv);
    }

    public override async void Show(object? arg, bool isBack)
    {
        var ct = Ct;
        // My Deezer Year, while Deezer has a story.
        if (_recap.Content == null) LoadRecap();
        string period = Selected();
        _state.ShowLoading();
        var s = await Task.Run(() => DeezerCore.Stats(period));
        if (ct.IsCancellationRequested || period != Selected()) return; // another period was picked meanwhile
        _time.Text = Loc.Format("Duration_HoursMinutesFormat", s.Seconds / 3600, s.Seconds % 3600 / 60);
        _tracks.SetItems(s.Tracks.Select(t => new Track
        {
            Id = t.TrackId,
            Name = t.Title,
            ArtistLine = t.Artist.Length == 0 ? Loc.Plural("Plays", t.Plays) : t.Artist + " · " + Loc.Plural("Plays", t.Plays),
            AlbumName = t.Album,
            AlbumId = t.AlbumId,
            ArtworkUrl = t.ArtworkUrl,
            DurationMs = t.DurationMs,
        }).ToList());
        _artists.SetItems(s.Artists);
        _albums.SetItems(s.Albums);
        var days = Loc.Culture.DateTimeFormat.AbbreviatedDayNames;
        Bars(_weekdays, s.Weekdays, i => days[(i + 1) % 7]);
        Bars(_hours, s.Hours, i => i % 6 == 0 ? i.ToString(Loc.Culture) : "");
        if (s.Seconds == 0) _state.ShowEmpty(Icons.Stats, Loc.S("Stats_Empty"));
        else _state.ShowContent();
        ContentReady();
        // The artists' pictures not looked up before arrive with a second read (the network's).
        if (s.Artists.Any(a => a.PictureUrl.Length == 0))
        {
            var artists = await Task.Run(() => DeezerCore.StatsArtists(period));
            if (!ct.IsCancellationRequested && period == Selected()) _artists.Update(artists);
        }
    }

    private string Selected() => Periods[Math.Max(0, _periods.Items.IndexOf(_periods.SelectedItem))];

    // The Library's banner, without Close, while Deezer has the story.
    private async void LoadRecap()
    {
        if (await YearView.Banner(closable: false) is { } banner)
        {
            banner.Margin = Pad.Header;
            _recap.Content ??= banner;
        }
    }

    // One bar per count, as tall as its share of the largest, with its label under it.
    private static void Bars(Grid grid, IReadOnlyList<int> counts, Func<int, string> label)
    {
        grid.Children.Clear();
        grid.ColumnDefinitions.Clear();
        grid.RowDefinitions.Clear();
        grid.RowDefinitions.Add(new RowDefinition { Height = new GridLength(Size.StatsBars) });
        grid.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        grid.ColumnSpacing = Space.XS;
        int max = Math.Max(1, counts.DefaultIfEmpty(0).Max());
        for (int i = 0; i < counts.Count; i++)
        {
            grid.ColumnDefinitions.Add(new ColumnDefinition());
            var bar = new Rectangle { Style = Ui.Styles.AccentBar, Height = Size.StatsBars * counts[i] / max };
            ToolTipService.SetToolTip(bar, Loc.Plural("Plays", counts[i]));
            var text = Ui.Text(label(i), TextKind.SecondaryCaption);
            // The count is said with its column's label (the tooltip alone reaches no screen reader).
            string said = label(i) is { Length: > 0 } l ? l + ", " + Loc.Plural("Plays", counts[i]) : Loc.Plural("Plays", counts[i]);
            Microsoft.UI.Xaml.Automation.AutomationProperties.SetName(text, said);
            text.HorizontalAlignment = HorizontalAlignment.Center;
            Grid.SetColumn(bar, i);
            Grid.SetColumn(text, i);
            Grid.SetRow(text, 1);
            grid.Children.Add(bar);
            grid.Children.Add(text);
        }
    }
}

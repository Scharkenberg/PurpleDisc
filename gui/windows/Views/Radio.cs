// Live radio: the favorite stations (kept on this device) first, then Deezer's rows of stations
// for the account's country. A station plays when opened; its row becomes the queue.

using System.Collections.Generic;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class RadioView : View
{
    private readonly StackPanel _rows = Section.Stack();
    private readonly ScrollViewer _scroller;
    private readonly StateView _state;

    public override ScrollViewer? Scroller => _scroller;

    public RadioView()
    {
        _state = new StateView(_rows, SkeletonShape.Page, inset: false);
        _scroller = Ui.Page(Ui.PageTitle(Loc.S("Nav_Radio")), _state.Root);
    }

    public override async void Show(object? arg, bool isBack)
    {
        if (await LoadAsync<RadioReply>(Library.RadioKey, _state) is not { } radio) return;
        if (!Same(radio)) Fill(radio);
        _state.ShowResult(radio.Favorites.Count + radio.Sections.Count == 0, radio.Error, () => Show(null, false), Icons.Radio, Loc.S("Empty_Radio"), radio.Kind);
        if (!isBack) _scroller.ChangeView(null, 0, null, disableAnimation: true);
        ContentReady();
    }

    // A favorite added or removed elsewhere: the page reads the list again, where it is.
    protected override void OnLibraryChanged(string key)
    {
        if (key == Library.RadioKey) Show(null, isBack: true);
    }

    // One grid per section, kept while the sections' titles stay: a favorite added or removed
    // updates the grids in place (TileGrid.Update), no new grids.
    private readonly List<Row> _sections = new();

    private sealed class Row
    {
        public string Title = "";
        public IReadOnlyList<Station> Stations = [];
        public TileGrid<Station>? Grid;
    }

    private void Fill(RadioReply radio)
    {
        var wanted = new List<(string Title, IReadOnlyList<Station> Stations)> { (Loc.S("Radio_Favorites"), radio.Favorites) };
        foreach (var s in radio.Sections) wanted.Add((s.Title, s.Stations));
        bool same = _sections.Count == wanted.Count;
        for (int i = 0; same && i < wanted.Count; i++) same = _sections[i].Title == wanted[i].Title;
        if (!same)
        {
            _rows.Children.Clear();
            _sections.Clear();
            foreach (var (title, _) in wanted)
            {
                var row = new Row { Title = title };
                row.Grid = TileGrids.Stations(() => row.Stations);
                // Hidden while empty (Section.TilesTitled follows the grid's count).
                _rows.Children.Add(Section.TilesTitled(title, row.Grid, Count.TileRows).Root);
                _sections.Add(row);
            }
        }
        for (int i = 0; i < wanted.Count; i++)
        {
            _sections[i].Stations = wanted[i].Stations;
            if (same) _sections[i].Grid!.Update(wanted[i].Stations);
            else _sections[i].Grid!.SetItems(wanted[i].Stations);
        }
    }
}

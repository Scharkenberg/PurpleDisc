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

    public override FrameworkElement Root => _scroller;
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
        _state.ShowResult(radio.Favorites.Count + radio.Sections.Count == 0, radio.Error, () => Show(null, false), Icons.Radio, Loc.S("Empty_Radio"));
        if (!isBack) _scroller.ChangeView(null, 0, null, disableAnimation: true);
        ContentReady();
    }

    // A favorite added or removed elsewhere: the page reads the list again, where it is.
    protected override void OnLibraryChanged(string key)
    {
        if (key == Library.RadioKey) Show(null, isBack: true);
    }

    private void Fill(RadioReply radio)
    {
        _rows.Children.Clear();
        Add(Loc.S("Radio_Favorites"), radio.Favorites);
        foreach (var s in radio.Sections) Add(s.Title, s.Stations);
    }

    private void Add(string title, IReadOnlyList<Station> stations)
    {
        if (stations.Count == 0) return;
        var grid = TileGrids.Stations(() => stations);
        var section = Section.TilesTitled(title, grid, Count.TileRows);
        grid.SetItems(stations);
        _rows.Children.Add(section.Root);
    }
}

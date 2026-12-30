// This PC's listening history: the recent plays with a filter and a sort (the engine's), and the
// way to the listening stats.

using System.Collections.Generic;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class RecentView : View
{
    internal readonly TrackList _recent = new() { Context = new("history_song", "") };
    private readonly ListControls<Track> _controls;
    private readonly ScrollViewer _scroller;
    internal readonly StateView _state;
    private IReadOnlyList<Track> _all = [];
    private (int Count, string Newest) _shown;

    public override ScrollViewer? Scroller => _scroller;

    public RecentView()
    {
        _controls = new("history", null, ListControls<Track>.TrackSorts) { Engine = (rows, text, sort) => ListControls<Track>.InOrder(rows, DeezerCore.FilterIds("history", text, sort), t => t.Id) };
        _controls.Changed += ShowRows;
        _controls.Root.Margin = Pad.Header;
        var stats = Ui.Button(Loc.S("Stats_Title"), () => Nav.Push<StatsView>(), Icons.Stats);
        _state = new StateView(Ui.Stack(0, _controls.Root, _recent.Root), SkeletonShape.Rows, inset: false);
        _scroller = Ui.Page(Ui.PageTitle(Loc.S("Nav_Recent"), stats), _state.Root);
    }

    public override bool FocusFilter() => _controls.Focus();

    // History grows with every play, so it is read on each visit; the list refills only when it grew.
    public override async void Show(object? arg, bool isBack)
    {
        var ct = Ct;
        if (_recent.Items.Count == 0) _state.ShowLoading();
        var recent = await Task.Run(() => DeezerCore.HistoryRecent(Count.History));
        if (ct.IsCancellationRequested) return;
        var shown = (recent.Count, recent.Count > 0 ? recent[0].Id : "");
        if (shown == _shown && _recent.Items.Count > 0)
        {
            ContentReady();
            return;
        }
        _shown = shown;
        _all = Library.Enrich(recent);
        ShowRows();
        if (recent.Count == 0) _state.ShowEmpty(Icons.Recent, Loc.S("Empty_Recent"));
        else _state.ShowContent();
        ContentReady();
    }

    private async void ShowRows()
    {
        if (await _controls.ApplyAsync(_all) is { } rows) _recent.SetItems(rows);
    }
}
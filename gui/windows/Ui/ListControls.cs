// A list's search and sort: the search runs after a pause; the sort is kept per list by the
// engine (DZListSort, shared with the other hosts; a sort is its EngineKey). A track list is filtered and sorted by the engine (Engine: the ids of the list
// as it last fetched it, DZFilterListIDs, shown as the page's own rows), which shows what was
// typed when nothing matches, with Clear; any
// other list matches the title and the names under it here, ignoring case. Changed runs on the UI
// thread after either moves. A track list's filter runs off the UI thread (ApplyAsync).

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed record SortOption<T>(string LabelKey, Func<T, string>? Key, string EngineKey = "");

internal sealed class ListControls<T>
{
    private string _listKey;
    private readonly SortOption<T>[] _sorts;
    private readonly Func<T, string>? _text;
    private readonly TextBlock _noMatchText = Ui.Text("", TextKind.SecondaryBody);
    private readonly StackPanel _noMatch;
    private readonly ComboBox _sort;
    private readonly TextBox _search;
    private string _query = "";
    private int _applied; // the latest ApplyAsync: an older one's rows are dropped

    public StackPanel Root { get; }

    public event Action? Changed;

    // A track list's filter and sort by the engine: (the rows, text, sort key) to the rows to show.
    public Func<IReadOnlyList<T>, string, string, IReadOnlyList<T>>? Engine { get; init; }

    // rows in the order of ids: each id takes the first of the rows with it not taken yet; an id
    // no row has (a row the page dropped since the engine's fetch) is skipped.
    public static IReadOnlyList<T> InOrder(IReadOnlyList<T> rows, string[] ids, Func<T, string> id)
    {
        var at = new Dictionary<string, Queue<int>>(rows.Count);
        for (int i = 0; i < rows.Count; i++)
        {
            string k = id(rows[i]);
            if (!at.TryGetValue(k, out var q)) at[k] = q = new Queue<int>(1);
            q.Enqueue(i);
        }
        var shown = new List<T>(ids.Length);
        foreach (string k in ids)
            if (at.TryGetValue(k, out var q) && q.TryDequeue(out int i)) shown.Add(rows[i]);
        return shown;
    }

    // The sorts of a track list, in the engine's order (ListSorts).
    public static SortOption<T>[] TrackSorts =>
    [
        new("Sort_Default", null), new("Sort_TitleAz", null, "title"), new("Sort_ArtistAz", null, "artist"),
        new("Sort_AlbumAz", null, "album"), new("Sort_Added", null, "added"), new("Sort_Length", null, "length"),
    ];

    // Ctrl+F on the page: the search takes the keyboard.
    public bool Focus() => _search.Visibility == Visibility.Visible && _search.Focus(FocusState.Keyboard);

    // As the list comes (no search, the first sort): its rows are its own order.
    public bool IsNatural => _query.Length == 0 && _sort.SelectedIndex <= 0;

    // `text`: what the search matches here (title and the names under it), null for a track list
    // the engine filters; the first sort is the list's own order.
    public ListControls(string listKey, Func<T, string>? text, params SortOption<T>[] sorts)
    {
        _listKey = listKey;
        _sorts = sorts;
        _text = text;
        _sort = Ui.Combo([.. sorts.Select(s => Loc.S(s.LabelKey))], Saved(listKey), i =>
        {
            string list = _listKey, sort = _sorts[Math.Max(0, i)].EngineKey;
            PurpleDisc.Engine.Post(() => DeezerCore.DZSetListSort(list, sort));
            Changed?.Invoke();
        });
        Ui.Name(_sort, Loc.S("List_Sort"));
        _search = new TextBox { PlaceholderText = Loc.S("List_Search"), Width = Size.FieldMin };
        Ui.Name(_search, Loc.S("List_Search"));
        var debounce = Microsoft.UI.Dispatching.DispatcherQueue.GetForCurrentThread().CreateTimer();
        debounce.Interval = TimeSpan.FromMilliseconds(Timing.SearchDebounceMs);
        debounce.IsRepeating = false;
        debounce.Tick += (_, _) =>
        {
            string q = _search.Text.Trim();
            if (q == _query) return;
            _query = q;
            Changed?.Invoke();
        };
        _search.TextChanged += (_, _) =>
        {
            debounce.Stop();
            debounce.Start();
        };
        _noMatch = Ui.Row(Space.S, _noMatchText, Ui.Button(Loc.S("List_Clear"), () => _search.Text = ""));
        _noMatch.Visibility = Visibility.Collapsed;
        Root = Ui.Row(Space.S, _search, _sort, _noMatch);
        Root.HorizontalAlignment = HorizontalAlignment.Left;
    }

    // The index of the list's kept sort, the first (its own order) for none or one not offered here.
    private int Saved(string listKey)
    {
        string kept;
        try { kept = DeezerCore.ListSort(listKey); }
        catch (DllNotFoundException) { return 0; } // the harness without the engine
        return Math.Max(0, Array.FindIndex(_sorts, s => s.EngineKey == kept));
    }

    // Another list shows: its own sort, and no search.
    public void Use(string listKey)
    {
        _listKey = listKey;
        int saved = Saved(listKey);
        Ui.Quietly(_sort, () => _sort.SelectedIndex = saved);
        _search.Text = "";
        _query = "";
    }

    // A track list through the engine's filter and sort, read and parsed off the UI thread: null
    // when a later call came first (its rows are the ones to show).
    public async Task<IReadOnlyList<T>?> ApplyAsync(IReadOnlyList<T> all)
    {
        int call = ++_applied;
        string query = _query, sort = _sorts[Math.Max(0, _sort.SelectedIndex)].EngineKey;
        var shown = IsNatural || Engine == null ? all : await Task.Run(() => Engine(all, query, sort));
        if (call != _applied) return null;
        _noMatch.Visibility = Ui.Show(query.Length > 0 && shown.Count == 0);
        _noMatchText.Text = Loc.Format("List_NoMatchFormat", query);
        return shown;
    }

    public IReadOnlyList<T> Apply(IReadOnlyList<T> all)
    {
        IEnumerable<T> rows = all;
        // The engine's matcher, as every list filter: case, accents and across scripts.
        if (_query.Length > 0) rows = DeezerCore.FilterTexts(_query, all.Select(_text!).ToList()).Select(i => all[i]);
        if (_sorts[Math.Max(0, _sort.SelectedIndex)].Key is { } key)
            rows = rows.OrderBy(key, StringComparer.Create(Loc.Culture, ignoreCase: true));
        return rows == all ? all : rows.ToList();
    }
}

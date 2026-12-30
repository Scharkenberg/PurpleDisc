// The music kept for offline use, as tiles: albums, playlists and the songs pinned one by one, with
// the space they take, a shuffle of all of it, and the fetches that stopped, each with a Retry.
// Offline mode is switched here. A session started without a network opens here, with a Retry.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class OfflineView : View
{
    private static Offline Offline => App.Offline;

    internal readonly TileGrid<OfflineCollection> _grid = new(
        Tiles.Offline,
        o => CollectionView.Open(Collection.Of(o)),
        o => Menus.PlayCollection(Collection.Of(o)),
        // Disabled while its last pin or unpin is on the way, as the hero switch is.
        (items, o) =>
        {
            var remove = Menus.Item("Offline_Remove", Icons.Remove, () => Menus.SetOffline(o.Kind, o.Id, false));
            remove.IsEnabled = !App.Offline.Busy(o.Kind, o.Id);
            items.Add(remove);
        });
    private readonly ToggleSwitch _mode;
    internal readonly InfoBar _offline = new() { IsOpen = false, IsClosable = false, Severity = InfoBarSeverity.Informational };
    private readonly Button _retry, _signInAgain, _shuffle;
    private readonly TextBlock _storage = Ui.Text("", TextKind.SecondaryBody);
    private readonly StackPanel _failed = Ui.Stack(Space.S);
    // The downloads to the folder this session started, with their progress and a Cancel: a
    // section, hidden while there are none.
    private readonly StackPanel _jobList = Ui.Stack(Space.S);
    private readonly StackPanel _downloads;
    // What the failure bars show, so a progress tick that changes none of them keeps them.
    private string _failedShown = "";
    private readonly ScrollViewer _scroller;
    private readonly StateView _state;

    public override ScrollViewer? Scroller => _scroller;

    public OfflineView()
    {
        _mode = Ui.Switch(false, "Offline_Mode", on => _ = Offline.SetModeAsync(on));
        _retry = Ui.Button(Loc.S("Action_Retry"), Retry);
        _signInAgain = Ui.Button(Loc.S("Login_SignInAgain"), WebSignInView.SignInAgain);
        _state = new StateView(_grid.Root, SkeletonShape.Tiles, inset: false);
        _shuffle = Ui.Button(Loc.S("Offline_Shuffle"), Shuffle, Icons.Shuffle);
        _storage.VerticalAlignment = VerticalAlignment.Center;
        _downloads = new Section("Downloads_Header", _jobList).Root;
        _downloads.Visibility = Visibility.Collapsed;
        _scroller = Ui.Page(Ui.PageTitle(Loc.S("Nav_Offline"), Ui.LabeledSwitch(_mode, "Offline_Mode")),
            Ui.Stack(Space.L, _offline, _downloads, Ui.Row(Space.M, _shuffle, _storage), _failed, _state.Root));
        _scroller.Loaded += (_, _) =>
        {
            Offline.Changed += Render;
            Offline.Progress += RenderFailed;
            App.Downloads.Changed += RenderDownloads;
        };
        _scroller.Unloaded += (_, _) =>
        {
            Offline.Changed -= Render;
            Offline.Progress -= RenderFailed;
            App.Downloads.Changed -= RenderDownloads;
        };
    }

    public override async void Show(object? arg, bool isBack)
    {
        Render();
        await Offline.LoadAsync();
        if (!isBack) _scroller.ChangeView(null, 0, null, disableAnimation: true);
        ContentReady();
    }

    private void Render()
    {
        _offline.IsOpen = Session.IsOffline;
        // Offline for no network, or because Deezer ended the session.
        _offline.Title = Loc.S(Session.Expired ? "Login_ExpiredTitle" : "Offline_YoureOffline");
        _offline.Message = Loc.S(Session.Expired ? "Offline_ExpiredBody" : "Offline_YoureOfflineBody");
        _offline.ActionButton = Session.Expired ? _signInAgain : _retry;
        if (Session.IsOffline && !Session.Expired) Session.WatchNetwork(Retry);
        Ui.Quietly(_mode, () => _mode.IsOn = Offline.Mode);
        // Offline mode is the engine's own while the session has no network.
        _mode.IsEnabled = !Session.IsOffline;
        KeepScroll(() => _grid.Update(Offline.Collections));
        if (Offline.Collections.Count == 0) _state.ShowEmpty(Icons.Pinned, Loc.S("Offline_Empty"));
        else _state.ShowContent();
        _shuffle.IsEnabled = Offline.Collections.Count > 0;
        RenderFailed();
        RenderStorage();
        RenderDownloads();
    }

    // One row per job: title, what it is at, a bar while a batch runs, Cancel while it may. Rows
    // are kept by job id and updated in place.
    private sealed class JobRow
    {
        public required Grid Root;
        public required TextBlock Title, Line;
        public required ProgressBar Bar;
        public required Button Cancel;
    }

    private readonly Dictionary<long, JobRow> _jobRows = new();

    private void RenderDownloads()
    {
        var jobs = App.Downloads.Jobs;
        var ids = jobs.Select(j => j.Id).ToHashSet();
        foreach (var id in _jobRows.Keys.Where(id => !ids.Contains(id)).ToList())
        {
            _jobList.Children.Remove(_jobRows[id].Root);
            _jobRows.Remove(id);
        }
        _downloads.Visibility = Ui.Show(jobs.Count > 0);
        for (int i = 0; i < jobs.Count; i++)
        {
            var j = jobs[i];
            if (!_jobRows.TryGetValue(j.Id, out var r))
            {
                long id = j.Id;
                var title = Ui.Text("", TextKind.Strong);
                var line = Ui.Text("", TextKind.SecondaryBody);
                var bar = new ProgressBar { Margin = new Thickness(0, Space.XS, 0, 0) };
                var cancel = Ui.IconButton(Icons.Remove, "Btn_Cancel", () => App.Downloads.Cancel(id));
                var row = Ui.Grid("auto * auto", Space.M, Ui.Icon(Icons.Download), Ui.Stack(0, title, line, bar), cancel);
                row.VerticalAlignment = VerticalAlignment.Center;
                _jobRows[id] = r = new JobRow { Root = row, Title = title, Line = line, Bar = bar, Cancel = cancel };
            }
            int at = _jobList.Children.IndexOf(r.Root);
            if (at != i)
            {
                if (at >= 0) _jobList.Children.RemoveAt(at);
                _jobList.Children.Insert(Math.Min(i, _jobList.Children.Count), r.Root);
            }
            Ui.SetText(r.Title, j.Title.Length > 0 ? j.Title : Loc.S("Downloads_Header"));
            Ui.SetText(r.Line, DownloadLine(j));
            bool batch = j.State == "running" && j.Total > 1;
            r.Bar.Visibility = Ui.Show(batch);
            if (batch)
            {
                r.Bar.Maximum = j.Total;
                r.Bar.Value = j.Done;
            }
            r.Cancel.Visibility = Ui.Show(j.Active);
        }
    }

    private static string DownloadLine(DownloadJobInfo j) => j.State switch
    {
        "queued" => Loc.S("Download_Waiting"),
        "running" => j.Total > 1 ? Loc.Format("Offline_ProgressFormat", j.Done, j.Total) : Loc.S("Download_Running"),
        "canceled" => Loc.Format("Download_CanceledFormat", j.Title),
        "failed" => j.Error.Length > 0 ? j.Error : Loc.S("Dialog_DownloadFailBody"),
        _ => j.Kind == "track" ? j.Path : Loc.Format("Dialog_DownloadBatchDoneFormat", j.Saved, j.Failed, j.Dir),
    };

    // "1.2 GB on this PC", "… MB" until it is first known; read again only when the offline ids or
    // collections changed, the last value shown meanwhile.
    private int _storageFor = -1;

    private async void RenderStorage()
    {
        int version = Offline.Version;
        if (version == _storageFor) return;
        if (_storageFor < 0) Ui.SetText(_storage, Loc.Format("Offline_StorageFormat", Loc.S("Offline_StorageUnknown")));
        _storageFor = version;
        var stats = await Task.Run(DeezerCore.MediaCacheStats);
        if (version == _storageFor) Ui.SetText(_storage, Loc.Format("Offline_StorageFormat", Fmt.Bytes(stats.PinnedBytes)));
    }

    // A fetch that stopped (an error, or tracks it could not get), with Retry, which pins it anew.
    private void RenderFailed()
    {
        var failing = Offline.Jobs.Where(j => j.Error.Length > 0 || j.Failed > 0)
            .Select(j => (Job: j, Title: FindCollection(Offline.Collections, j)?.Title ?? Loc.S("Offline_Songs"))).ToList();
        string shown = string.Join("\n", failing.Select(f => $"{f.Job.Kind}:{f.Job.Id}:{f.Job.Error}:{f.Job.Failed}:{f.Title}"));
        if (shown == _failedShown) return;
        _failedShown = shown;
        _failed.Children.Clear();
        foreach (var (job, title) in failing)
        {
            var bar = new InfoBar
            {
                IsOpen = true,
                IsClosable = false,
                Severity = InfoBarSeverity.Warning,
                Title = Loc.Format("Offline_FailedFormat", title),
                Message = job.Error.Length > 0 ? job.Error : Loc.Format("Offline_FailedTracksFormat", job.Failed),
                ActionButton = Ui.Button(Loc.S("Action_Retry"), () => Menus.SetOffline(job.Kind, job.Id, true)),
            };
            _failed.Children.Add(bar);
        }
    }

    private static OfflineCollection? FindCollection(IReadOnlyList<OfflineCollection> all, OfflineJob job)
    {
        foreach (var c in all)
            if (c.Kind == job.Kind && c.Id == job.Id) return c;
        return null;
    }

    // Every track kept offline, shuffled.
    private static async void Shuffle()
    {
        var collections = Offline.Collections;
        var tracks = await Task.Run(() =>
        {
            var seen = new HashSet<string>();
            var list = new List<Track>();
            foreach (var c in collections)
                foreach (var t in DeezerCore.OfflineTracks(c.Kind, c.Id).Tracks)
                    if (seen.Add(t.Id)) list.Add(t);
            return list;
        });
        if (tracks.Count == 0) return;
        if (!Player.Shuffle) Player.SetShuffle(true);
        Player.Play(tracks, Random.Shared.Next(tracks.Count), new ListenContext("downloads_page", ""));
    }

    private async void Retry()
    {
        if (!_retry.IsEnabled) return;
        _retry.IsEnabled = false;
        var r = await Session.RetryAsync();
        _retry.IsEnabled = true;
        if (Session.IsOffline) Toast.Error(Loc.S("Login_ErrorTitle"), Session.FailureText(r));
    }
}

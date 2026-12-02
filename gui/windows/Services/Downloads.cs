// Downloads to the download folder as engine jobs: one runs at a time, each with its progress
// and a Cancel. The list is read while any job is queued or running, the window hidden too: the
// taskbar button shows the progress, and a notification the end.
// UI thread only.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Dispatching;

namespace PurpleDisc;

internal sealed class Downloads
{
    private readonly DispatcherQueueTimer _poll;
    private readonly Dictionary<long, TaskCompletionSource<DownloadJobInfo>> _waiting = new();
    private long _version = long.MinValue;

    public IReadOnlyList<DownloadJobInfo> Jobs { get; private set; } = [];

    // The list changed: a job started, moved on or ended.
    public event Action? Changed;

    public Downloads(DispatcherQueue dq)
    {
        _poll = dq.CreateTimer();
        _poll.Interval = TimeSpan.FromMilliseconds(Timing.OfflineProgressMs);
        _poll.Tick += async (_, _) => await RefreshAsync();
    }

    // Starts a download of kind ("track", "album", "playlist") and returns the job as it ended,
    // or null when it could not start.
    public async Task<DownloadJobInfo?> RunAsync(string kind, string id, string title)
    {
        long jid = await Task.Run(() => DeezerCore.DZDownloadStart(kind, id, title));
        if (jid == 0) return null;
        if (!_waiting.TryGetValue(jid, out var done)) _waiting[jid] = done = new();
        await RefreshAsync();
        return await done.Task;
    }

    public async void Cancel(long id)
    {
        await Task.Run(() => DeezerCore.DZDownloadCancel(id));
        await RefreshAsync();
    }

    private async Task RefreshAsync()
    {
        long v = await Task.Run(DeezerCore.DZDownloadJobsVersion);
        if (v != _version)
        {
            _version = v;
            Jobs = await Task.Run(DeezerCore.DownloadJobs);
            foreach (var j in Jobs)
                if (!j.Active && _waiting.Remove(j.Id, out var done)) done.TrySetResult(j);
            Changed?.Invoke();
        }
        bool active = Jobs.Any(j => j.Active) || _waiting.Count > 0;
        if (active && !_poll.IsRunning) _poll.Start();
        else if (!active) _poll.Stop();
    }
}

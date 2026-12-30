// Downloads to the download folder as engine jobs: one runs at a time, each with its progress
// and a Cancel. The list is read while any job is queued or running, the window hidden too: the
// taskbar button shows the progress, and a notification the end.
// UI thread only.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace PurpleDisc;

internal sealed class Downloads
{
    private readonly Dictionary<long, TaskCompletionSource<DownloadJobInfo>> _waiting = new();
    private long _version = long.MinValue;
    private long _reads, _applied; // each read's number, and the newest applied: an older read is dropped

    public IReadOnlyList<DownloadJobInfo> Jobs { get; private set; } = [];

    // The list changed: a job started, moved on or ended.
    public event Action? Changed;

    // The engine's download-jobs version moved (the player's poll): the jobs read again, once.
    public void Follow(long version)
    {
        if (version == _version) return;
        _version = version;
        _ = ReadJobsAsync();
    }

    // Starts a download of kind ("track", "album", "playlist") and returns the job as it ended,
    // or null when it could not start.
    public async Task<DownloadJobInfo?> RunAsync(string kind, string id, string title)
    {
        long jid = await Task.Run(() => DeezerCore.DZDownloadStart(kind, id, title));
        if (jid == 0) return null;
        if (!_waiting.TryGetValue(jid, out var done)) _waiting[jid] = done = new();
        if (Jobs.FirstOrDefault(j => j.Id == jid) is { Active: false } ended && _waiting.Remove(jid)) done.TrySetResult(ended); // it ended before the wait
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
        if (v == _version) return;
        _version = v;
        await ReadJobsAsync();
    }

    private async Task ReadJobsAsync()
    {
        long n = ++_reads;
        var jobs = await Task.Run(DeezerCore.DownloadJobs);
        if (n < _applied) return; // a newer read came back first
        _applied = n;
        Jobs = jobs;
        foreach (var j in Jobs)
            if (!j.Active && _waiting.Remove(j.Id, out var done)) done.TrySetResult(j);
        Changed?.Invoke();
    }
}

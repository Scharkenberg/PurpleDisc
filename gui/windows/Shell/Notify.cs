// A Windows notification when a download job ends while the window is not in front
// (AppNotificationManager; registered on first use, so a session without downloads loads none
// of it). Clicking it brings the window forward.

using System;
using System.Collections.Generic;
using Microsoft.Windows.AppNotifications;
using Microsoft.Windows.AppNotifications.Builder;

namespace PurpleDisc;

internal sealed class Notify
{
    private readonly IntPtr _hwnd;
    private readonly Action _show;
    private readonly HashSet<long> _told = [];
    private bool _registered;

    public Notify(IntPtr hwnd, Action show)
    {
        _hwnd = hwnd;
        _show = show;
        App.Downloads.Changed += OnJobs;
    }

    private void OnJobs()
    {
        foreach (var j in App.Downloads.Jobs)
        {
            if (j.Active || !_told.Add(j.Id) || j.State == "canceled") continue;
            if (NativeMethods.GetForegroundWindow() == _hwnd) continue;
            Register();
            var title = Loc.S(j.State == "done" ? "Dialog_DownloadDoneTitle" : "Dialog_DownloadFailTitle");
            AppNotificationManager.Default.Show(new AppNotificationBuilder().AddText(title).AddText(j.Title).BuildNotification());
        }
    }

    private void Register()
    {
        if (_registered) return;
        _registered = true;
        var dq = Microsoft.UI.Dispatching.DispatcherQueue.GetForCurrentThread();
        AppNotificationManager.Default.NotificationInvoked += (_, _) => dq.TryEnqueue(() => _show());
        AppNotificationManager.Default.Register();
    }
}

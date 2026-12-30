// Playback: what is playing, the transport, likes, offline copies, Connect and the
// sleep timer. Members and events are UI-thread only.

using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Microsoft.UI.Dispatching;

namespace PurpleDisc;

// Values match the engine's player states.
internal enum PlayState { Stopped, Loading, Playing, Paused, Error }

// Values match DZSetRepeat.
internal enum RepeatMode { Off, All, One }

internal enum QueueChangeKind { Reset, Insert, Remove, Move, Cursor }

// Index is the row inserted, removed or moved (To is its new row); -1 for Reset and Cursor.
internal readonly record struct QueueChange(QueueChangeKind Kind, int Index = -1, int To = -1);

internal sealed record PlayerFailure(string Title, string Message, bool Warning = false);

internal readonly record struct SleepStatus(bool Active, bool EndOfTrack, long RemainingMs);

internal sealed partial class Player
{
    private readonly DispatcherQueue _dq;
    private readonly Settings _settings;
    private readonly Library _library;
    internal readonly LatestValuePump<long> _seekPump;
    private readonly LatestValuePump<double> _volumePump;
    private readonly DispatcherQueueTimer _positionTimer;
    private ConnectDevice[] _devices = [];
    private long _lastSeekTick, _lastVolumeTick, _lastTransportTick;
    private int _transportPending;

    public Player(DispatcherQueue dq, Settings settings, Library library)
    {
        _dq = dq;
        _settings = settings;
        _library = library;
        Volume = settings.Volume;
        _seekPump = new(ms => Task.Run(() =>
        {
            DeezerCore.DZSeek(ms);
            Wake();
        }), () => _lastSeekTick = Environment.TickCount64);
        _volumePump = new(v => Task.Run(() =>
        {
            DeezerCore.DZSetVolume(v);
            Wake();
        }), () => _lastVolumeTick = Environment.TickCount64);
        _positionTimer = dq.CreateTimer();
        _positionTimer.Interval = TimeSpan.FromMilliseconds(Timing.PositionTickMs);
        _positionTimer.Tick += (_, _) => AdvancePosition();
    }

    // The queue row, or what the engine reports (a control-API play, the track on a Connect device).
    public Track? Current { get; internal set; }
    // What the playing station plays now (its title on line one, the station on line two); null
    // when no station plays or it has sent no title yet.
    public Track? LiveNow { get; internal set; }
    // A station plays: its title line and reconnect state show (what it may do is Refuses).
    public bool IsLive => Current?.IsLive == true;
    // The engine refuses action for the current item (a station: seek, shuffle, repeat, lyrics, ...).
    public bool Refuses(string action) => Current is { } t && Rules.Refusal(t.Kind, action) != "";
    // The engine's sentence for the current item's refusal of action, "" when it allows it.
    public string RefusalText(string action) => Current is { } t ? Rules.RefusalText(Rules.Refusal(t.Kind, action)) : "";
    public PlayState State { get; internal set; }
    public long PositionMs { get; internal set; }
    public long DurationMs { get; internal set; }
    public double Volume { get; private set; }
    public bool Shuffle { get; private set; }
    public RepeatMode Repeat { get; private set; }
    // Connect device playing instead of this PC ("" when local); the name falls back to the address.
    public string CastAddress { get; private set; } = "";
    public string CastName { get; private set; } = "";
    public bool IsCasting => CastAddress.Length > 0;
    public string Format { get; internal set; } = "";
    // The chip for the playing stream, the engine's ("MP3", "FLAC"): no app splits the label.
    public string FormatChip { get; internal set; } = "";
    public bool IsPreview { get; private set; }
    public IReadOnlyList<Track> Queue => _queue;
    public int QueueIndex => _queueIndex;
    public IReadOnlyList<ConnectDevice> Devices => _devices;
    // What another session of the account (the web player, a phone) last started.
    public Elsewhere Elsewhere { get; internal set; } = new();

    public event Action? TrackChanged;
    // The play state, shuffle, repeat and format.
    public event Action? StateChanged;
    public event Action? VolumeChanged;
    public event Action? CastChanged;
    public event Action? ElsewhereChanged;

    // Deezer refused the account's login since it signed in (read on the slow poll); told once.
    public event Action? SessionExpired;
    private bool _sessionExpired;
    public event Action? PositionChanged;
    public event Action<QueueChange>? QueueChanged;
    public event Action<string>? LikeChanged;
    public event Action<PlayerFailure>? Failed;

    private bool IsStoppedOrErrored => State is PlayState.Stopped or PlayState.Error;

    public Task StartAsync()
    {
        Volume = _settings.Volume;
        VolumeChanged?.Invoke();
        StartPolling();
        return Task.CompletedTask;
    }

    public void Reset()
    {
        // The engine empties its queue at sign-out (it keeps the account's for the next sign-in).
        if (IsCasting) Chain(DeezerCore.DZDisconnectDevice);
        StopPlayback();
        _queue = new();
        _rows = new();
        _queueIndex = -1;
        _queueVersion = -1;
        _engineIndex = -1;
        _engineNowId = "";
        _sessionExpired = false;
        _resumeTrack = null;
        _resumeMs = 0;
        Current = null;
        LiveNow = null;
        CastAddress = "";
        CastName = "";
        QueueChanged?.Invoke(new(QueueChangeKind.Reset));
        TrackChanged?.Invoke();
        StateChanged?.Invoke();
        CastChanged?.Invoke();
    }

    // A queued DZStop records the listen; it must reach the engine before a restart.
    public void WaitForEngine(int timeoutMs)
    {
        try { _playChain.Wait(timeoutMs); }
        catch (AggregateException ex) { AppLog.Write("play chain: " + ex.GetBaseException().Message); }
    }

    // The account's queue is the engine's, kept by it: a sign-in shows it from the first poll.
    public Task Restore(string userId)
    {
        _queueVersion = -2;
        Wake();
        return Task.CompletedTask;
    }

    public void Shutdown()
    {
        bool started = _pollCts != null;
        StopPolling();
        if (!started) return;
        if (!Task.Run(DeezerCore.DZStop).Wait(Timing.EngineStopWaitMs)) AppLog.Write("engine stop timed out");
    }

    // DZTogglePause only flips Playing and Paused: from Stopped or Error the row restarts.
    public void TogglePlayPause()
    {
        if (IsStoppedOrErrored && HasCurrent) PlayCurrent();
        else Send(DeezerCore.DZTogglePause);
    }

    public void Resume()
    {
        if (IsStoppedOrErrored && HasCurrent) PlayCurrent();
        else Send(DeezerCore.DZResume);
    }

    public void Pause() => Send(DeezerCore.DZPause);

    // A transport command, then a poll to show its effect.
    private void Send(Action call) => Engine.Post(() =>
    {
        call();
        Wake();
    });

    public void Seek(long ms)
    {
        if (Refuses("seek")) return;
        SetPositionBase(ms, Environment.TickCount64);
        PositionMs = ms;
        PositionChanged?.Invoke();
        // The restored track is not loaded yet: its first play starts there.
        if (_resumeTrack != null) _resumeMs = ms;
        else _seekPump.Post(ms);
    }

    public void SetVolume(double volume)
    {
        Volume = volume;
        if (!IsCasting) _settings.Volume = volume;
        VolumeChanged?.Invoke();
        _volumePump.Post(volume);
    }

    public void SetRepeat(RepeatMode mode)
    {
        Repeat = mode;
        SendTransport(() => DeezerCore.DZSetRepeat((int)mode));
        StateChanged?.Invoke();
    }

    public void SetGapless(bool on) => Engine.Post(() => DeezerCore.DZSetGapless(on ? 1 : 0));

    // What a heart likes: a track itself; for a playing station, the song it plays now as the
    // Deezer track the engine found for it (null while there is none). The station's own
    // favorite is on its page and in the Radio page's menus.
    public Track? HeartOf(Track t) => !t.IsLive ? t
        : t.Id == Current?.Id && LiveNow is { SongId.Length: > 0 } s
            ? new Track { Id = s.SongId, Name = s.Name, ArtistLine = s.ArtistLine, ArtworkUrl = s.ArtworkUrl }
            : null;

    // The current item's heart when id is it, else a track's like.
    public bool IsLiked(string id) => Current is { } t && t.Id == id
        ? HeartOf(t) is { } h && _library.ItemFavorite(h) == true
        : _library.IsLiked(id);

    // Callers offer it for tracks and a playing station's song (not an episode).
    public async void Like(Track t, bool like)
    {
        if (HeartOf(t) is not { } h) return;
        var done = _library.SetItemFavoriteAsync(h, like);
        LikeChanged?.Invoke(t.Id);
        if (await done) return;
        LikeChanged?.Invoke(t.Id);
        Failed?.Invoke(new(Loc.S("Like_FailTitle"), Loc.S("Like_FailBody")));
    }

    public void RefreshLikes() => LikeChanged?.Invoke("");

    public async Task<IReadOnlyList<ConnectDevice>> DiscoverAsync()
    {
        var (devices, connected) = await Task.Run(() => (DeezerCore.DiscoverDevices(Timing.DiscoverMs), DeezerCore.ConnectedDevice()));
        _devices = devices;
        SetCast(connected, "");
        return devices;
    }

    // Can block for up to about 15 s. False when the device refused, needsPairing when it takes
    // paired devices only.
    public async Task<(bool Ok, bool NeedsPairing)> ConnectAsync(ConnectDevice device)
    {
        var (ok, pair, connected) = await Task.Run(() =>
            (DeezerCore.DZConnectDevice(device.Addr) != 0, DeezerCore.DZConnectNeedsPairing() != 0, DeezerCore.ConnectedDevice()));
        SetCast(connected, ok ? device.Name : "");
        Wake();
        return (ok, pair);
    }

    // Trades the code the device shows for a session ConnectAsync uses; false for a wrong one.
    public static Task<bool> PairAsync(ConnectDevice device, string code) =>
        Task.Run(() => DeezerCore.DZPairDevice(device.Addr, code) != 0);

    public async void Disconnect()
    {
        await Task.Run(DeezerCore.DZDisconnectDevice);
        SetCast("", "");
        Wake();
    }

    private void SetCast(string address, string name)
    {
        if (address.Length > 0 && name.Length == 0)
            name = Array.Find(_devices, d => d.Addr == address)?.Name ?? "";
        if (address.Length > 0 && name.Length == 0) name = address;
        if (address == CastAddress && name == CastName) return;
        CastAddress = address;
        CastName = address.Length > 0 ? name : "";
        CastChanged?.Invoke();
    }

    public Task<SleepStatus> SleepStatusAsync() => Task.Run(() => new SleepStatus(
        DeezerCore.DZSleepTimerActive() != 0, DeezerCore.DZSleepTimerEndOfTrack() != 0, DeezerCore.DZSleepTimerRemainingMS()));

    public Task SetSleepTimerAsync(int minutes, bool endOfTrack) =>
        Task.Run(() => DeezerCore.DZSetSleepTimer(minutes, endOfTrack ? 1 : 0));

    public Task CancelSleepTimerAsync() => Task.Run(DeezerCore.DZCancelSleepTimer);
}

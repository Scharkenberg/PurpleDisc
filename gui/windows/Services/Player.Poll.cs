// The engine poll: DZ* reads on a background loop into snapshots that the UI thread applies.
// The loop picks its next delay from the snapshot it just read: fast while playing in view, slow
// while playing hidden or loading, idle otherwise; every command wakes it, and a wake is never
// lost. Between snapshots the shown position advances on a UI timer while playing.

using System;
using System.Threading;
using System.Threading.Tasks;

namespace PurpleDisc;

// Slow: the fields after it were read on this tick, else they repeat the last read.
// NowTrack: the last now-playing track read, null when none plays.
// LastErrorNetwork: the error's reason is a lost network.
// QueueOpGen: the mirror's OpGen, read before the engine's state.
// PlayOkGen: the last play that started, read before the engine's state.
// PlaysInFlight: the plays then resolving, read before the engine's state.
// DispatchGen: the last play dispatched, read before the engine's state.
// StopsInFlight: the stops then queued whose DZStop had not run, read before the engine's state.
// SessionExpired: Deezer refused the account's login since it signed in (DZSessionExpired).
// Private: the engine's private session (DZPrivate), whoever switched it.
internal readonly record struct EngineSnap(
    int State, long Pos, long Dur, int Finished, string NowId, Track? NowTrack, int QueueIndex, long QueueVersion, string LastError,
    bool Slow, string Format, string FormatChip, bool Preview, RepeatMode Repeat, bool Shuffle, double Volume, string Connected,
    int QueueOpGen, long ReadTick, int PlayOkGen = -1, int PlaysInFlight = 0, int DispatchGen = 0, Elsewhere? Elsewhere = null,
    bool SessionExpired = false, bool LastErrorNetwork = false, int StopsInFlight = 0, long FavoritesVersion = 0, bool Private = false,
    long OfflineVersion = 0, long DownloadsVersion = 0)
{
    // Nothing for the UI thread to do after `sent`: equal but for the position while both play
    // (the UI clock carries it; slow snapshots bring the engine's to compare). An error snapshot
    // is never one: it goes through until it has been handled.
    public bool SameAs(EngineSnap sent)
    {
        if (State == (int)PlayState.Error) return false;
        bool playing = State == (int)PlayState.Playing && sent.State == (int)PlayState.Playing;
        return (playing || Pos == sent.Pos)
            && this with { Slow = false, ReadTick = 0, Pos = 0 } == sent with { Slow = false, ReadTick = 0, Pos = 0 };
    }
}

// The engine reads the poll makes.
internal interface IEngineReads
{
    // The poll's fast fields in one read (DZPoll), in the engine's order (Poll): the finished
    // count first, then the state, position, duration, queue index and version, and the
    // now-playing, settings, favorites and elsewhere versions.
    void Poll(Span<long> into);
    LastErrorReply LastError();
    byte[] NowPlayingUtf8();
    string Format();
    string FormatChip();
    bool IsPreview();
    RepeatMode Repeat();
    bool Shuffle();
    double Volume();
    string Connected();
    Elsewhere Elsewhere();
    bool SessionExpired();
    bool Private();
}

// DZPoll's fields, in its order.
internal enum PollField { Finished, State, Position, Duration, QueueIndex, QueueVersion, NowPlayingVersion, SettingsVersion, FavoritesVersion, ElsewhereVersion, OfflineVersion, DownloadsVersion, Count }

internal sealed class NativeEngineReads : IEngineReads
{
    public void Poll(Span<long> into) => DeezerCore.DZPoll(into, into.Length);
    public LastErrorReply LastError() => DeezerCore.LastError();
    public byte[] NowPlayingUtf8() => DeezerCore.NowPlayingUtf8();
    public string Format() => DeezerCore.Format();
    public string FormatChip() => DeezerCore.FormatChip();
    public bool IsPreview() => DeezerCore.IsPreview();
    public RepeatMode Repeat() => DeezerCore.GetRepeat();
    public bool Shuffle() => DeezerCore.GetShuffle();
    public double Volume() => DeezerCore.DZVolume();
    public string Connected() => DeezerCore.ConnectedDevice();
    public Elsewhere Elsewhere() => DeezerCore.Elsewhere();
    public bool SessionExpired() => DeezerCore.DZSessionExpired() == 1;
    public bool Private() => DeezerCore.DZPrivate() != 0;
}

// Reads and parses the now-playing JSON only when its version moved. Poller thread only.
internal sealed class EngineSnapReader(IEngineReads engine)
{
    private long _nowVersion = -1;
    private string _nowId = "";
    private Track? _nowTrack;
    private long _elsewhereVersion = -1;
    private long _settingsVersion = -1;
    private Elsewhere? _elsewhere;
    private EngineSnap _last = new() { NowId = "", LastError = "", Format = "", FormatChip = "", Connected = "" };

    // `slow`: also read volume, repeat, shuffle, format, preview, the Connect device, the private
    // session, whether the session ended and, when its version moved, the track another session of the account plays.
    public EngineSnap Read(int queueOpGen, int playOkGen, int playsInFlight, int dispatchGen, bool slow, int stopsInFlight = 0)
    {
        // One read of the fast fields (the count first: a finish between them must not look like
        // a gapless swap), not ten calls.
        Span<long> p = stackalloc long[(int)PollField.Count];
        engine.Poll(p);
        int finished = (int)p[(int)PollField.Finished], state = (int)p[(int)PollField.State];
        long pos = p[(int)PollField.Position];
        long readTick = Environment.TickCount64;
        long dur = p[(int)PollField.Duration];
        int queueIndex = (int)p[(int)PollField.QueueIndex];
        long queueVersion = p[(int)PollField.QueueVersion];
        // Read once when the error state begins.
        var lastError = state != (int)PlayState.Error ? new LastErrorReply()
            : _last.State == state ? new LastErrorReply { Error = _last.LastError, Network = _last.LastErrorNetwork } : engine.LastError();
        // The version moves exactly when the now-playing JSON does, a Connect device's included.
        long nowVersion = p[(int)PollField.NowPlayingVersion];
        if (nowVersion != _nowVersion)
        {
            _nowVersion = nowVersion;
            var now = Dto.Read(engine.NowPlayingUtf8(), WireJson.Default.Track);
            _nowId = now.Id;
            _nowTrack = _nowId.Length > 0 ? now : null;
        }
        var s = _last with
        {
            State = state, Pos = pos, Dur = dur, Finished = finished, NowId = _nowId, NowTrack = _nowTrack,
            QueueIndex = queueIndex, QueueVersion = queueVersion, LastError = lastError.Error, LastErrorNetwork = lastError.Network,
            Slow = slow, QueueOpGen = queueOpGen, ReadTick = readTick, PlayOkGen = playOkGen,
            PlaysInFlight = playsInFlight, DispatchGen = dispatchGen, StopsInFlight = stopsInFlight,
            OfflineVersion = p[(int)PollField.OfflineVersion], DownloadsVersion = p[(int)PollField.DownloadsVersion],
        };
        if (slow)
        {
            s = s with
            {
                Preview = (PlayState)state is PlayState.Loading or PlayState.Playing or PlayState.Paused && engine.IsPreview(),
                FavoritesVersion = p[(int)PollField.FavoritesVersion],
            };
            // The strings and the rest only when the engine's version of them moved.
            long settingsVersion = p[(int)PollField.SettingsVersion];
            if (settingsVersion != _settingsVersion)
            {
                _settingsVersion = settingsVersion;
                s = s with
                {
                    Format = engine.Format(),
                    FormatChip = engine.FormatChip(),
                    Repeat = engine.Repeat(),
                    Shuffle = engine.Shuffle(),
                    Volume = engine.Volume(),
                    Connected = engine.Connected(),
                    SessionExpired = engine.SessionExpired(),
                    Private = engine.Private(),
                };
            }
            long elsewhereVersion = p[(int)PollField.ElsewhereVersion];
            if (elsewhereVersion != _elsewhereVersion)
            {
                _elsewhereVersion = elsewhereVersion;
                _elsewhere = engine.Elsewhere();
            }
            s = s with { Elsewhere = _elsewhere };
        }
        _last = s;
        return s;
    }
}

internal sealed partial class Player
{
    private CancellationTokenSource? _pollCts;
    private int _snapQueued, _slowNow;
    // Released by every command, so the poll reads its effect at once.
    private readonly SemaphoreSlim _wake = new(0, 1);
    private bool _visible = true;
    internal string _engineNowId = "";
    private long _posBase, _posBaseTick;

    internal void StartPolling()
    {
        if (_pollCts != null) return;
        var cts = new CancellationTokenSource();
        _pollCts = cts;
        Wake();
        _ = Task.Run(() => PollLoop(cts.Token));
    }

    public void StopPolling()
    {
        _pollCts?.Cancel();
        _pollCts = null;
        DeezerCore.DZWakeChange(); // a hidden wait returns and sees the cancel
        _positionTimer.Stop();
    }

    public bool Visible => _visible;
    // The window was shown, or hidden or minimized.
    public event Action? VisibleChanged;

    public void SetVisible(bool visible)
    {
        bool changed = visible != _visible;
        _visible = visible;
        UpdateClock();
        Wake();
        if (changed)
        {
            // Out of sight the engine renders the audio ahead, played without entering it, and runs
            // on one thread; the equalizer's changes are then heard after the few seconds ahead.
            DeezerCore.DZSetBackground(visible ? 0 : 1);
            VisibleChanged?.Invoke();
        }
    }

    private async Task PollLoop(CancellationToken ct)
    {
        var reader = new EngineSnapReader(new NativeEngineReads());
        EngineSnap? sent = null;
        int tick = 0, delay = Timing.PollBackoffMs;
        long changeGen = 0;
        bool pending = false, waitChange = false;
        while (!ct.IsCancellationRequested)
        {
            if (waitChange && !pending)
            {
                // Waiting for the engine (waitChange above); a command or showing the window releases it
                // (Wake).
                changeGen = DeezerCore.DZWaitChange(changeGen, Timing.ChangeWaitMs);
                _wake.Wait(0);
                if (ct.IsCancellationRequested) return;
            }
            else
            {
                // A wake or read that met a snapshot still queued for the UI thread is retried shortly.
                int wait = pending ? Timing.PollFastMs : delay;
                try { await _wake.WaitAsync(wait, ct).ConfigureAwait(false); }
                catch (OperationCanceledException) { return; }
            }
            pending = Volatile.Read(ref _snapQueued) == 1;
            if (pending) continue;
            bool forced = Interlocked.Exchange(ref _slowNow, 0) == 1;
            bool slow = ReadsSlow(delay, tick++) | forced;
            // Memory reads of the engine and its own JSON: nothing outside the app can fail them.
            var s = reader.Read(0, Volatile.Read(ref _playOkGen), Volatile.Read(ref _playsInFlight), Volatile.Read(ref _playDispatchGen), slow, Volatile.Read(ref _stopsInFlight));
            // A play in flight shows as Loading, whatever the engine still reports.
            delay = PollDelay(Volatile.Read(ref _playsInFlight) > 0 ? PlayState.Loading : (PlayState)s.State, Volatile.Read(ref _visible));
            // No position moves on screen (hidden, or nothing plays): the engine says when something
            // changed, its state, the favorites, offline music, downloads, a Connect device.
            var shown = (PlayState)s.State;
            waitChange = !(Volatile.Read(ref _visible) && shown is PlayState.Playing) && shown != PlayState.Loading
                && Volatile.Read(ref _playsInFlight) == 0 && Volatile.Read(ref _stopsInFlight) == 0;
            // A snapshot equal to the last one sent has nothing for the UI thread, a slow one too (its
            // settings are compared); one asked for after an own change always goes through.
            if (!forced && sent is { } last && s.SameAs(last)) continue;
            sent = s;
            Volatile.Write(ref _snapQueued, 1);
            if (!_dq.TryEnqueue(() =>
            {
                Volatile.Write(ref _snapQueued, 0);
                if (!ct.IsCancellationRequested) Apply(s);
            }))
                Volatile.Write(ref _snapQueued, 0);
        }
    }

    // At the idle cadence every poll reads the slow fields, so a remote's changes show while paused.
    internal static bool ReadsSlow(int delay, int tick) => delay == Timing.PollBackoffMs || tick % Timing.SlowPollEvery == 0;

    internal static int PollDelay(PlayState state, bool visible) => state switch
    {
        // Loading too: an auto-advance between two songs shows at once, not a second late.
        PlayState.Playing or PlayState.Loading when visible => Timing.PollFastMs,
        PlayState.Playing or PlayState.Loading => Timing.PollSlowMs,
        _ => Timing.PollBackoffMs,
    };

    // The position timer runs only while playing with the window visible.
    private void UpdateClock()
    {
        bool run = State == PlayState.Playing && _visible && _pollCts != null;
        if (run && !_positionTimer.IsRunning) _positionTimer.Start();
        else if (!run) _positionTimer.Stop();
    }

    // A change made in the engine (a queued album): the poll reads it now, not at its next period.
    public void PollNow() => Wake();

    // A setting changed in the engine: the poll reads the slow fields now.
    public void PollSlowNow()
    {
        Volatile.Write(ref _slowNow, 1);
        Wake();
    }

    // Two commands can land before the poll takes the first wake: one is enough. A hidden wait
    // on the engine returns too (only a running poll waits: before it the engine may still load).
    private void Wake()
    {
        try { _wake.Release(); }
        catch (SemaphoreFullException) { }
        if (_pollCts != null) DeezerCore.DZWakeChange();
    }

    private void SetPositionBase(long pos, long atTick)
    {
        _posBase = pos;
        _posBaseTick = atTick;
    }

    private void AdvancePosition()
    {
        long pos = _posBase + (Environment.TickCount64 - _posBaseTick);
        if (DurationMs > 0 && pos > DurationMs) pos = DurationMs;
        if (pos == PositionMs) return;
        PositionMs = pos;
        PositionChanged?.Invoke();
    }

    internal void Apply(EngineSnap s)
    {
        long now = Environment.TickCount64;
        bool stateChanged = false, positionChanged = false;
        var engineState = (PlayState)s.State;
        // DZPlayItem keeps the old stream Playing until the new one starts: only a real start clears the streak.
        bool currentPlayStarted = Volatile.Read(ref _playOkGen) == _playDispatchGen;
        if (engineState == PlayState.Playing && currentPlayStarted) _playFailures = 0;
        if (s.Slow) _library.FollowFavorites(s.FavoritesVersion);
        // Offline music and downloads are read when the engine's version of them moves: no timers.
        App.Offline.Follow(s.OfflineVersion);
        App.Downloads.Follow(s.DownloadsVersion);
        // The engine plays the queue: its rows and cursor are read again when they moved.
        if (s.QueueVersion != Interlocked.Read(ref _queueVersion) || s.QueueIndex != _engineIndex) PullEngineQueue();

        // While a play is in flight the engine's state, position, length and now-playing are the old
        // stream's (also for the same id played again, and for an intermediate play of quick skips):
        // a play resolving when the snapshot was read or now, or dispatched since the read.
        bool inFlight = s.PlaysInFlight > 0 || s.DispatchGen != _playDispatchGen || Volatile.Read(ref _playsInFlight) > 0;

        // Now playing as the engine sees it: auto-advance, control-API plays, a Connect device. The id
        // counts as seen only once its track is shown.
        if (!inFlight && s.NowId.Length > 0 && s.NowId != _engineNowId)
        {
            var t = s.NowId == Current?.Id ? Current : _queue.Find(x => x.Id == s.NowId) ?? s.NowTrack;
            if (t != null)
            {
                _engineNowId = s.NowId;
                if (t != Current) SetCurrent(t, fromStart: false);
            }
        }
        // What the playing station plays now, read with each now-playing version.
        var live = !inFlight && s.NowTrack is { IsLive: true } liveTrack && liveTrack.Id == Current?.Id ? liveTrack : null;
        if (!ReferenceEquals(live, LiveNow))
        {
            LiveNow = live;
            TrackChanged?.Invoke();
        }

        // The engine plays what it started by itself (a remote, the control API): the kept resume
        // point is no longer the next play's. Not while a stop was queued at the read: that is the stopped track.
        if (!inFlight && s.StopsInFlight == 0 && engineState is PlayState.Playing or PlayState.Paused)
        {
            _resumeTrack = null;
            _resumeMs = 0;
        }
        // Position and length belong to the title shown only when the engine plays that title.
        bool otherTrack = inFlight || (s.NowId.Length > 0 && s.NowId != Current?.Id) || _resumeTrack != null;
        var state = inFlight ? PlayState.Loading : engineState;
        if (state != State)
        {
            State = state;
            stateChanged = true;
            UpdateClock();
        }
        if (!otherTrack && s.Dur > 0 && s.Dur != DurationMs)
        {
            DurationMs = s.Dur;
            positionChanged = true;
        }
        // A snapshot is adopted only once no send is pending and it was read after the last one landed.
        // While playing, the clock carries the position: it is re-based only when it has drifted.
        if (!otherTrack && !_seekPump.Busy && s.ReadTick > _lastSeekTick)
        {
            long pos = s.Dur > 0 && s.Pos > s.Dur ? s.Dur : s.Pos;
            long engine = state == PlayState.Playing ? pos + (now - s.ReadTick) : pos;
            if (s.Dur > 0 && engine > s.Dur) engine = s.Dur;
            if (state != PlayState.Playing || stateChanged || Math.Abs(engine - PositionMs) > Timing.PositionDriftMs)
            {
                if (engine != PositionMs) positionChanged = true;
                SetPositionBase(pos, state == PlayState.Playing ? s.ReadTick : now);
                PositionMs = engine;
            }
        }

        // A stream failure, once per play, after the adoption above so a failed auto-advance skips from
        // its row. It is this play's only when this play had started before the snapshot was read.
        if (state == PlayState.Error && !IsCasting && s.PlayOkGen == _playDispatchGen && _errHandledGen != _playDispatchGen)
        {
            _errHandledGen = _playDispatchGen;
            OnPlayFailed(_playDispatchGen, s.LastError, s.LastErrorNetwork);
        }

        if (s.Slow) stateChanged |= ApplySlow(s);
        if (positionChanged) PositionChanged?.Invoke();
        if (stateChanged) StateChanged?.Invoke();
    }

    internal bool ApplySlow(EngineSnap s)
    {
        bool changed = false;
        if (s.Format != Format || s.FormatChip != FormatChip)
        {
            Format = s.Format;
            FormatChip = s.FormatChip;
            changed = true;
        }
        if (s.Preview != IsPreview)
        {
            IsPreview = s.Preview;
            changed = true;
        }
        if (_transportPending == 0 && s.ReadTick > _lastTransportTick)
        {
            if (s.Repeat != Repeat)
            {
                Repeat = s.Repeat;
                changed = true;
            }
            // A remote's change: the engine reorders, the next read shows it.
            if (s.Shuffle != Shuffle)
            {
                Shuffle = s.Shuffle;
                changed = true;
            }
        }

        if (!_volumePump.Busy && s.ReadTick > _lastVolumeTick && Math.Abs(Volume - s.Volume) > Steps.VolumeSame)
        {
            Volume = s.Volume;
            if (!IsCasting) _settings.Volume = s.Volume;
            VolumeChanged?.Invoke();
        }

        if (s.Connected != CastAddress) SetCast(s.Connected, "");
        if (s.Elsewhere is { } away && away != Elsewhere)
        {
            Elsewhere = away;
            ElsewhereChanged?.Invoke();
        }
        PlaybackOptions.FollowPrivate(s.Private);
        if (s.SessionExpired != _sessionExpired)
        {
            _sessionExpired = s.SessionExpired;
            if (_sessionExpired) SessionExpired?.Invoke();
        }
        return changed;
    }
}

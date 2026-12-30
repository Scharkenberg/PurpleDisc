// The play queue is the engine's: it plays, advances, preloads, skips what Deezer streams
// nowhere and keeps the queue across launches. The player sends each edit on the play chain and
// shows the engine's rows in play order (the shuffled cycle from the playing row while shuffle is
// on), read again when the queue's version or cursor moves.

using System;
using System.Buffers;
using System.Collections.Generic;
using System.Linq;
using System.Text;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

namespace PurpleDisc;

internal sealed partial class Player
{
    // The rows shown, in play order, and each one's place in the engine queue.
    private List<Track> _queue = new();
    private List<int> _rows = new();
    private int _queueIndex = -1;
    // The engine queue's version and cursor the rows were read at; -1 before the first read.
    private long _queueVersion = -1;
    private int _engineIndex = -1;
    private bool _pullingQueue, _pullAgain;
    private long _queueEdits; // edits so far: a pull that ran across one leaves the queue to be read again

    // Plays and edits run on one ordered chain; a newer play supersedes a queued one.
    internal Task _playChain = Task.CompletedTask;
    internal int _playDispatchGen;
    private int _playFailures;
    internal int _playOkGen = -1;
    internal int _errHandledGen = -1;
    internal int _playsInFlight;
    // The restored row's first play starts here (a seek before it moves it), else 0.
    private Track? _resumeTrack;
    private long _resumeMs;

    private bool HasCurrent => _queueIndex >= 0 && _queueIndex < _queue.Count;

    // The list a row was played from, for Deezer's listen log: the engine keeps it with the row.
    internal ListenContext ContextOf(Track t) => t.CtxType.Length > 0 ? new(t.CtxType, t.CtxId) : ListenContext.None;

    public void Play(IReadOnlyList<Track> list, int index, ListenContext listen)
    {
        if (index < 0 || index >= list.Count) return;
        var rows = WithContext(list, listen);
        // Shown at once; the engine's own order (shuffled, or a station alone) comes with the next read.
        Show(rows, index, Enumerable.Range(0, rows.Count).ToList());
        string json = RowsJson(rows);
        _playFailures = 0;
        DispatchPlay(rows[index], () => DeezerCore.DZQueuePlay(json, index));
    }

    public void PlayAt(int index)
    {
        if (index < 0 || index >= _queue.Count || index == _queueIndex) return;
        int row = _rows[index];
        MoveCursor(index);
        DispatchPlay(_queue[index], () => DeezerCore.DZQueueJump(row));
    }

    public void Next()
    {
        if (!HasNext) return;
        DispatchPlay(null, () => { DeezerCore.DZNext(); return DeezerCore.PlayStarted; });
    }

    public void Prev()
    {
        if (_queue.Count == 0) return;
        DispatchPlay(null, () => { DeezerCore.DZPrevious(); return DeezerCore.PlayStarted; });
    }

    // The play of the current row: a stopped or failed queue, the restored one.
    private void PlayCurrent()
    {
        if (!HasCurrent) return;
        int row = _rows[_queueIndex];
        DispatchPlay(_queue[_queueIndex], () => DeezerCore.DZQueueJump(row));
    }

    private void MoveCursor(int index)
    {
        _queueIndex = index;
        QueueChanged?.Invoke(new(QueueChangeKind.Cursor));
    }

    private void SetCurrent(Track t, bool fromStart)
    {
        Current = t;
        if (fromStart)
        {
            SetPositionBase(0, Environment.TickCount64);
            PositionMs = 0;
            DurationMs = t.DurationMs;
        }
        TrackChanged?.Invoke();
        if (fromStart) PositionChanged?.Invoke();
    }

    // A play on the chain: `play` returns DZPlayItem's codes (started, failed, superseded). t, the
    // row it starts, shows at once; null for Next and Previous, whose row the poll reads.
    private void DispatchPlay(Track? t, Func<int> play)
    {
        long resumeMs = t != null && t == _resumeTrack ? _resumeMs : 0;
        _resumeTrack = null;
        _resumeMs = 0;
        if (t != null)
        {
            SetCurrent(t, fromStart: true);
            if (resumeMs > 0)
            {
                PositionMs = resumeMs;
                SetPositionBase(resumeMs, Environment.TickCount64);
            }
        }
        int gen = ++_playDispatchGen;
        Interlocked.Increment(ref _playsInFlight);
        Chain(() =>
        {
            try
            {
                if (gen != Volatile.Read(ref _playDispatchGen)) return;
                Wake();
                int r = play();
                if (gen != Volatile.Read(ref _playDispatchGen)) return;
                if (r == DeezerCore.PlaySuperseded)
                {
                    _dq.TryEnqueue(() => _playFailures = 0);
                    return;
                }
                if (r == 0)
                {
                    var err = DeezerCore.LastError();
                    _dq.TryEnqueue(() => OnPlayFailed(gen, err.Error, err.Network));
                    return;
                }
                Volatile.Write(ref _playOkGen, gen);
                if (resumeMs > 0) DeezerCore.DZSeek(resumeMs);
            }
            finally { Interlocked.Decrement(ref _playsInFlight); }
        });
        if (State == PlayState.Loading) return;
        State = PlayState.Loading;
        UpdateClock();
        StateChanged?.Invoke();
    }

    private void Chain(Action call) => _playChain = _playChain.ContinueWith(_ =>
    {
        try { call(); }
        finally { Wake(); }
    }, TaskScheduler.Default);

    // An edit of the engine queue on the play chain, after any play still resolving; the poll
    // then reads the queue it left.
    private void Edit(Action call) => Chain(() =>
    {
        call();
        Interlocked.Increment(ref _queueEdits);
        Interlocked.Exchange(ref _queueVersion, -2); // read again whatever the version says
    });

    // A shuffle or repeat change waits behind any play still resolving; until it has landed (and for
    // the hold after), the poll would read the engine's old value, so it adopts nothing meanwhile.
    private void SendTransport(Action call)
    {
        _transportPending++;
        Chain(() =>
        {
            try { call(); }
            finally
            {
                _dq.TryEnqueue(() =>
                {
                    _transportPending--;
                    _lastTransportTick = Environment.TickCount64;
                });
            }
        });
    }

    // After any play still loading on the chain, so that track cannot start afterwards. Until its
    // DZStop ran, the engine still plays the stopped track.
    private void StopPlayback()
    {
        _playDispatchGen++;
        Interlocked.Increment(ref _stopsInFlight);
        Chain(() =>
        {
            try { DeezerCore.DZStop(); }
            finally { Interlocked.Decrement(ref _stopsInFlight); }
        });
    }

    // Stops queued on the chain whose DZStop has not run yet.
    internal int _stopsInFlight;

    // Playback stops (Don't recommend on the last track).
    public void Stop() => StopPlayback();

    // A manual Next has a track to go to.
    public bool HasNext => _queueIndex + 1 < _queue.Count || (Repeat == RepeatMode.All && _queue.Count > 1);

    // A play that did not start: a lost network stops and keeps the place; a station is not
    // skipped; a track is stepped over (the engine's Next skips what Deezer streams nowhere) until
    // the engine's limit, then playback stops and says why.
    private void OnPlayFailed(int gen, string err, bool network = false)
    {
        if (gen != _playDispatchGen) return;
        _errHandledGen = gen;
        if (network)
        {
            StopPlayback();
            if (Current != null && !Current.IsEpisode && PositionMs > 0)
            {
                _resumeTrack = Current;
                _resumeMs = PositionMs;
            }
            Failed?.Invoke(new(Loc.S("NoInternet_Title"), Loc.S("NoInternet_Body")));
            return;
        }
        string reason = err.Length > 0 ? err : Loc.S("Playback_FailBody");
        if (Refuses("queue"))
        {
            StopPlayback();
            Failed?.Invoke(new(Loc.S("Radio_Unplayable"), reason));
            return;
        }
        _playFailures++;
        if (Rules.GiveUp(_playFailures) || !HasNext)
        {
            _playFailures = 0;
            StopPlayback();
            Failed?.Invoke(new(Loc.S("Playback_FailTitle"), HasNext ? Loc.S("Playback_StoppedBody") : reason));
            return;
        }
        Failed?.Invoke(new(Loc.S("Playback_FailTitle"), reason + "\n" + Loc.S("Playback_Skipping"), Warning: true));
        Next();
    }

    // Plays what another player of the account plays: its whole queue from where it stands when
    // it is an Purple Disc on this network, else the track alone.
    public async void PlayHere(Track t)
    {
        int gen = _playDispatchGen;
        var q = await Task.Run(() => DeezerCore.TakeOver(t.Id));
        PlayTakenOver(t, q, gen);
    }

    // The other player's queue, unless a play started here since it was asked for (gen).
    internal void PlayTakenOver(Track t, TakeOver q, int gen)
    {
        if (gen != _playDispatchGen) return;
        if (q.Tracks.Count == 0)
        {
            Play((Track[])[t], 0, ListenContext.None);
            return;
        }
        int i = Math.Clamp(q.Index, 0, q.Tracks.Count - 1);
        SetRepeat(q.Repeat switch { "all" => RepeatMode.All, "one" => RepeatMode.One, _ => RepeatMode.Off });
        if (Shuffle) SetShuffle(false);
        _resumeTrack = q.PositionMs > 0 ? q.Tracks[i] : null;
        _resumeMs = q.PositionMs;
        Play(q.Tracks, i, ListenContext.None);
    }

    public void SetShuffle(bool on)
    {
        if (on == Shuffle) return;
        Shuffle = on;
        // The engine keeps the shuffled cycle, and the natural order for when it ends.
        SendTransport(() => DeezerCore.DZSetShuffle(on ? 1 : 0));
        Edit(() => { });
        StateChanged?.Invoke();
    }

    // Under shuffle the rows show in play order: moving one would move it in the natural order
    // the engine keeps, not where it shows, so the queue pane offers no reordering then.
    public bool CanReorder => !Shuffle;

    public void Move(int from, int to)
    {
        if (!CanReorder || from < 0 || from >= _queue.Count || to < 0 || to >= _queue.Count || from == to) return;
        var t = _queue[from];
        _queue.RemoveAt(from);
        _queue.Insert(to, t);
        if (from == _queueIndex) _queueIndex = to;
        else if (from < _queueIndex && to >= _queueIndex) _queueIndex--;
        else if (from > _queueIndex && to <= _queueIndex) _queueIndex++;
        int ef = _rows[from], et = _rows[to];
        Edit(() => DeezerCore.DZQueueMove(ef, et));
        QueueChanged?.Invoke(new(QueueChangeKind.Move, from, to));
    }

    // Removing the playing row plays the one after it (the engine's rule).
    public void RemoveAt(int i)
    {
        if (i < 0 || i >= _queue.Count) return;
        int row = _rows[i];
        bool wasCurrent = i == _queueIndex;
        _queue.RemoveAt(i);
        _rows.RemoveAt(i);
        for (int k = 0; k < _rows.Count; k++)
            if (_rows[k] > row) _rows[k]--;
        if (_queue.Count == 0) _queueIndex = -1;
        else if (wasCurrent && _queueIndex >= _queue.Count) _queueIndex = _queue.Count - 1;
        else if (!wasCurrent && i < _queueIndex) _queueIndex--;
        Edit(() => DeezerCore.DZQueueRemove(row));
        if (wasCurrent && HasCurrent) SetCurrent(_queue[_queueIndex], fromStart: true);
        QueueChanged?.Invoke(new(QueueChangeKind.Remove, i));
    }

    // Clear queue: the playing track and those before it stay; what follows goes (DZClearQueue).
    public void ClearQueue()
    {
        if (_queue.Count == 0) return;
        Edit(DeezerCore.DZClearQueue);
        int keep = HasCurrent ? _queueIndex + 1 : 0;
        Show(_queue.GetRange(0, keep), keep - 1, _rows.GetRange(0, keep));
    }

    public void PlayNext(Track t) => PlayNext(new[] { t }, ContextOf(t));

    public void Enqueue(Track t) => Enqueue(new[] { t }, ContextOf(t));

    // Right after the playing row; with nothing queued they play.
    public void PlayNext(IReadOnlyList<Track> tracks, ListenContext listen)
    {
        if (PlayIfIdle(tracks, listen)) return;
        string json = RowsJson(WithContext(tracks, listen));
        Edit(() => DeezerCore.DZQueueInsertNext(json));
    }

    // After the playing row and the rows placed there before (Deezer's Add to queue).
    public void Enqueue(IReadOnlyList<Track> tracks, ListenContext listen)
    {
        if (PlayIfIdle(tracks, listen)) return;
        string json = RowsJson(WithContext(tracks, listen));
        Edit(() => DeezerCore.DZQueueAppend(json));
    }

    // True when nothing was queued, so the tracks started a queue of their own (or there are none).
    private bool PlayIfIdle(IReadOnlyList<Track> tracks, ListenContext listen)
    {
        if (tracks.Count == 0) return true;
        if (HasCurrent) return false;
        Play(tracks, 0, listen);
        return true;
    }

    // The tracks as rows of a list: each keeps the list it was played from.
    private static List<Track> WithContext(IReadOnlyList<Track> tracks, ListenContext listen) =>
        tracks.Select(t => t.CtxType.Length > 0 || listen.Type.Length == 0 ? t : t.WithContext(listen.Type, listen.Id)).ToList();

    private void Show(List<Track> rows, int index, List<int> engineRows)
    {
        _queue = rows;
        _rows = engineRows;
        _queueIndex = rows.Count == 0 ? -1 : Math.Clamp(index, 0, rows.Count - 1);
        QueueChanged?.Invoke(new(QueueChangeKind.Reset));
    }

    // The engine queue moved (a play, an edit, an advance, a remote): its rows in play order,
    // keeping the row objects shown where the same track holds the same place.
    private async void PullEngineQueue()
    {
        if (_pullingQueue)
        {
            _pullAgain = true; // owed once the running pull ends
            return;
        }
        _pullingQueue = true;
        try
        {
            long edits = Interlocked.Read(ref _queueEdits);
            var reply = await Task.Run(DeezerCore.Queue);
            if (reply.Version < 0) return;
            Interlocked.Exchange(ref _queueVersion, reply.Version);
            if (Interlocked.Read(ref _queueEdits) != edits) Interlocked.Exchange(ref _queueVersion, -2); // an edit landed meanwhile
            _engineIndex = reply.Index;
            var byId = new Dictionary<string, Queue<Track>>();
            foreach (var t in _queue)
            {
                if (!byId.TryGetValue(t.Id, out var q)) byId[t.Id] = q = new Queue<Track>();
                q.Enqueue(t);
            }
            Track Local(Track t) => byId.TryGetValue(t.Id, out var q) && q.TryDequeue(out var local) && local.CtxType == t.CtxType ? local : t;
            List<int> order = reply.Order is { Count: > 0 } o ? o.ToList() : Enumerable.Range(0, reply.Tracks.Count).ToList();
            var rows = order.Where(i => i >= 0 && i < reply.Tracks.Count).Select(i => Local(reply.Tracks[i])).ToList();
            int shown = reply.Order is { Count: > 0 } ? 0 : reply.Index;
            Show(rows, shown, order);
            if (HasCurrent && Current == null && State is PlayState.Stopped)
            {
                // A restored queue: its row shows stopped where it was left.
                var cur = _queue[_queueIndex];
                long at = await Task.Run(DeezerCore.DZQueueResumeMS);
                SetCurrent(cur, fromStart: true);
                if (at > 0 && !cur.IsEpisode)
                {
                    _resumeTrack = cur;
                    _resumeMs = at;
                    PositionMs = at;
                    SetPositionBase(at, Environment.TickCount64);
                    PositionChanged?.Invoke();
                }
            }
        }
        finally
        {
            _pullingQueue = false;
            if (_pullAgain)
            {
                _pullAgain = false;
                PullEngineQueue();
            }
        }
    }

    // Rows as the engine queue takes them (bridge.Track): kind and list each.
    private static string RowsJson(IReadOnlyList<Track> rows)
    {
        var buf = new ArrayBufferWriter<byte>();
        using (var w = new Utf8JsonWriter(buf, new JsonWriterOptions { Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping }))
        {
            w.WriteStartArray();
            foreach (var t in rows) WriteRow(w, t);
            w.WriteEndArray();
        }
        return Encoding.UTF8.GetString(buf.WrittenSpan);
    }

    private static void WriteRow(Utf8JsonWriter w, Track t)
    {
        w.WriteStartObject();
        w.WriteString("id", t.Id);
        w.WriteString("name", t.Name);
        w.WriteNumber("durationMs", t.DurationMs);
        w.WriteString("artistLine", t.ArtistLine);
        w.WriteString("artistId", t.ArtistId);
        w.WriteStartArray("artists");
        if (t.ArtistId.Length > 0 || t.ArtistLine.Length > 0)
        {
            w.WriteStartObject();
            w.WriteString("id", t.ArtistId);
            w.WriteString("name", t.ArtistLine);
            w.WriteEndObject();
        }
        w.WriteEndArray();
        w.WriteString("albumId", t.AlbumId);
        w.WriteString("albumName", t.AlbumName);
        w.WriteString("artworkUrl", t.ArtworkUrl);
        w.WriteBoolean("explicit", t.IsExplicit);
        if (t.Unavailable) w.WriteBoolean("unavailable", true);
        w.WriteString("kind", t.Kind);
        if (t.IsLive)
        {
            w.WriteBoolean("live", true);
            w.WriteString("station", t.Station.Length > 0 ? t.Station : t.Name);
        }
        if (t.CtxType.Length > 0)
        {
            w.WriteString("ctxType", t.CtxType);
            w.WriteString("ctxId", t.CtxId);
        }
        w.WriteEndObject();
    }
}

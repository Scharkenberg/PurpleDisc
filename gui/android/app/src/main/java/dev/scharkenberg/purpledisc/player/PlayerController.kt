package dev.scharkenberg.purpledisc.player

import android.content.Context
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Elsewhere
import dev.scharkenberg.purpledisc.engine.heartKey
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.engine.Json
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.LastError
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.QueueSnapshot
import dev.scharkenberg.purpledisc.engine.Station
import dev.scharkenberg.purpledisc.engine.Track
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import dev.scharkenberg.purpledisc.engine.DownloadJob
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ProcessLifecycleOwner
import org.json.JSONArray
import java.io.File
import java.io.IOException
import org.json.JSONObject
import dev.scharkenberg.purpledisc.data.Favorites

/** A queue row: [uid] tells two rows of the same track apart and survives moves. */
data class QueueEntry(val uid: Long, val track: Track)

data class PlayerState(
    val current: Track? = null,
    val state: Int = Engine.STOPPED,
    val volume: Double = 1.0,
    val format: String = "",
    val formatChip: String = "",
    val queue: List<QueueEntry> = emptyList(),
    val index: Int = -1,
    val connectedDevice: String = "",
    val repeatMode: Int = 0, // 0=off, 1=all, 2=one
    val shuffle: Boolean = false,
    // What another session of the account plays, while it counts as playing there.
    val elsewhere: Elsewhere? = null,
    // The stream is Deezer's 30-second preview.
    val preview: Boolean = false,
) {
    val isPlaying: Boolean get() = state == Engine.PLAYING

    // Nothing plays here (nor on a Connect device) while another session plays.
    val showElsewhere: Boolean get() =
        elsewhere != null && connectedDevice.isBlank() && state != Engine.PLAYING && state != Engine.LOADING

    val hasNext: Boolean get() = index + 1 < queue.size || (repeatMode == 1 && queue.size > 1)
    val hasPrev: Boolean get() = queue.isNotEmpty() && index >= 0
}

/** The play position and the track's length, apart from [PlayerState] as they change every tick. */
data class Progress(val positionMs: Long = 0L, val durationMs: Long = 0L)

/** One-shot outcomes the app shell shows as a snackbar. */
sealed interface PlayerEvent {
    data class DownloadStarted(val name: String) : PlayerEvent

    // Nothing ahead in the queue is available on Deezer; playback stopped.
    data object Unavailable : PlayerEvent
    data class DownloadSaved(val name: String, val path: String) : PlayerEvent
    data class DownloadFailed(val name: String, val error: String) : PlayerEvent
    data class DownloadCanceled(val name: String) : PlayerEvent

    // An album or playlist download: [name] is the collection's.
    data class BatchDone(val name: String, val saved: Int, val failed: Int, val error: String) : PlayerEvent

    // The engine refused an offline pin; [error] is its reason, blank when the reply could not be read.
    data class OfflineFailed(val name: String, val error: String) : PlayerEvent

    // A track could not play, and playback skips to the next or stops; [several]: it stopped
    // after several failures in a row.
    data class PlayFailed(val reason: String, val skipping: Boolean, val several: Boolean = false) : PlayerEvent
    data object NoInternet : PlayerEvent
    data object RadioEmpty : PlayerEvent
    data object ConnectFailed : PlayerEvent
}

/** The snackbar line for [event]. */
fun eventMessage(context: Context, event: PlayerEvent): String = when (event) {
    PlayerEvent.Unavailable -> context.getString(R.string.track_unavailable)
    is PlayerEvent.DownloadStarted -> context.getString(R.string.download_started, event.name)
    is PlayerEvent.DownloadSaved ->
        if (event.path.isBlank()) context.getString(R.string.download_saved_generic, event.name)
        else context.getString(R.string.download_saved, event.path)
    is PlayerEvent.DownloadFailed, is PlayerEvent.OfflineFailed -> {
        val error = if (event is PlayerEvent.DownloadFailed) event.error else (event as PlayerEvent.OfflineFailed).error
        if (error.isBlank()) context.getString(R.string.download_failed_generic) else context.getString(R.string.download_failed, error)
    }
    is PlayerEvent.DownloadCanceled -> context.getString(R.string.download_canceled, event.name)
    is PlayerEvent.BatchDone -> when {
        event.saved == 0 && event.error.isNotBlank() -> context.getString(R.string.download_failed, event.error)
        event.saved == 0 -> context.getString(R.string.download_failed_generic)
        event.failed > 0 -> context.getString(R.string.download_batch_partial, event.saved, event.failed)
        else -> context.resources.getQuantityString(R.plurals.download_batch_saved, event.saved, event.saved)
    }
    is PlayerEvent.PlayFailed -> {
        val reason = event.reason.ifBlank { context.getString(R.string.playback_failed) }
        when {
            event.several -> context.getString(R.string.playback_stopped)
            event.skipping -> reason + "\n" + context.getString(R.string.playback_skipping)
            else -> reason
        }
    }
    PlayerEvent.NoInternet -> context.getString(R.string.no_internet_title)
    PlayerEvent.RadioEmpty -> context.getString(R.string.radio_failed)
    PlayerEvent.ConnectFailed -> context.getString(R.string.connect_failed)
}

/**
 * Owns the play queue and polls the engine into [state] and [progress]: it starts the next
 * row when the engine reports a finished track, and mirrors the queue into the engine so
 * remotes see it.
 */
class PlayerController(private val scope: CoroutineScope) {

    private val _state = MutableStateFlow(PlayerState())
    val state: StateFlow<PlayerState> = _state.asStateFlow()

    private val _progress = MutableStateFlow(Progress())
    val progress: StateFlow<Progress> = _progress.asStateFlow()

    // Buffered so an emit from the player's own scope never waits for a collector.
    private val _events = MutableSharedFlow<PlayerEvent>(extraBufferCapacity = 8)
    val events: SharedFlow<PlayerEvent> = _events.asSharedFlow()

    // True once Deezer refused the account's login since it signed in.
    private val _sessionExpired = MutableStateFlow(false)
    val sessionExpired: StateFlow<Boolean> = _sessionExpired.asStateFlow()

    // Set at sign-in: downloads and offline copies are for paid plans.
    var premium: Boolean = false

    // Asked before local playback starts or resumes; set by the Application.
    var focus: AudioFocus? = null

    private val local get() = snap.connectedDevice.isBlank()

    /** Playback is this phone's (no Connect device chosen). */
    val playsHere get() = local

    // The engine's queue in play order (the shuffled cycle from the playing row while shuffle is
    // on), each row with its place in the engine queue; read again when its version or cursor moves.
    private var queue: List<QueueEntry> = emptyList()
    private var rows: List<Int> = emptyList()
    private var index: Int = -1
    private var nextUid = 0L
    private var pollJob: Job? = null
    private var ticks = 0
    private var repeatMode: Int = 0
    private var shuffleEnabled: Boolean = false
    // While a start is in flight the poll shows it loading.
    private var startGen: Int = 0
    private var startInFlight: Boolean = false
    // The start that began playing, and the one whose error was handled, so an error is
    // handled once and only for the play it belongs to.
    private var playOkGen = -1
    private var errHandledGen = -1
    private var playFailures = 0
    // A row stopped by a lost network, or restored, starts again where it was.
    private var resumeUid = -1L
    private var resumeMs = 0L
    // The engine queue's version and cursor the rows were read at.
    @Volatile private var readQueueVersion = -1L
    @Volatile private var readQueueIndex = Int.MIN_VALUE

    // >0 while a local repeat or shuffle change travels to the engine, so the poll does not
    // take the engine's old value meanwhile.
    private var modeSendInFlight: Int = 0

    // Liked track ids, so hearts render without a lookup per track.
    val likedIds: StateFlow<Set<String>> = Favorites.liked

    // Tracks the account can play offline, from the engine.
    private val _offlineIds = MutableStateFlow<Set<String>>(emptySet())
    val offlineIds: StateFlow<Set<String>> = _offlineIds.asStateFlow()

    // The last ElsewhereJSON read, and the ElsewhereVersion it was read at.
    private var elsewhereVersion = -1L
    private var elsewhere: Elsewhere? = null

    fun start() {
        if (pollJob?.isActive == true) return
        _sessionExpired.value = false
        readSettingsVersion = -1L // a new session: its settings are read at the first poll
        readQueueVersion = -1L
        refreshOfflineIds()
        pollJob = scope.launch {
            // A Connect route or host switched on wakes a sleeping poll.
            launch { Engine.connectActive.collect { wakePoll() } }
            // A command's wake, every [SLOW_EVERY]th read and every idle one read the slow fields too.
            var woke = true
            while (isActive) {
                val prev = snap
                val hidden = !visible()
                if (hidden != background) {
                    background = hidden
                    withContext(Dispatchers.Default) { Engine.setBackground(hidden) }
                }
                val slow = woke || ticks++ % SLOW_EVERY == 0 || pollDelay() == POLL_IDLE_MS
                val gen = opGen
                snap = withContext(Dispatchers.Default) { read(prev, gen) }
                poll(snap)
                if (slow) Favorites.follow()
                woke = if (canSleep()) {
                    wake.receive()
                    true
                } else if (!startInFlight && !(visible() && (snap.state == Engine.PLAYING || snap.state == Engine.LOADING))) {
                    // No position moves on screen: the engine says when something changed (its
                    // state, the favorites, offline music, downloads, a Connect device), no timed reads.
                    changeGen = withContext(Dispatchers.IO) { Engine.waitChange(changeGen, CHANGE_WAIT_MS) }
                    wake.tryReceive()
                    true
                } else {
                    withTimeoutOrNull(pollDelay()) { wake.receive() } != null
                }
            }
        }
    }

    fun stop() {
        pollJob?.cancel()
        pollJob = null
    }

    // ---- queue ----

    // The list a row was played from, for Deezer's listen log: the engine keeps it with the row.
    private fun withContext(tracks: List<Track>, context: ListenContext): List<Track> =
        tracks.map { if (it.ctxType.isNotEmpty() || context.type.isEmpty()) it else it.copy(ctxType = context.type, ctxId = context.id) }

    /** Plays [tracks] from [startIndex]; [shuffle] also sets the mode first. */
    fun playQueue(tracks: List<Track>, startIndex: Int, context: ListenContext, startMs: Long = 0L, shuffle: Boolean? = null) {
        if (tracks.isEmpty()) return
        if (shuffle != null && shuffle != shuffleEnabled) {
            shuffleEnabled = shuffle
            sendMode { Engine.setShuffle(if (shuffle) 1 else 0) }
        }
        val list = withContext(tracks, context)
        val start = startIndex.coerceIn(0, list.lastIndex)
        // Shown at once; the engine's own order (shuffled, a station alone) comes with the next read.
        queue = list.map { QueueEntry(nextUid++, it) }
        rows = list.indices.toList()
        index = start
        playFailures = 0
        if (startMs > 0) {
            resumeUid = queue[index].uid
            resumeMs = startMs
        }
        startRow(queue[index]) { Engine.queuePlay(queueJson(list), start) }
    }

    fun playSingle(track: Track, context: ListenContext) = playQueue(listOf(track), 0, context)

    /**
     * Plays [tracks] at [index], picked in search results, shaped by the engine's after-search
     * setting: the results, the track alone, or the track at once with its radio, which the
     * engine appends behind it.
     */
    fun playFromSearch(tracks: List<Track>, index: Int, context: ListenContext) {
        val track = tracks.getOrNull(index) ?: return
        val pick = Engine.searchPick(index, tracks.size)
        val from = pick.from.toInt()
        playQueue(tracks.subList(from, pick.to.toInt()), index - from,
            if (pick.radio) ListenContext("track_mix_contextual", track.id) else context)
    }

    // Next and Previous are the engine's: shuffle, repeat, rows Deezer streams nowhere, and
    // Previous's restart from 3 s in.
    fun next() {
        if (!_state.value.hasNext) return
        startRow(null) { Engine.next(); Engine.PLAY_STARTED }
    }

    fun prev() {
        if (queue.isEmpty()) return
        startRow(null) { Engine.previous(); Engine.PLAY_STARTED }
    }

    fun jumpTo(uid: Long) {
        val i = queue.indexOfFirst { it.uid == uid }
        if (i < 0 || i == index) return
        index = i
        val row = rows[i]
        startRow(queue[i]) { Engine.queueJump(row) }
    }

    /** True while a row plays: an album or playlist then goes to the engine queue in one
     *  request (Engine.queueCollection), and the poll shows the result. */
    val followsEngineQueue: Boolean get() = index in queue.indices

    /** True while nothing is queued: an album or playlist queued then plays from its first track. */
    val queueEmpty: Boolean get() = queue.isEmpty()

    /** Inserts [tracks] right after the playing row; with nothing queued they play. */
    fun playNext(tracks: List<Track>, context: ListenContext) {
        if (tracks.isEmpty() || playIfIdle(tracks, context)) return
        val list = withContext(tracks, context)
        edit { Engine.queueInsertNext(queueJson(list)) }
    }

    /** Adds [tracks] after the playing row and the rows placed there before (Deezer's Add to
     *  queue); with nothing queued they play. */
    fun addToQueue(tracks: List<Track>, context: ListenContext) {
        if (tracks.isEmpty() || playIfIdle(tracks, context)) return
        val list = withContext(tracks, context)
        edit { Engine.queueAppend(queueJson(list)) }
    }

    private fun playIfIdle(tracks: List<Track>, context: ListenContext): Boolean {
        if (index in queue.indices) return false
        playQueue(tracks, 0, context)
        return true
    }

    /** Under shuffle the rows show in play order: no reordering then (the engine moves rows in
     *  their natural order). */
    val canReorder: Boolean get() = !shuffleEnabled

    /** Moves the row at [from] to [to]; the playing row keeps playing. */
    fun moveInQueue(from: Int, to: Int) {
        if (!canReorder || from == to || from !in queue.indices || to !in queue.indices) return
        val ef = rows[from]
        val et = rows[to]
        queue = queue.toMutableList().apply { add(to, removeAt(from)) }
        index = when {
            from == index -> to
            from < index && to >= index -> index - 1
            from > index && to <= index -> index + 1
            else -> index
        }
        edit { Engine.queueMove(ef, et) }
        publish()
    }

    /** Removes a row; removing the playing row plays the one after it (the engine's rule). */
    fun removeFromQueue(uid: Long) {
        val i = queue.indexOfFirst { it.uid == uid }
        if (i < 0) return
        val row = rows[i]
        queue = queue.filterIndexed { k, _ -> k != i }
        rows = rows.filterIndexed { k, _ -> k != i }.map { if (it > row) it - 1 else it }
        index = when {
            queue.isEmpty() -> -1
            i < index -> index - 1
            else -> index.coerceAtMost(queue.lastIndex)
        }
        edit { Engine.queueRemove(row) }
        publish()
    }

    /** Clear queue: the playing row and those before it stay, what follows goes (the engine's). */
    fun clearQueue() {
        if (queue.isEmpty()) return
        edit { Engine.clearQueue() }
        queue = if (index >= 0) queue.take(index + 1) else emptyList()
        rows = rows.take(queue.size)
        index = queue.lastIndex
        publish()
    }

    // An edit of the engine queue, then a read of what it left.
    private fun edit(block: suspend () -> Unit) {
        opGen++
        scope.launch {
            block()
            readQueueVersion = -2L
            wakePoll()
        }
    }

    // ---- transport ----

    private val stoppedOrErrored get() = _state.value.state.let { it == Engine.STOPPED || it == Engine.ERROR }

    // The engine's toggle only flips playing and paused: from stopped or errored the row starts.
    fun togglePause() {
        if (_state.value.isPlaying) pause() else resume()
    }

    // A pause while a start resolves: the engine's play clears it, so it is made again after.
    private var pauseAfterStart = false

    fun pause() {
        if (startInFlight) pauseAfterStart = true
        control { Engine.pause() }
        focus?.abandon()
    }

    fun resume() {
        pauseAfterStart = false
        // Nothing to play (a widget's Play after the process died): no focus taken from another app.
        if (local && queue.isEmpty() && _state.value.current == null) return
        if (stoppedOrErrored && index in queue.indices && local) {
            val row = rows[index]
            startRow(queue[index]) { Engine.queueJump(row) }
        } else if (!local || focus?.request() != false) control { Engine.resume() }
    }

    fun seek(ms: Long) = control { Engine.seek(ms) }

    fun setVolume(v: Double) = control { Engine.setVolume(v.coerceIn(0.0, 1.0)) }

    /** Stops playing and keeps the queue where it is: a play starts its row again. */
    fun stopKeepingQueue() {
        control { Engine.stop() }
        focus?.abandon()
        publish()
    }

    /** At sign-out: the engine empties its queue (and keeps the account's for its next sign-in). */
    fun forgetQueue() {
        queue = emptyList()
        rows = emptyList()
        index = -1
        readQueueVersion = -1L
        snap = Snap() // stopped: the notification and lock-screen controls go with the session
        control { Engine.stop() }
        focus?.abandon()
        publish()
    }

    fun setRepeat(mode: Int) {
        repeatMode = mode.coerceIn(0, 2)
        sendMode { Engine.setRepeat(repeatMode) }
    }

    // The engine keeps the shuffled cycle and the natural order for when it ends.
    fun setShuffle(on: Boolean) {
        if (on == shuffleEnabled) return
        shuffleEnabled = on
        sendMode { Engine.setShuffle(if (on) 1 else 0) }
        readQueueVersion = -2L
        publish()
    }

    // Sends a repeat or shuffle change off the main thread (a Connect device makes it an HTTP call).
    private fun sendMode(block: () -> Unit) {
        opGen++
        modeSendInFlight++
        scope.launch {
            withContext(Dispatchers.IO) { block() }
            modeSendInFlight--
            wakePoll()
        }
    }

    // Engine calls that become HTTP while a Connect device is selected run off the main thread.
    private fun control(block: () -> Unit) {
        scope.launch {
            withContext(Dispatchers.IO) { block() }
            wakePoll()
        }
    }

    // ---- downloads, offline, radio, Connect ----

    /** Saves [track] to the download folder; the outcome is an event. */
    fun download(track: Track) {
        if (track.isEpisode) return
        startDownload("track", track.id, track.name) { j ->
            if (j.state == "done") PlayerEvent.DownloadSaved(track.name, j.path) else PlayerEvent.DownloadFailed(track.name, j.error)
        }
    }

    /** Downloads a whole album to the download folder. */
    fun downloadAlbum(id: String, name: String) =
        startDownload("album", id, name) { j -> PlayerEvent.BatchDone(name, j.saved, j.failed, j.error) }

    /** Downloads a whole playlist to the download folder. */
    fun downloadPlaylist(id: String, name: String) =
        startDownload("playlist", id, name) { j -> PlayerEvent.BatchDone(name, j.saved, j.failed, j.error) }

    private val _downloads = MutableStateFlow<List<DownloadJob>>(emptyList())

    /** The download jobs, newest first; followed while any is queued or running. */
    val downloads: StateFlow<List<DownloadJob>> = _downloads.asStateFlow()

    /** Stops a download (a batch between tracks). */
    fun cancelDownload(id: Long) {
        scope.launch {
            Engine.cancelDownload(id)
            watchDownloads()
        }
    }

    // Starts a job and reports its end with [ended]'s event; a canceled job reports that.
    private fun startDownload(kind: String, id: String, name: String, ended: (DownloadJob) -> PlayerEvent) {
        scope.launch {
            val jid = Engine.startDownload(kind, id, name)
            if (jid == 0L) {
                _events.emit(PlayerEvent.DownloadFailed(name, ""))
                return@launch
            }
            _events.emit(PlayerEvent.DownloadStarted(name))
            watchDownloads()
            val job = downloads.first { list -> list.any { it.id == jid && !it.active } }.first { it.id == jid }
            _events.emit(if (job.state == "canceled") PlayerEvent.DownloadCanceled(name) else ended(job))
        }
    }

    // The engine's offline and download versions as the poll last took them.
    private var seenOffline = Long.MIN_VALUE
    private var seenDownloads = Long.MIN_VALUE

    // The jobs follow the engine's version through the poll: a start or cancel reads it now.
    private fun watchDownloads() {
        seenDownloads = Long.MIN_VALUE
        wakePoll()
    }

    /** Pins [track] for offline play; the engine fetches it in the background. */
    fun downloadForOffline(track: Track) {
        if (track.isEpisode) return
        scope.launch {
            val err = Engine.pinOffline("track", track.id)
            if (err.isNotBlank()) {
                _events.emit(PlayerEvent.OfflineFailed(track.name, err))
                return@launch
            }
            _events.emit(PlayerEvent.DownloadStarted(track.name))
            watchOffline()
        }
    }

    /** Pins or unpins a whole album or playlist; true when the engine took it. */
    suspend fun pinCollection(kind: String, id: String, name: String, on: Boolean): Boolean {
        val err = if (on) Engine.pinOffline(kind, id) else Engine.unpinOffline(kind, id)
        if (err.isNotEmpty()) {
            _events.emit(PlayerEvent.OfflineFailed(name, err))
            return false
        }
        if (on) {
            _events.emit(PlayerEvent.DownloadStarted(name))
            watchOffline()
        } else {
            refreshOfflineIds()
        }
        return true
    }

    /** Reads the tracks the account can play offline. */
    fun refreshOfflineIds() {
        scope.launch { Engine.offlineIds()?.let { _offlineIds.value = it } }
    }

    // While fetches run, the marks follow each fetched track: the poll reads them when the
    // engine's offline version moves; a pin reads them now.
    private fun watchOffline() {
        seenOffline = Long.MIN_VALUE
        wakePoll()
    }

    /** Plays a radio seeded from [track]. */
    fun startTrackRadio(track: Track) = startRadio(ListenContext("track_mix_contextual", track.id)) { Engine.trackMix(track.id) }

    /** Plays a radio seeded from an artist. */
    fun startArtistRadio(artistId: String) = startRadio(ListenContext("artist_smartradio", artistId)) { Engine.artistMix(artistId) }

    /**
     * Flow, or one of its moods ([mood] its id): one tap starts a fresh, endless stream (the engine
     * tops it up); on the Flow or mood already playing, the tap pauses or resumes it.
     */
    fun playFlow(mood: String = "") {
        val context = flowContext(mood)
        if (_state.value.current != null && playingFrom() == context) togglePause()
        else startRadio(context) { Engine.flow(mood) }
    }

    fun flowContext(mood: String = "") =
        if (mood.isEmpty()) ListenContext("dynamic_page_user_radio", Engine.userId()) else ListenContext("dynamic_page_flow_config", mood)

    /** The list the current track is played from. */
    fun playingFrom(): ListenContext = queue.getOrNull(index)?.track?.takeIf { it.ctxType.isNotEmpty() }
        ?.let { ListenContext(it.ctxType, it.ctxId) } ?: ListenContext.NONE

    private fun startRadio(context: ListenContext, mix: suspend () -> List<Track>) {
        scope.launch {
            val tracks = mix()
            if (tracks.isEmpty()) _events.emit(PlayerEvent.RadioEmpty) else playQueue(tracks, 0, context)
        }
    }

    /** Routes playback to a Connect device; a refusal is an event, except one the device lifts after pairing. */
    suspend fun connectDevice(addr: String): Boolean {
        val ok = Engine.connectDevice(addr)
        if (!ok) {
            if (!Engine.connectNeedsPairing()) _events.emit(PlayerEvent.ConnectFailed)
        } else focus?.abandon() // the device plays: this phone's output is free for others
        wakePoll()
        return ok
    }

    // ---- favorites ----

    /**
     * Don't recommend: Deezer leaves the track out of Flow and mixes, and it is skipped when it
     * still plays, as Deezer's apps do.
     */
    fun dontRecommend(track: Track) {
        // Deezer takes tracks only out of its recommendations.
        if (track.kind != "track") return
        scope.launch {
            if (Engine.setRecommendationBan("track", track.id, true) && _state.value.current?.id == track.id) next()
        }
    }

    /** Flips the heart at once, then reverts it with an event when Deezer refuses. */
    fun toggleFavorite(track: Track) {
        if (track.isEpisode) return
        // A station's heart likes the song it plays now (none while the engine knows no track).
        val key = track.heartKey ?: return
        scope.launch { Favorites.toggleKey(key) }
    }

    /** Plays [station], the stations of [list] as the queue so Next and Previous step through them. */
    fun playStation(station: Station, list: List<Station>) {
        if (!station.playable) {
            _events.tryEmit(PlayerEvent.PlayFailed("", skipping = false))
            return
        }
        val rows = list.filter { it.id.isNotEmpty() }.distinctBy { it.id }.ifEmpty { listOf(station) }
        val i = rows.indexOfFirst { it.id == station.id }
        playQueue(if (i < 0) listOf(station.asTrack()) else rows.map { it.asTrack() }, i.coerceAtLeast(0), ListenContext("livestream", station.id))
    }

    // ---- starting a row ----

    // A play through the engine: [play] reports as playItem; [entry], the row it starts, shows at
    // once (null for Next and Previous, whose row the poll reads).
    private fun startRow(entry: QueueEntry?, play: suspend () -> Int) {
        if (local && focus?.request() == false) return
        val gen = ++startGen
        opGen++
        wakePoll()
        startInFlight = true
        pauseAfterStart = false
        val resume = if (entry != null && entry.uid == resumeUid && !Engine.refuses(entry.track.kind, "seek")) resumeMs else 0L
        resumeUid = -1L
        scope.launch {
            val r = play()
            if (gen != startGen) return@launch
            startInFlight = false
            // Reads begun before this point still show the old stream.
            startedGen = ++opGen
            readQueueVersion = -2L
            wakePoll()
            when (r) {
                Engine.PLAY_FAILED -> onPlayFailed(Engine.lastError())
                Engine.PLAY_SUPERSEDED -> playFailures = 0
                else -> {
                    playOkGen = gen
                    playFailures = 0
                    if (resume > 0) withContext(Dispatchers.IO) { Engine.seek(resume) }
                    if (pauseAfterStart) {
                        pauseAfterStart = false
                        withContext(Dispatchers.IO) { Engine.pause() }
                    }
                }
            }
            publish()
        }
        publish()
    }

    // A lost network stops on the row and keeps its position; another failure skips to the
    // next row, and stops after a few in a row.
    private fun onPlayFailed(err: LastError) {
        errHandledGen = startGen
        if (err.network) {
            val entry = queue.getOrNull(index)
            // Only a row that had started has a position of its own.
            val at = if (playOkGen == startGen) _progress.value.positionMs else 0L
            if (entry != null && !entry.track.isEpisode && at > 0) {
                resumeUid = entry.uid
                resumeMs = at
            }
            control { Engine.stop() }
            _events.tryEmit(PlayerEvent.NoInternet)
            return
        }
        // A station that does not play is not skipped: the user picks another.
        if (queue.getOrNull(index)?.track?.let { Engine.refuses(it.kind, "queue") } == true) {
            control { Engine.stop() }
            _events.tryEmit(PlayerEvent.PlayFailed(err.error, skipping = false))
            return
        }
        playFailures++
        val canSkip = index + 1 < queue.size || (repeatMode == 1 && queue.size > 1)
        if (Engine.giveUp(playFailures) || !canSkip) {
            playFailures = 0
            control { Engine.stop() }
            _events.tryEmit(PlayerEvent.PlayFailed(err.error, skipping = false, several = canSkip))
            return
        }
        _events.tryEmit(PlayerEvent.PlayFailed(err.error, skipping = true))
        next()
    }

    // ---- the queue kept across launches: the engine's ----

    /** The account signed in: the engine restored its queue; the next read shows it. */
    fun restore(userId: String) {
        if (userId.isEmpty()) return
        readQueueVersion = -2L
        wakePoll()
    }

    /**
     * Plays here what another Purple Disc of the account on the network plays: its whole queue,
     * from where it stands. False when no such host plays [track] (the caller then plays the
     * track alone).
     */
    suspend fun takeOver(track: Track): Boolean {
        val o = withContext(Dispatchers.IO) { Engine.takeOverJson(track.id) } ?: return false
        val tracks = Json.tracks(o)
        if (tracks.isEmpty()) return false
        val i = o.optInt("index").coerceIn(0, tracks.lastIndex)
        setRepeat(when (o.optString("repeat")) { "all" -> 1; "one" -> 2; else -> 0 })
        if (shuffleEnabled) setShuffle(false)
        playQueue(tracks, i, ListenContext.NONE, startMs = o.optLong("positionMs"))
        return true
    }

    // ---- poll ----

    // One read of the engine, taken off the main thread and applied on it.
    private class Snap(
        val state: Int = Engine.STOPPED,
        val positionMs: Long = 0L,
        val durationMs: Long = 0L,
        val connectedDevice: String = "",
        val volume: Double = 1.0,
        val format: String = "",
        val formatChip: String = "",
        val repeat: Int = 0,
        val shuffle: Boolean = false,
        val nowPlaying: Track? = null,
        val elsewhere: Elsewhere? = null,
        // The engine queue, read when its version or cursor moved since the last read.
        val engineQueue: QueueSnapshot? = null,
        // Offline music's and the download jobs' versions: each is read again when it moves.
        val offlineVersion: Long = 0L,
        val downloadsVersion: Long = 0L,
        val preview: Boolean = false,
        val expired: Boolean = false,
        // [opGen] when the read began: what the app did since is newer than this read.
        val opGen: Int = 0,
    )

    @Volatile private var snap = Snap()

    // Bumped by every engine edit, mode change and start, on the main thread.
    private var opGen = 0

    // [opGen] when the last start completed.
    private var startedGen = 0

    // Only the read touches these: now-playing and elsewhere are parsed when their version moved.
    private var readNowVersion = -1L
    private var readNow: Track? = null
    private var readAwayVersion = -1L
    private var readAway: Elsewhere? = null
    private var readSettingsVersion = -1L

    // The fast fields in one engine read; the settings (volume, format, modes, preview, the Connect
    // device, the session's state, the private session) only when the engine's version of them moved.
    private fun read(prev: Snap, gen: Int): Snap {
        val p = Engine.pollSnapshot()
        val nv = p[Engine.POLL_NOW_VERSION]
        if (nv != readNowVersion) {
            readNowVersion = nv
            readNow = Engine.nowPlaying()
        }
        val av = p[Engine.POLL_ELSEWHERE_VERSION]
        if (av != readAwayVersion) {
            readAwayVersion = av
            readAway = Engine.elsewhere()
        }
        val qv = p[Engine.POLL_QUEUE_VERSION]
        val qi = p[Engine.POLL_QUEUE_INDEX].toInt()
        val queue = if (qv != readQueueVersion || qi != readQueueIndex) Engine.queueSnapshot()?.also {
            readQueueVersion = it.version
            readQueueIndex = it.index
        } else null
        val sv = p[Engine.POLL_SETTINGS_VERSION]
        val settings = sv != readSettingsVersion
        if (settings) {
            readSettingsVersion = sv
            Engine.readPrivate()
        }
        return Snap(
            state = p[Engine.POLL_STATE].toInt(),
            positionMs = p[Engine.POLL_POSITION],
            durationMs = p[Engine.POLL_DURATION],
            connectedDevice = if (settings) Engine.connectedDevice() else prev.connectedDevice,
            volume = if (settings) Engine.volume() else prev.volume,
            format = if (settings) Engine.format() else prev.format,
            formatChip = if (settings) Engine.formatChip() else prev.formatChip,
            repeat = if (settings) Engine.repeatMode() else prev.repeat,
            shuffle = if (settings) Engine.shuffleOn() else prev.shuffle,
            nowPlaying = readNow,
            elsewhere = readAway,
            engineQueue = queue,
            offlineVersion = p[Engine.POLL_OFFLINE_VERSION],
            downloadsVersion = p[Engine.POLL_DOWNLOADS_VERSION],
            preview = if (settings) Engine.isPreview() else prev.preview,
            expired = if (settings) Engine.sessionExpired() else prev.expired,
            opGen = gen,
        )
    }

    // Fast while playing on screen, slower hidden or loading, slowest when idle (the
    // Windows rates); a user action wakes it at once.
    private fun visible() = ProcessLifecycleOwner.get().lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)

    private fun pollDelay(): Long {
        val visible = visible()
        return when {
            // Loading too: an auto-advance between two songs shows at once.
            (snap.state == Engine.PLAYING || snap.state == Engine.LOADING) && visible -> POLL_FAST_MS
            snap.state == Engine.PLAYING || snap.state == Engine.LOADING || startInFlight -> POLL_SLOW_MS
            else -> POLL_IDLE_MS
        }
    }

    // Nothing plays or loads, the app is hidden and no Connect route, host or phone remote is
    // on: nothing the poll would show changes until an action, a return to the foreground or a
    // Connect change wakes it.
    private fun canSleep(): Boolean {
        val s = snap
        if (s.state == Engine.PLAYING || s.state == Engine.LOADING || startInFlight || s.connectedDevice.isNotBlank()) return false
        if (visible()) return false
        return !Engine.connectActive.value && Engine.webRemoteInfo()?.enabled != true
    }

    /** The app came back to the foreground. */
    fun wakeUp() = wakePoll()

    private val wake = Channel<Unit>(Channel.CONFLATED)
    // The engine's change generation the background wait last returned.
    private var changeGen = 0L
    // What the player was last told of the app's visibility (Engine.setBackground).
    private var background = false

    private fun wakePoll() {
        wake.trySend(Unit)
        Engine.wakeChange() // a background wait returns at once
    }

    private fun poll(s: Snap) {
        if (s.expired) _sessionExpired.value = true
        s.engineQueue?.let(::takeQueue)
        if (s.offlineVersion != seenOffline) {
            seenOffline = s.offlineVersion
            refreshOfflineIds()
        }
        if (s.downloadsVersion != seenDownloads) {
            seenDownloads = s.downloadsVersion
            scope.launch { _downloads.value = Engine.downloadJobs() }
        }
        if (startInFlight) {
            publish()
            return
        }
        // The modes and an error are taken only from a read begun after the app's last mode change
        // or start; an older one would undo them.
        val fresh = s.opGen == opGen
        if (fresh && modeSendInFlight == 0) {
            repeatMode = s.repeat
            shuffleEnabled = s.shuffle
        }
        // A stream that failed after it started, once per play.
        if (fresh && s.state == Engine.ERROR && s.connectedDevice.isBlank() && playOkGen == startGen && errHandledGen != startGen) {
            errHandledGen = startGen
            scope.launch { onPlayFailed(Engine.lastError()) }
        }
        publish()
    }

    // The engine's queue in play order, keeping the rows shown (their uid) where the same track
    // holds its place; a restored queue's row shows where its first play starts.
    private fun takeQueue(q: QueueSnapshot) {
        val order = q.order?.takeIf { it.isNotEmpty() } ?: q.tracks.indices.toList()
        val kept = queue.groupBy { it.track.id to it.track.ctxType }.mapValues { ArrayDeque(it.value) }
        val wasEmpty = queue.isEmpty()
        queue = order.filter { it in q.tracks.indices }.map { i ->
            val t = q.tracks[i]
            kept[t.id to t.ctxType]?.removeFirstOrNull()?.copy(track = t) ?: QueueEntry(nextUid++, t)
        }
        rows = order.filter { it in q.tracks.indices }
        index = if (q.order.isNullOrEmpty()) q.index.coerceIn(-1, queue.lastIndex) else 0
        if (queue.isEmpty()) index = -1
        if (wasEmpty && index >= 0 && snap.state == Engine.STOPPED) {
            val at = Engine.queueResumeMs()
            if (at > 0 && !queue[index].track.isEpisode) {
                resumeUid = queue[index].uid
                resumeMs = at
            }
        }
    }

    // State from the last read and the engine's queue; position and length go to [progress]
    // alone, so a position tick does not touch [state].
    private fun publish() {
        val s = snap
        val queueTrack = queue.getOrNull(index)?.track
        // A Connect device's track, or a local episode the engine fills in meanwhile, comes
        // from the engine's now-playing.
        val current = when {
            s.connectedDevice.isNotBlank() -> s.nowPlaying
            queueTrack?.isEpisode == true -> s.nowPlaying?.copy(isEpisode = true) ?: queueTrack
            // A station: what it plays now, as the engine reads it.
            queueTrack?.isLive == true -> s.nowPlaying?.takeIf { it.id == queueTrack.id && it.isLive } ?: queueTrack
            else -> queueTrack ?: s.nowPlaying
        }
        // While a start resolves, and until a read begun after it, the engine's state is the old stream's.
        val starting = (startInFlight || s.opGen < startedGen) && queueTrack != null
        _state.value = PlayerState(
            current = current,
            state = if (starting) Engine.LOADING else s.state,
            volume = s.volume,
            format = s.format,
            formatChip = s.formatChip,
            queue = queue,
            index = index,
            connectedDevice = s.connectedDevice,
            repeatMode = repeatMode,
            shuffle = shuffleEnabled,
            elsewhere = s.elsewhere?.takeIf { System.currentTimeMillis() < it.untilMs },
            preview = s.preview,
        )
        // A restored or network-stopped row shows where its first play will start.
        val resumeAt = queue.getOrNull(index)?.takeIf { it.uid == resumeUid && s.state == Engine.STOPPED }
        _progress.value = when {
            starting -> Progress(0L, queueTrack.durationMs)
            resumeAt != null -> Progress(resumeMs, resumeAt.track.durationMs)
            else -> Progress(s.positionMs, s.durationMs)
        }
    }

    // The engine's list wire shape (only id is required; durationMs serves a remote's
    // end-of-track detection).
    // Built off the main thread: a 3 000-track queue is some 40 000 JSON writes, at the tap on Play.
    private suspend fun queueJson(tracks: List<Track>): String =
        withContext(Dispatchers.Default) { JSONArray(tracks.map(Json::trackObject)).toString() }

    companion object {
        private const val POLL_FAST_MS = 250L
        private const val POLL_SLOW_MS = 1000L
        private const val POLL_IDLE_MS = 5000L
        private const val CHANGE_WAIT_MS = 60_000L
        private const val SLOW_EVERY = 4
    }
}
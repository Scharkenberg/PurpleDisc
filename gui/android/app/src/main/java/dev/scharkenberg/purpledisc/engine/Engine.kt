package dev.scharkenberg.purpledisc.engine

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import pdmobile.Pdmobile
import pdmobile.SearchPicked
import org.json.JSONObject

/**
 * Thin Kotlin facade over the gomobile-bound [Pdmobile] static methods.
 *
 * gomobile maps Go `int` to Java `long`; the getters here ([state], [quality],
 * [crossfadeMs], [finishedCount]) convert to Int. Everything that touches the
 * network is exposed as a suspend function pinned to [Dispatchers.IO].
 */
object Engine {
    // Calls that finish whatever screen started them.
    private val background = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    // Player states (mirror audio.State in the Go core).
    const val STOPPED = 0
    const val LOADING = 1
    const val PLAYING = 2
    const val PAUSED = 3
    const val ERROR = 4

    const val PLAY_FAILED = 0
    const val PLAY_STARTED = 1
    const val PLAY_SUPERSEDED = 2

    // ---- lifecycle / account ----

    suspend fun init(arl: String): Boolean = withContext(Dispatchers.IO) { Pdmobile.init(arl) }

    // Deezer refused the account's login since it signed in.
    fun sessionExpired(): Boolean = Pdmobile.sessionExpired()

    // Every track the account can play offline; null when the reply failed.
    suspend fun offlineIds(): Set<String>? = io { Json.ids(Pdmobile.offlineIDsJSON()) }

    // The account's pins, newest first; null when the reply failed.
    suspend fun offlineCollections(): List<OfflineCollection>? =
        io { Json.offlineCollections(Pdmobile.offlineCollectionsJSON()) }

    // Why the most recent [init] failed: 0 ok, 1 ARL expired/invalid, 2 no
    // internet, 3 other. Only meaningful right after [init] returned false.
    // gomobile maps Go int -> Java long, hence toInt().
    fun loginErrorKind(): Int = Pdmobile.loginErrorKind().toInt()

    suspend fun account(): Account? = withContext(Dispatchers.IO) {
        Json.account(Pdmobile.account())
    }

    fun userId(): String = Pdmobile.userID()

    // Tears the engine session down: stops playback, closes the control server
    // and Connect-host advertising, and forgets the Deezer client so a later
    // init starts fresh. Suspend — it closes network listeners.
    suspend fun logout() = io { Pdmobile.logout() }

    // Checks GitHub for a newer release. Network-bound and best-effort — a
    // failure (offline, rate-limited, etc.) just yields null, never a crash.
    suspend fun checkUpdate(): UpdateInfo? = io { Json.updateInfo(Pdmobile.checkUpdate()) }

    // ---- browse (all network; return parsed models) ----

    // The engine's favorites set ("track:<id>", "album:<id>", ..., "own:<id>"); null while it
    // is not read. Its version moves on every change.
    suspend fun favoriteKeys(): Set<String>? = io { Json.stringSet(Pdmobile.favoriteKeysJSON()) }
    // Opens the audio output afresh once a new route has settled.
    suspend fun reopenOutput(): Boolean = io { Pdmobile.reopenOutput() }
    fun favoritesVersion(): Long = Pdmobile.favoritesVersion()

    // Full artist profile (top tracks + albums + related artists) in one call.
    // Null when the engine returned an error payload so the screen can offer a retry.
    suspend fun artistProfile(id: String): ArtistPage? =
        io { Json.artistPage(Pdmobile.artistProfile(id)) }

    // Null when the engine returned an {"error":...} payload (or nothing), so a failed
    // load is told apart from an empty one and can be retried.
    suspend fun homeOrNull(): HomeData? =
        io { raw(Pdmobile.home())?.let(Json::home) }
    suspend fun searchOrNull(q: String): SearchResults? =
        io { raw(Pdmobile.search(q))?.let(Json::search) }
    suspend fun chartsOrNull(): SearchResults? =
        io { raw(Pdmobile.charts())?.let(Json::search) }
    suspend fun genreChartsOrNull(id: String): SearchResults? =
        io { raw(Pdmobile.genreCharts(id))?.let(Json::search) }
    // The chart genres as (id, name), "All" (id "0") first; null when the reply failed.
    suspend fun genresOrNull(): List<Pair<String, String>>? =
        io { raw(Pdmobile.genres())?.let(Json::genres) }
    // A fresh Flow ([mood]: one of [flowMoods]' ids, "" for Flow itself): its first tracks.
    suspend fun flow(mood: String): List<Track> =
        io { raw(Pdmobile.flow(mood))?.let(Json::tracks) }.orEmpty()
    suspend fun flowMoods(): List<Pair<String, String>> = io { Json.flowMoods(Pdmobile.flowMoodsJSON()) }
    suspend fun favoritesOrNull(): List<Track>? =
        io { raw(Pdmobile.favorites())?.let(Json::tracks) }
    suspend fun playlistsOrNull(): List<Playlist>? =
        io { raw(Pdmobile.playlists())?.let(Json::playlists) }
    /** The account's own playlists, Add to playlist's list (kept by the engine). */
    suspend fun ownPlaylistsOrNull(): List<Playlist>? =
        io { raw(Pdmobile.ownPlaylistsJSON())?.let(Json::playlists) }
    /** A track's lyrics; for an offer without lyrics an empty one marked [Lyrics.offer]; null on a failure. */
    suspend fun lyricsOrNull(id: String): Lyrics? = io {
        val s = Pdmobile.lyrics(id)
        if (Json.errorKind(s) == "offer") Lyrics("", emptyList(), offer = true) else raw(s)?.let(Json::lyrics)
    }

    /** The engine's sentence for [key] (engine.Text) and a refusal's, in the engine's language. */
    fun text(key: String): String = Pdmobile.text(key, "")

    /** The running sleep timer as a choice: 0 none, -1 the track's end, else its minutes (the engine's rule). */
    fun sleepChoice(): Int = Pdmobile.sleepChoice().toInt()

    /** An own playlist's tracks in a new order (every id, once). */
    suspend fun reorderPlaylist(id: String, ids: List<String>): Boolean = io { Pdmobile.reorderPlaylist(id, org.json.JSONArray(ids).toString()) }

    /** A track's details (bridge.TrackInfo: artists, album, number, length, date, BPM, ISRC, credits); null on failure. */
    suspend fun trackInfo(id: String): JSONObject? = io { runCatching { JSONObject(Pdmobile.trackInfoJSON(id)) }.getOrNull()?.takeIf { it.optString("id").isNotEmpty() } }

    /** An equalizer preset's name in the app's language (the engine's), its id when it has none. */
    fun presetLabel(id: String): String = text("eq.$id").ifEmpty { id }
    fun refusalText(reason: String): String = Pdmobile.refusalText(reason, "")
    suspend fun playlistTracksOrNull(id: String): List<Track>? =
        io { raw(Pdmobile.playlistTracks(id))?.also { keepHeader("playlist:$id", it) }?.let(Json::tracks) }
    suspend fun albumTracksOrNull(id: String): List<Track>? =
        io { raw(Pdmobile.albumTracks(id))?.also { keepHeader("album:$id", it) }?.let(Json::tracks) }

    /** An album's or playlist's own title, cover and owner, from its tracks reply: what a page
     * opened by the id alone (a channel card, a link) draws its header from. */
    data class Header(val title: String, val picture: String, val owner: String, val ownerId: String)
    private val headers = java.util.concurrent.ConcurrentHashMap<String, Header>()
    fun header(kind: String, id: String): Header? = headers["$kind:$id"]
    /** Whether [kind] [id] can be a favorite at all (a smart tracklist can't): the engine's rule. */
    fun canFavorite(kind: String, id: String): Boolean = Pdmobile.canFavorite(kind, id)
    private fun keepHeader(key: String, js: String) {
        runCatching { org.json.JSONObject(js) }.getOrNull()?.let {
            headers[key] = Header(it.optString("title"), it.optString("picture"), it.optString("owner"), it.optString("ownerId"))
        }
    }
    suspend fun searchPodcastsOrNull(q: String): List<Podcast>? =
        io { raw(Pdmobile.searchPodcasts(q))?.let(Json::podcasts) }
    suspend fun podcastEpisodesOrNull(id: String): List<Episode>? =
        io { raw(Pdmobile.podcastEpisodes(id))?.let(Json::episodes) }

    private fun raw(s: String?): String? = if (Json.hasError(s)) null else s

    // ---- radio mixes ----
    // "Song radio" / "artist radio": both return {tracks:[...]} in the same wire
    // shape as Flow, so they parse and play through the exact Flow path.

    suspend fun trackMix(id: String): List<Track> = io { Json.tracks(Pdmobile.trackMixJSON(id)) }
    suspend fun artistMix(id: String): List<Track> = io { Json.tracks(Pdmobile.artistMixJSON(id)) }

    // ---- listening history (machine-local) ----
    // HistoryRecentJSON returns a bare JSON array (newest first). gomobile maps Go int -> Java
    // long, hence the toLong() on the argument.

    suspend fun historyRecent(n: Int): List<HistoryEntry> =
        io { Json.historyRecent(Pdmobile.historyRecentJSON(n.toLong())) }

    /** The listening stats over [period] ("4w", "6m", "year", "all"); no network: the artists carry the
     *  pictures already looked up, [statsArtists] looks up the others. */
    suspend fun stats(period: String): Stats = io { Json.stats(Pdmobile.statsJSON(period)) }
    suspend fun statsArtists(period: String): List<ArtistStat> = io { Json.artistStats(Pdmobile.statsArtistsJSON(period)) }

    /**
     * [rows] in the order the engine filters and sorts [list] as it last fetched it (FilterListIDs:
     * the ids to show). Each id takes the first row with it not taken yet; an id no row has (one the
     * screen dropped since the engine's fetch) is skipped.
     */
    suspend fun <T> filterRows(list: String, text: String, sort: String, rows: List<T>, id: (T) -> String): List<T> = io {
        val ids = org.json.JSONArray(Pdmobile.filterListIDs(list, text, sort))
        val at = HashMap<String, ArrayDeque<Int>>(rows.size)
        rows.forEachIndexed { i, r -> at.getOrPut(id(r)) { ArrayDeque(1) }.addLast(i) }
        List(ids.length()) { ids.getString(it) }.mapNotNull { k -> at[k]?.removeFirstOrNull()?.let { rows[it] } }
    }

    // ---- private session, smart downloads, scrobbling ----

    private val _private = MutableStateFlow(false)
    /** The engine's private session as last read (the player poll's slow read, and after a switch):
     *  its switch, its menu item and the player's mark follow it, whoever switched it. */
    val privateSession: StateFlow<Boolean> = _private.asStateFlow()
    fun readPrivate() { _private.value = Pdmobile.privateSession() }
    fun setPrivate(on: Boolean) {
        Pdmobile.setPrivateSession(on)
        readPrivate()
    }

    // My Deezer Year: its slides (RecapYearJSON), the Library banner, the deck's Mute.
    suspend fun recapAvailable(): Boolean = io { Pdmobile.recapAvailable() }
    suspend fun recapBanner(): Boolean = io { Pdmobile.recapBanner() }
    suspend fun recapYearJson(): String = io { Pdmobile.recapYearJSON() }
    // One of Deezer's channels ("channels/mydeezeryear", a section's "channels/module/<id>") as JSON.
    suspend fun channelJson(page: String): String = io { Pdmobile.channelJSON(page) }
    fun recapMuted(): Boolean = Pdmobile.recapMuted()
    fun setRecapMuted(on: Boolean) = Pdmobile.setRecapMuted(on)

    // My Deezer Month: the last twelve months (null when unread), and a month's sections, which it marks seen.
    suspend fun monthRecaps(n: Int = 12): List<MonthRecap>? = io { Json.monthRecaps(Pdmobile.monthRecapsJSON(n.toLong())) }
    suspend fun recapMonthJson(year: Int, month: Int): String = io { Pdmobile.recapMonthJSON(year.toLong(), month.toLong()) }

    // Deezer's web features: "quiz" (id: a playlist, "" for all quizzes) and "aiplaylist".
    suspend fun webPage(kind: String, id: String, lang: String, dark: Boolean): String = io { Pdmobile.webPage(kind, id, "Android", lang, dark) }

    // The notification center (null when unread), and the newest date shown.
    suspend fun inbox(): Inbox? = io { Json.inbox(Pdmobile.notificationsJSON()) }
    // An account's notification center read without signing the engine in, with the account's id.
    suspend fun peekInbox(arl: String): Pair<String, Inbox>? = io {
        val s = Pdmobile.peekNotificationsJSON(arl)
        Json.inbox(s)?.let { inbox -> runCatching { org.json.JSONObject(s).optString("user") }.getOrNull()?.takeIf { it.isNotEmpty() }?.let { it to inbox } }
    }
    // Marks the last read's notifications seen (the engine knows the newest).
    suspend fun inboxSeen() = io { Pdmobile.notificationsSeen("") }

    suspend fun newReleases(): List<Album>? = io { Json.libraryAlbums(Pdmobile.newReleasesJSON()) }
    suspend fun albumVersions(id: String): List<Album>? = io { Json.libraryAlbums(Pdmobile.albumVersionsJSON(id)) }
    suspend fun artistAbout(id: String): ArtistAbout? = io { Json.artistAbout(Pdmobile.artistAboutJSON(id)) }

    // AI-generated music kept out of recommendations: true, false, null when unknown.
    suspend fun aiFilter(): Boolean? = io { when (Pdmobile.aiFilter().toInt()) { 1 -> true; 0 -> false; else -> null } }
    suspend fun setAIFilter(on: Boolean): Boolean = io { Pdmobile.setAIFilter(on) }

    // A problem with a track for Deezer's catalog team: WRONG_ARTIST, AUDIO, EXPLICIT_CONTENT, MISSING_LYRICS, OTHER.
    suspend fun reportTrack(id: String, problem: String): Boolean = io { Pdmobile.reportTrack(id, problem) }

    // Music Together: the groups (null when unread), a new one ("" for a made-up name), a join
    // (id or link), leave or new mix ("join", "leave", "refresh"), and a group's mix.
    suspend fun groups(): List<Group>? = io { Json.groups(Pdmobile.groupsJSON()) }
    suspend fun createGroup(name: String = ""): Group? = io { Json.group(Pdmobile.createGroupJSON(name)) }
    suspend fun groupChange(action: String, group: String): Boolean = io { Pdmobile.groupChange(action, group) }
    suspend fun groupMix(id: String): List<Track>? = io { Pdmobile.groupMixJSON(id).let { if (Json.hasError(it)) null else Json.tracks(it) } }

    // A Flow's genres, and turning some on or off (or all back to Deezer's own with reset).
    suspend fun flowTuning(flow: String): List<FlowCluster>? = io { Json.flowTuning(Pdmobile.flowTuningJSON(flow)) }
    suspend fun setFlowTuning(flow: String, set: Map<String, Boolean>, reset: Boolean = false): Boolean =
        io { Pdmobile.setFlowTuning(flow, org.json.JSONObject(set).toString(), reset) }
    fun dismissRecapBanner() = Pdmobile.dismissRecapBanner()
    fun recapYear(): Int = Pdmobile.recapYear().toInt()
    fun recapOpened() = Pdmobile.recapOpened()
    fun recapClosed() = Pdmobile.recapClosed()
    // The same off the main thread (the engine may ask a Connect device).
    suspend fun recapOpenedAsync() = io { Pdmobile.recapOpened() }
    fun recapClosedAsync() { Thread { Pdmobile.recapClosed() }.start() }
    /** The item a Deezer link names: kind to id, or null. */
    fun parseLink(link: String): Pair<String, String>? =
        Pdmobile.parseLink(link).takeIf { it.isNotEmpty() }?.let { it.substringBefore(':') to it.substringAfter(':') }
    /** The URL to play for a slide's sound or a page's playAudio (a URL, or a track id: its preview), "" for none. */
    suspend fun recapSound(content: String): String = io { Pdmobile.recapSound(content) }
    suspend fun favoriteLink(link: String): Boolean = io { Pdmobile.favoriteLink(link) }
    fun smartDownloads(): Int = Pdmobile.smartDownloadsCount().toInt()
    fun smartWifiOnly(): Boolean = Pdmobile.smartDownloadsWifiOnly()
    /** The smart pin's fetch as (done, total) while it runs, else null (the engine's offline progress). */
    suspend fun smartProgress(): Pair<Int, Int>? = io {
        val jobs = JSONObject(Pdmobile.offlineProgressJSON()).optJSONArray("jobs") ?: return@io null
        (0 until jobs.length()).map { jobs.getJSONObject(it) }
            .firstOrNull { it.optString("kind") == "liked" && it.optString("id") == "smart" && it.optInt("done") < it.optInt("total") }
            ?.let { it.optInt("done") to it.optInt("total") }
    }
    suspend fun setSmartDownloads(count: Int, wifiOnly: Boolean) = io { Pdmobile.setSmartDownloads(count.toLong(), wifiOnly) }
    fun setNetworkMetered(on: Boolean) { background.launch { Pdmobile.setNetworkMetered(on) } }
    /** The indexes of [texts] that match [query] as every list filter matches (case, accents,
     * across scripts): plain matches first, then those across scripts. */
    fun filterTexts(query: String, texts: List<String>): List<Int> {
        val a = org.json.JSONArray(Pdmobile.filterTextsJSON(query, org.json.JSONArray(texts).toString()))
        return List(a.length()) { a.getInt(it) }
    }
    fun setScrobbleSession(js: String) = Pdmobile.setScrobbleSession(js)
    fun scrobbleSession(): String = Pdmobile.scrobbleSession()
    suspend fun scrobble(): Scrobbling = io { Json.scrobbling(Pdmobile.scrobbleJSON()) }
    /** The error, "" once ListenBrainz took [token] ("token" when refused). */
    suspend fun scrobbleConnect(token: String): String = io { Json.error(Pdmobile.scrobbleConnect(token)) }
    suspend fun scrobbleDisconnect(): String = io { Json.error(Pdmobile.scrobbleDisconnect()) }
    /** Clear queue: the playing row and those before it stay. */
    suspend fun clearQueue() = io { Pdmobile.clearQueue() } // waits for a Connect device: off the main thread

    // ---- playback ----

    // ---- live radio ----

    /** The Radio page: favorite stations first, then Deezer's rows; null when it fails. */
    suspend fun radioOrNull(): RadioPage? = io { raw(Pdmobile.radioJSON())?.let(Json::radio) }

    /** Stations whose name matches [q]; empty when none or on failure. */
    suspend fun searchStations(q: String, n: Int = 20): List<Station> =
        io { Json.stationsArray(raw(Pdmobile.searchStationsJSON(q, n.toLong()))) }

    // Plays an item as what its kind says (a station from the live edge, an episode, a track),
    // leaving the queue the host holds as it is. The engine answers [PLAY_STARTED], [PLAY_FAILED],
    // or [PLAY_SUPERSEDED] when a newer play (another tap, a remote) took over first.
    suspend fun playItem(kind: String, id: String, durationMs: Long): Int = io { Pdmobile.playItem(kind, id, durationMs).toInt() }

    // Why the last play failed, and whether the network was the reason.
    suspend fun lastError(): LastError = io { Json.lastError(Pdmobile.lastErrorJSON()) }

    // ---- gapless preload ----

    // ---- engine queue sync (app queue -> engine) ----
    fun giveUp(failures: Int): Boolean = Pdmobile.giveUp(failures.toLong())

    // ---- engine queue adoption (engine -> app) ----

    /** The poll's fast fields in one read, in the engine's order (POLL_*): finished, state, position,
     * duration, queue index and version, and the now-playing, settings, favorites and elsewhere versions. */
    /** Blocks until the player, now-playing or control state changes, or [timeoutMs] passes. */
    fun waitChange(gen: Long, timeoutMs: Long): Long = Pdmobile.waitChange(gen, timeoutMs)
    fun wakeChange() = Pdmobile.wakeChange()
    /** Out of sight, the player renders ahead and the audio callback stays out of the engine. */
    fun setBackground(on: Boolean) = Pdmobile.setBackground(on)

    fun pollSnapshot(): LongArray {
        val s = Pdmobile.pollSnapshot()
        val out = LongArray(POLL_FIELDS)
        var i = 0
        var start = 0
        while (i < POLL_FIELDS && start <= s.length) {
            val end = s.indexOf(',', start).let { if (it < 0) s.length else it }
            out[i++] = s.substring(start, end).toLongOrNull() ?: 0L
            start = end + 1
        }
        return out
    }
    const val POLL_FINISHED = 0
    const val POLL_STATE = 1
    const val POLL_POSITION = 2
    const val POLL_DURATION = 3
    const val POLL_QUEUE_INDEX = 4
    const val POLL_QUEUE_VERSION = 5
    const val POLL_NOW_VERSION = 6
    const val POLL_SETTINGS_VERSION = 7
    const val POLL_ELSEWHERE_VERSION = 9
    const val POLL_OFFLINE_VERSION = 10
    const val POLL_DOWNLOADS_VERSION = 11
    private const val POLL_FIELDS = 12
    // Every playable track of an album or playlist, next or at the end, in one engine request;
    // the count queued, -1 on failure. The play queue follows by the queue's version.
    suspend fun queueCollection(kind: String, id: String, next: Boolean): Int =
        io { Pdmobile.queueCollection(kind, id, next).toInt() }
    fun queueIndex(): Int = Pdmobile.queueIndex().toInt()
    fun queueSnapshot(): QueueSnapshot? =
        Json.queueSnapshot(Pdmobile.queueJSON())

    // ---- engine queue edits (app -> engine) ----
    // Mutate the engine-owned queue directly so remote controllers stay
    // consistent; each bumps QueueVersion, which the PlayerController poll adopts
    // to re-sync the app queue + UI. gomobile maps Go int -> Java long, hence the
    // toLong() on the index arguments.

    // Removes the track at [index] (the engine refuses to drop the playing row).
    suspend fun queueRemove(index: Int) = io { Pdmobile.queueRemove(index.toLong()) }
    // Reorders the queue (from -> to); the cursor/history follow. Out-of-range /
    // from==to are engine-side no-ops.
    suspend fun queueMove(from: Int, to: Int) =
        io { Pdmobile.queueMove(from.toLong(), to.toLong()) }
    // Inserts the wire-shaped [trackJson] (single object or 1-element array)
    // immediately after the current row.
    suspend fun queueInsertNext(trackJson: String) =
        io { Pdmobile.queueInsertNext(trackJson) }
    // Appends the wire-shaped tracks (a JSON array, which the app builds) at the end.
    suspend fun queueAppend(json: String) = io { Pdmobile.appendQueueJSON(json) }

    // The engine plays the queue: queuePlay replaces it and plays a row, queueJump plays a row
    // (both report as playItem), next and previous step it; queueResumeMs is where a restored
    // row's first play starts.
    suspend fun queuePlay(json: String, start: Int): Int = io { Pdmobile.queuePlay(json, start.toLong()).toInt() }
    suspend fun queueJump(index: Int): Int = io { Pdmobile.queueJump(index.toLong()).toInt() }
    suspend fun next() = io { Pdmobile.next() }
    suspend fun previous() = io { Pdmobile.previous() }
    fun queueResumeMs(): Long = Pdmobile.queueResumeMS()

    /** Report a problem's choices: Deezer's codes with the labels in the engine's language. */
    suspend fun trackProblems(): List<Pair<String, String>> = io {
        val a = runCatching { org.json.JSONArray(Pdmobile.trackProblemsJSON("")) }.getOrNull()
        if (a == null) emptyList() else (0 until a.length()).mapNotNull { a.optJSONObject(it) }.map { it.optString("code") to it.optString("label") }
    }

    /** The values a setting offers, the same in every app (engine.Choices: "sleep", "speed",
     *  "smart", "crossfade"); kept after the first read. */
    fun choices(name: String): List<Double> = choiceCache.getOrPut(name) {
        val a = runCatching { org.json.JSONArray(Pdmobile.choicesJSON(name)) }.getOrNull()
        if (a == null) emptyList() else (0 until a.length()).map { a.optDouble(it) }
    }
    private val choiceCache = java.util.concurrent.ConcurrentHashMap<String, List<Double>>()

    // ---- downloads (premium-only; the engine rejects the request otherwise) ----
    // A download of [kind] ("track", "album", "playlist") into the download folder, as an
    // engine job (one runs at a time): its id, 0 when it could not start.
    suspend fun startDownload(kind: String, id: String, title: String): Long =
        io { Pdmobile.downloadStart(kind, id, title) }
    // The jobs, newest first.
    suspend fun downloadJobs(): List<DownloadJob> = io {
        val a = org.json.JSONArray(Pdmobile.downloadJobsJSON())
        List(a.length()) { i ->
            val o = a.getJSONObject(i)
            DownloadJob(
                o.getLong("id"), o.optString("kind"), o.optString("title"), o.optString("state"),
                o.optInt("done"), o.optInt("total"), o.optInt("saved"), o.optInt("failed"),
                o.optString("error"), o.optString("path"),
            )
        }
    }
    suspend fun cancelDownload(id: Long): Boolean = io { Pdmobile.downloadCancel(id) }

    // The shared default download folder (empty when the engine has none yet).
    suspend fun downloadDir(): String = io { Pdmobile.downloadDir() }
    /** Downloads go to [dir] ("" the platform's folder); false when it is refused. */
    suspend fun setDownloadDir(dir: String): Boolean = io { Pdmobile.setDownloadDir(dir) }

    /** The account's explicit-content level, set as Deezer allows ([Explicit.available]). */
    suspend fun setExplicitLevel(level: String): Boolean = io { Pdmobile.setExplicitLevel(level) }

    /** Cached songs not played for this many days are removed (0: never). */
    suspend fun mediaCacheMaxAgeDays(): Int = io { Pdmobile.mediaCacheMaxAgeDays().toInt() }
    suspend fun setMediaCacheMaxAgeDays(days: Int): Boolean = io { Pdmobile.setMediaCacheMaxAgeDays(days.toLong()) }

    /** The local control API: on or off, its address and token. */
    data class ControlConfig(val enabled: Boolean, val addr: String, val token: String)
    suspend fun controlConfig(): ControlConfig = io {
        runCatching { JSONObject(Pdmobile.controlConfigJSON()) }.getOrNull().let {
            ControlConfig(it?.optBoolean("enabled") == true, it?.optString("addr").orEmpty(), it?.optString("token").orEmpty())
        }
    }
    suspend fun setControlConfig(c: ControlConfig) = io { Pdmobile.setControlConfig(c.enabled, c.addr, c.token) }

    // Whether the currently-playing stream is a 30s preview rather than the full track.
    fun isPreview(): Boolean = Pdmobile.isPreview()

    // ---- ads (Deezer Free only) ----
    // Whether ad reporting is suppressed. Disabling ads also stops reporting plays,
    // which breaks Deezer's terms — see the disclaimer in SettingsScreen.
    suspend fun adsDisabled(): Boolean = io { Pdmobile.adsDisabled() }
    suspend fun setAdsDisabled(off: Boolean): Boolean =
        io { Pdmobile.setAdsDisabled(off) }

    fun pause() = Pdmobile.pause()
    fun resume() = Pdmobile.resume()
    fun stop() = Pdmobile.stop()
    fun seek(ms: Long) = Pdmobile.seek(ms)
    fun setVolume(v: Double) = Pdmobile.setVolume(v)

    // Suspends/resumes the local OS audio device without touching playback
    // state — used for audio-focus handling (e.g. release audio during calls).
    fun setOutputSuspended(on: Boolean) = Pdmobile.setOutputSuspended(on)

    fun volume(): Double = Pdmobile.volume()
    fun state(): Int = Pdmobile.state().toInt()
    fun format(): String = Pdmobile.format()
    // The chip for the playing stream ("MP3", "FLAC"): the engine's, no app splits the label.
    fun formatChip(): String = Pdmobile.formatChip()

    /** The format panel's facts, read when it opens. */
    suspend fun formatDetails(): FormatDetails? = io {
        val o = JSONObject(Pdmobile.formatDetailsJSON())
        FormatDetails(
            o.optString("label"), o.optString("detail"), o.optString("setting"), o.optBoolean("preview"),
        )
    }
    fun nowPlayingVersion(): Long = Pdmobile.nowPlayingVersion()
    fun nowPlaying(): Track? = Json.nowPlaying(Pdmobile.nowPlaying())
    fun elsewhere(): Elsewhere? = Json.elsewhere(Pdmobile.elsewhereJSON())

    // ---- settings ----

    fun setQuality(level: Int) = Pdmobile.setQuality(level.toLong())
    fun quality(): Int = Pdmobile.quality().toInt()
    fun setReplayGain(on: Boolean) = Pdmobile.setReplayGain(on)
    fun replayGain(): Boolean = Pdmobile.replayGain()
    fun setGapless(on: Boolean) = Pdmobile.setGapless(on)
    fun setLyricsOther(on: Boolean) = Pdmobile.setLyricsOther(on)
    /** The sort a list was left in, kept across runs (engine.ListSort); setListSort keeps one. */
    fun listSort(list: String): String = Pdmobile.listSort(list)
    fun setListSort(list: String, sort: String) = Pdmobile.setListSort(list, sort)
    fun lyricsOther(): Boolean = Pdmobile.lyricsOther()
    fun gapless(): Boolean = Pdmobile.gapless()
    fun setCrossfadeMs(ms: Int) = Pdmobile.setCrossfadeMS(ms.toLong())
    fun crossfadeMs(): Int = Pdmobile.crossfadeMS().toInt()
    // What follows a track played from search results: 0 the next results, 1 nothing,
    // 2 the track's radio.
    fun setAfterSearch(mode: String) = Pdmobile.setAfterSearch(mode)
    fun afterSearch(): String = Pdmobile.afterSearch()

    // The last track's mix follows the end of a queue (on by default).
    fun autoplay(): Boolean = Pdmobile.autoplay()
    fun setAutoplay(on: Boolean) = Pdmobile.setAutoplay(on)

    // A playlist [title] from CSV text (another service's export); null when nothing matched.
    suspend fun importPlaylistCsv(csv: String, title: String): ImportReport? =
        io { Json.importReport(Pdmobile.importPlaylistCSV(csv, title)) }
    suspend fun playlistCleanup(id: String): CleanupReport? = io { Json.cleanupReport(Pdmobile.playlistCleanup(id)) }
    suspend fun removeFromPlaylistAll(id: String, ids: List<String>): Boolean =
        io { Pdmobile.removeFromPlaylistAll(id, org.json.JSONArray(ids).toString()) }
    suspend fun historyCsv(): String = io { Pdmobile.historyCSV() }
    suspend fun qrPng(text: String, size: Int): ByteArray? = io { Pdmobile.qrpng(text, size.toLong()) }
    fun searchPick(index: Int, n: Int): SearchPicked = Pdmobile.searchPick(index.toLong(), n.toLong())

    // Raw-stream on-disk cache budget in MB (0 = off, the default); the engine applies a change
    // at once and keeps it.
    fun mediaCacheMB(): Int = Pdmobile.mediaCacheMB().toInt()
    suspend fun setMediaCacheMB(mb: Int): Boolean =
        io { Pdmobile.setMediaCacheMB(mb.toLong()) }

    // ---- equalizer + mono downmix ----
    // The engine owns all EQ state and persistence (manual band edits flip the
    // preset to "custom" engine-side); these only read state / forward changes.

    fun eqState(): EqState? = Json.eqState(Pdmobile.eqjson())
    fun setEqEnabled(on: Boolean) = setEq("""{"enabled":$on}""")
    fun setEqMono(on: Boolean) = setEq("""{"mono":$on}""")
    fun setEqPreset(name: String) = setEq("""{"preset":${JSONObject.quote(name)}}""")
    fun setEqBand(index: Int, gainDb: Double) = setEq("""{"band":{"index":$index,"gainDb":$gainDb}}""")
    fun setEqPreamp(db: Double) = setEq("""{"preampDb":$db}""")

    private fun setEq(js: String) = Pdmobile.setEQJSON(js)

    // ---- sleep timer ----
    // Pause after [minutes] (auto fade-out), or when the current track ends when
    // [endOfTrack] is true. minutes <= 0 with endOfTrack == false cancels the timer.
    fun setSleepTimer(minutes: Int, endOfTrack: Boolean) =
        Pdmobile.setSleepTimer(minutes.toLong(), if (endOfTrack) 1L else 0L)
    fun cancelSleepTimer() = Pdmobile.cancelSleepTimer()
    fun sleepActive(): Boolean = Pdmobile.sleepActive() != 0L
    fun sleepEndOfTrack(): Boolean = Pdmobile.sleepEndOfTrack() != 0L
    fun sleepRemainingMs(): Long = Pdmobile.sleepRemainingMS()

    // ---- library writes ----

    suspend fun addFavorite(id: String): Boolean = io { Pdmobile.addFavorite(id) }
    suspend fun removeFavorite(id: String): Boolean = io { Pdmobile.removeFavorite(id) }
    suspend fun addToPlaylist(playlistId: String, trackId: String): Boolean =
        io { Pdmobile.addToPlaylist(playlistId, trackId) }
    // Every playable track of an album or playlist ([kind] "album" or "playlist") into [playlistId]
    // in one request: the count added, -1 on failure.
    suspend fun addCollectionToPlaylist(kind: String, id: String, playlistId: String): Int =
        io { Pdmobile.addCollectionToPlaylist(kind, id, playlistId).toInt() }
    suspend fun removeFromPlaylist(playlistId: String, trackId: String): Boolean =
        io { Pdmobile.removeFromPlaylist(playlistId, trackId) }
    suspend fun createPlaylist(title: String): String? = io { Json.playlistId(Pdmobile.createPlaylist(title, "")) }
    // A new playlist holding [ids] in their order: its id, null on failure.
    suspend fun createPlaylistWith(title: String, ids: List<String>): String? =
        io { Json.playlistId(Pdmobile.createPlaylist(title, org.json.JSONArray(ids).toString())) }
    // An own playlist's details; null when the reply failed.
    suspend fun playlistDetails(id: String): PlaylistInfo? = io {
        raw(Pdmobile.playlistDetailsJSON(id))?.let { s ->
            val o = JSONObject(s)
            PlaylistInfo(o.optString("title"), o.optString("description"), o.optBoolean("isPrivate"), o.optBoolean("isCollaborative"))
        }
    }
    suspend fun updatePlaylist(id: String, title: String, description: String, isPrivate: Boolean, isCollaborative: Boolean): Boolean = io {
        val change = JSONObject().put("title", title).put("description", description).put("isPrivate", isPrivate).put("isCollaborative", isCollaborative)
        Pdmobile.updatePlaylist(id, change.toString())
    }
    suspend fun renamePlaylist(id: String, title: String): Boolean =
        io { Pdmobile.renamePlaylist(id, title) }
    suspend fun deletePlaylist(id: String): Boolean = io { Pdmobile.deletePlaylist(id) }

    // ---- Purple Disc Connect ----

    suspend fun discoverDevices(timeoutMs: Long = 700L): List<ConnectDevice> =
        io { Json.devices(Pdmobile.discoverDevices(timeoutMs)) }
    suspend fun connectDevice(addr: String): Boolean =
        io { Pdmobile.connectDevice(addr) }.also { updateConnectActive() }
    /** The last [connectDevice] was refused because that device takes paired devices only. */
    fun connectNeedsPairing(): Boolean = Pdmobile.connectNeedsPairing()
    /** Trades the code the device shows for a session [connectDevice] uses; false for a wrong one. */
    suspend fun pairDevice(addr: String, code: String): Boolean = io { Pdmobile.pairDevice(addr, code) }
    /** A new code for another device: what the dialog says, and its Forget button's label ("" none). */
    suspend fun pairingHost(): Pair<String, String> = io { JSONObject(Pdmobile.pairingHostJSON("")).let { it.getString("text") to it.getString("forget") } }
    suspend fun forgetPairedDevices() = io { Pdmobile.forgetPairedDevices() }
    suspend fun requirePairing(): Boolean = io { Pdmobile.requirePairing() }
    suspend fun setRequirePairing(on: Boolean): Boolean = io { Pdmobile.setRequirePairing(on); Pdmobile.requirePairing() }
    // Suspend: sends a final Stop to the remote over HTTP, so keep it off main.
    suspend fun disconnectDevice() = io { Pdmobile.disconnectDevice() }.also { updateConnectActive() }
    fun connectedDevice(): String = Pdmobile.connectedDevice()

    // The queue another Purple Disc of the account on the network plays with trackId current;
    // null when none does. Blocking (discovery): call off the main thread.
    fun takeOverJson(trackId: String): JSONObject? =
        Pdmobile.takeOverJSON(trackId)?.takeIf { it.isNotEmpty() }?.let { JSONObject(it) }

    // ---- repeat / shuffle (shuffle reaches a Connect device; repeat stays on this queue) ----

    // mode: 0=off, 1=all, 2=one
    fun setRepeat(mode: Int) = Pdmobile.setRepeat(mode.toLong())
    // on: 0=off, 1=on
    fun setShuffle(on: Int) = Pdmobile.setShuffle(on.toLong())

    // Engine-owned repeat/shuffle truth. While routed to a Connect device these
    // return the remote host's mode (its routed snapshot), so the poll reflects
    // the host's real mode when casting and picks up external/remote changes.
    // mode: 0=off, 1=all, 2=one.
    fun repeatMode(): Int = when (Pdmobile.getRepeat()) {
        "all" -> 1
        "one" -> 2
        else -> 0
    }
    fun shuffleOn(): Boolean = Pdmobile.getShuffle()

    // ---- phone web remote ----

    suspend fun setWebRemoteEnabled(on: Boolean) =
        io { Pdmobile.webRemoteSetEnabled(if (on) 1L else 0L) }

    fun webRemoteInfo(): WebRemoteInfo? =
        Json.webRemoteInfo(Pdmobile.webRemoteInfo())

    suspend fun webRemoteQRPng(): ByteArray =
        io { Pdmobile.webRemoteQRPNG() ?: ByteArray(0) }

    // ---- Purple Disc Connect host ----
    // Advertise this device so other same-account Purple Disc apps can discover
    // and control it. Mirrors the desktop "make this device reachable" toggle.

    suspend fun setConnectHostEnabled(on: Boolean) {
        io { Pdmobile.connectHostSetEnabled(if (on) 1L else 0L) }
        updateConnectActive()
    }

    // The Connect host is on or a device is selected: the Application keeps the playback
    // service running, so a play a peer starts can begin while the app is in the background.
    private val connectOn = MutableStateFlow(false)
    val connectActive: StateFlow<Boolean> = connectOn.asStateFlow()

    private fun updateConnectActive() {
        connectOn.value = connectHostInfo()?.enabled == true || connectedDevice().isNotBlank()
    }

    fun connectHostInfo(): ConnectHostInfo? =
        Json.connectHostInfo(Pdmobile.connectHostInfo())

    // ---- what an item can do: the engine decides it for every app ----

    // The engine's actions an item of [kind] ("live" a station, "track", "episode") can take:
    // "lyrics", "download", "offline", "playlist", "like", "shuffle", "repeat", "seek", "radio".
    fun capabilities(kind: String): Set<String> = capabilityCache.getOrPut(kind) {
        val a = org.json.JSONArray(Pdmobile.capabilitiesJSON(kind))
        (0 until a.length()).map { a.getString(it) }.toSet()
    }
    private val capabilityCache = java.util.concurrent.ConcurrentHashMap<String, Set<String>>()

    // The engine refuses [action] for an item of [kind] (a station: seek, shuffle, lyrics, ...).
    fun refuses(kind: String, action: String): Boolean = action !in capabilities(kind)

    // An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
    fun itemKey(kind: String, id: String): String = Pdmobile.itemKey(kind, id)

    // An item's deezer.com link by its kind (a station's is its livestream page).
    fun itemShareURL(kind: String, id: String): String = Pdmobile.itemShareURL(kind, id)

    // ---- library, favorites, recommendations ----

    suspend fun libraryAlbums(): List<Album>? = io { Json.libraryAlbums(Pdmobile.libraryJSON("album")) }
    suspend fun libraryArtists(): List<ArtistInfo>? = io { Json.libraryArtists(Pdmobile.libraryJSON("artist")) }
    suspend fun libraryPodcasts(): List<Podcast>? = io { Json.libraryPodcasts(Pdmobile.libraryJSON("podcast")) }

    // An album, artist, playlist or podcast among the favorites (kind "album", "artist", ...).
    suspend fun setFavorite(kind: String, id: String, on: Boolean): Boolean =
        io { Pdmobile.setFavorite(kind, id, on) }

    // What the account pinned to Home, in its order; null when the reply failed.
    suspend fun pinned(): List<SearchItem>? = io {
        raw(Pdmobile.pinnedJSON())?.let { org.json.JSONObject(it).optJSONArray("items")?.toString() }?.let(Json::searchItems)
    }
    // Pins an item to Home or unpins it ([type] "Album", "Playlist", ...): 1 done, 2 Home is full, 0 failed.
    suspend fun setPinned(type: String, id: String, on: Boolean): Int = io { Pdmobile.setPinned(type, id, on).toInt() }

    // Keeps a track ("track") or an artist ("artist") out of the recommendations.
    suspend fun setRecommendationBan(kind: String, id: String, on: Boolean): Boolean =
        io { Pdmobile.setRecommendationBan(kind, id, on) }

    // ---- search ----

    suspend fun searchHistory(n: Int): List<SearchItem>? = io { Json.searchItems(Pdmobile.searchHistoryJSON(n.toLong())) }
    // Records a pick from a search; it runs on past the screen that made it, which navigation closes.
    fun addSearchHistory(type: String, id: String) {
        background.launch { Pdmobile.addSearchHistory(type, id) }
    }
    // Empties the account's search history and the queries kept on this device.
    suspend fun clearSearchHistory(): Boolean = io { Pdmobile.clearSearchHistory() }
    // The queries searched on this device, newest first; also offline.
    suspend fun searchQueries(n: Int): List<String> = io {
        val a = org.json.JSONArray(Pdmobile.searchQueriesJSON(n.toLong()))
        List(a.length()) { a.getJSONObject(it).getString("q") }
    }
    // Records a query searched for; like a pick, it outlives the screen.
    fun addSearchQuery(q: String) {
        if (q.isNotBlank()) background.launch { Pdmobile.addSearchQuery(q) }
    }
    suspend fun removeSearchQuery(q: String): Boolean = io { Pdmobile.removeSearchQuery(q) }
    suspend fun bestResult(q: String): SearchItem? = io { Json.bestResult(Pdmobile.bestResultJSON(q)) }

    // ---- podcasts ----

    suspend fun bookmarks(): Map<String, Bookmark> = io { Json.bookmarks(Pdmobile.episodeBookmarksJSON()) }
    suspend fun markEpisodePlayed(id: String, played: Boolean): Boolean =
        io { Pdmobile.markEpisodePlayed(id, played) }
    fun playbackSpeed(): Double = Pdmobile.playbackSpeed()
    fun setPlaybackSpeed(speed: Double) = Pdmobile.setPlaybackSpeed(speed)

    // ---- offline ----

    // {"error":""} or {"error":"reason"}: the reason, empty when the pin was taken.
    suspend fun pinOffline(kind: String, id: String): String =
        io { JSONObject(Pdmobile.pinOffline(kind, id)).optString("error") }
    suspend fun unpinOffline(kind: String, id: String): String =
        io { JSONObject(Pdmobile.unpinOffline(kind, id)).optString("error") }
    suspend fun offlineTracksOrNull(kind: String, id: String): List<Track>? =
        io { raw(Pdmobile.offlineTracksJSON(kind, id))?.let(Json::tracks) }
    fun offlineMode(): Boolean = Pdmobile.offlineMode()
    fun setOfflineMode(on: Boolean) = Pdmobile.setOfflineMode(on)

    // ---- account settings, cache ----

    suspend fun explicit(): Explicit? = io { Json.explicit(Pdmobile.explicitJSON()) }
    fun singleDevice(): Boolean = Pdmobile.singleDevice()
    fun setSingleDevice(on: Boolean) = Pdmobile.setSingleDevice(on)
    suspend fun cacheStats(): CacheStats? = io { Json.cacheStats(Pdmobile.mediaCacheStatsJSON()) }
    // Clears the stream cache, keeping the offline copies.
    suspend fun clearCache(): Boolean = io { Pdmobile.clearMediaCache(0L) != 0L }

    // The device's addresses may have changed: Connect's discovery joins its group again.
    fun addressesChanged() = Pdmobile.addressesChanged()

    /** A member of the account's Family plan this sign-in may enter. */
    data class FamilyProfile(val userId: String, val name: String, val picture: String, val current: Boolean)

    // The Family plan's members this sign-in may enter; empty without a Family plan.
    suspend fun profiles(): List<FamilyProfile> = io {
        runCatching {
            val a = org.json.JSONArray(Pdmobile.profilesJSON())
            (0 until a.length()).map { i ->
                val o = a.getJSONObject(i)
                FamilyProfile(o.getString("userId"), o.optString("name"), o.optString("picture"), o.optBoolean("current"))
            }
        }.getOrDefault(emptyList())
    }

    // Signs in again as the Family profile userId ("" = the account's own); false when it failed.
    suspend fun switchProfile(userId: String): Boolean = io { Pdmobile.switchProfile(userId) }

    // The bytes at url (a cover); null on any failure and in offline mode.
    suspend fun fetch(url: String): ByteArray? = io { Pdmobile.fetch(url) }
    // A cover's dominant color (ARGB), from the engine's picture cache; null when the picture
    // could not be read.
    suspend fun coverTint(url: String): Int? = io {
        raw(Pdmobile.coverTint(url))?.let { android.graphics.Color.parseColor(JSONObject(it).getString("color")) }
    }

    // A cover's dominant color (ARGB) and how much of it may lie over surface while text keeps
    // 4.5:1 on the mix; null when the picture could not be read.
    suspend fun coverWash(url: String, surface: Int, text: Int): Pair<Int, Float>? = io {
        fun hex(c: Int) = "#%06x".format(c and 0xffffff)
        raw(Pdmobile.coverWash(url, hex(surface), hex(text)))?.let { s ->
            val o = JSONObject(s)
            android.graphics.Color.parseColor(o.getString("color")) to o.getDouble("alpha").toFloat()
        }
    }

    private suspend inline fun <T> io(crossinline block: () -> T): T =
        withContext(Dispatchers.IO) { block() }
}

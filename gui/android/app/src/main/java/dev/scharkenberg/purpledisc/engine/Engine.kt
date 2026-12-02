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

    // The app owns the play order (shuffle only records the flag). Call before [init].
    fun setShuffleHostOwned() = Pdmobile.setShuffleHostOwned(true)

    // Deezer refused the account's login since it signed in.
    fun sessionExpired(): Boolean = Pdmobile.sessionExpired()

    // Every track the account can play offline; null when the reply failed.
    suspend fun offlineIds(): Set<String>? = io { Json.ids(Pdmobile.offlineIDsJSON()) }

    // The account's pins, newest first; null when the reply failed.
    suspend fun offlineCollections(): List<OfflineCollection>? =
        io { Json.offlineCollections(Pdmobile.offlineCollectionsJSON()) }

    // Whether offline fetches run, and how many tracks they have fetched so far.
    suspend fun offlineProgress(): OfflineProgress? =
        io { Json.offlineProgress(Pdmobile.offlineProgressJSON()) }

    // Why the most recent [init] failed: 0 ok, 1 ARL expired/invalid, 2 no
    // internet, 3 other. Only meaningful right after [init] returned false.
    // gomobile maps Go int -> Java long, hence toInt().
    fun loginErrorKind(): Int = Pdmobile.loginErrorKind().toInt()

    suspend fun account(): Account? = withContext(Dispatchers.IO) {
        Json.account(Pdmobile.account())
    }

    fun userId(): String = Pdmobile.userID()

    // Names the list the next plays come from (see [ListenContext]).
    fun setListenContext(context: ListenContext) {
        Pdmobile.setListenContext(context.type, context.id)
    }

    fun setClientInfo(client: String, device: String) {
        Pdmobile.setClientInfo(client, device)
    }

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
    suspend fun lyricsOrNull(id: String): Lyrics? =
        io { raw(Pdmobile.lyrics(id))?.let(Json::lyrics) }
    suspend fun playlistTracksOrNull(id: String): List<Track>? =
        io { raw(Pdmobile.playlistTracks(id))?.let(Json::tracks) }
    suspend fun albumTracksOrNull(id: String): List<Track>? =
        io { raw(Pdmobile.albumTracks(id))?.let(Json::tracks) }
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
    // HistoryRecentJSON returns a bare JSON array (newest first); HistoryStatsJSON
    // returns {topTracks,topArtists,totalSeconds}. gomobile maps Go int -> Java
    // long, hence the toLong() on the argument.

    suspend fun historyRecent(n: Int): List<HistoryEntry> =
        io { Json.historyRecent(Pdmobile.historyRecentJSON(n.toLong())) }
    suspend fun historyStats(sinceDays: Int): HistoryStats =
        io { Json.historyStats(Pdmobile.historyStatsJSON(sinceDays.toLong())) }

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
    // Resolves and buffers the NEXT queue track so the engine swaps into it
    // seamlessly at the track boundary instead of the UI doing a full network
    // re-resolve (mirrors the desktop GUIs' DZPreload).
    suspend fun preload(id: String) = io { Pdmobile.preload(id) }

    // Discards a previously armed preload. Call whenever the upcoming track
    // stops being deterministic (shuffle/repeat toggles, queue edits, stop).
    suspend fun clearPreload() = io { Pdmobile.clearPreload() }

    // ---- engine queue sync (app queue -> engine) ----
    // Mirror the app-owned queue into the engine so remote controllers see the
    // real queue on /status and /next|/prev walk it, and so the engine can own
    // gapless-promote over the synced queue. [json] is a JSON array in the shared
    // list wire shape ({id,name,durationMs,artistLine,artistId,artists,albumName,
    // artworkUrl,explicit}; see PlayerController.queueJson). setQueueJson resets
    // the engine cursor to 0, so always follow it with [setQueueIndex].
    suspend fun setQueueJson(json: String) = io { Pdmobile.setQueueJSON(json) }
    suspend fun setQueueIndex(i: Int) = io { Pdmobile.setQueueIndex(i.toLong()) }

    // ---- engine queue adoption (engine -> app) ----
    // QueueVersion bumps on every change of the engine queue's content (a remote controller
    // editing this device's queue, /play/album, …), not on cursor moves; the poll reads it and
    // pulls the full [queueSnapshot] only when it moved, to adopt a remote's edits, and reads
    // the cursor, which a remote's next and previous move. All are synchronous engine reads.
    fun queueVersion(): Long = Pdmobile.queueVersion()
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
    // Moves whenever a job starts, progresses or ends; a cheap read.
    fun downloadJobsVersion(): Long = Pdmobile.downloadJobsVersion()
    suspend fun cancelDownload(id: Long): Boolean = io { Pdmobile.downloadCancel(id) }

    // The shared default download folder (empty when the engine has none yet).
    suspend fun downloadDir(): String = io { Pdmobile.downloadDir() }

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
    fun positionMs(): Long = Pdmobile.positionMS()
    fun durationMs(): Long = Pdmobile.durationMS()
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
    fun finishedCount(): Int = Pdmobile.finishedCount().toInt()
    fun nowPlayingVersion(): Long = Pdmobile.nowPlayingVersion()
    fun nowPlaying(): Track? = Json.nowPlaying(Pdmobile.nowPlaying())
    fun elsewhereVersion(): Long = Pdmobile.elsewhereVersion()
    fun elsewhere(): Elsewhere? = Json.elsewhere(Pdmobile.elsewhereJSON())

    // ---- settings ----

    fun setQuality(level: Int) = Pdmobile.setQuality(level.toLong())
    fun quality(): Int = Pdmobile.quality().toInt()
    fun setReplayGain(on: Boolean) = Pdmobile.setReplayGain(on)
    fun replayGain(): Boolean = Pdmobile.replayGain()
    fun setGapless(on: Boolean) = Pdmobile.setGapless(on)
    fun gapless(): Boolean = Pdmobile.gapless()
    fun setCrossfadeMs(ms: Int) = Pdmobile.setCrossfadeMS(ms.toLong())
    fun crossfadeMs(): Int = Pdmobile.crossfadeMS().toInt()
    // What follows a track played from search results: 0 the next results, 1 nothing,
    // 2 the track's radio.
    fun setAfterSearch(mode: String) = Pdmobile.setAfterSearch(mode)
    fun afterSearch(): String = Pdmobile.afterSearch()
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

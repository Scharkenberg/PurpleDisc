package dev.scharkenberg.purpledisc.ui.screens

import kotlinx.coroutines.flow.first
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.listEnd
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import dev.scharkenberg.purpledisc.ui.components.DownloadJobs
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.Radio
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.heading
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.ui.readableWidth
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.OfflineCollection
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.TrackRow
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.theme.Space
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.scharkenberg.purpledisc.ui.components.ListControls
import dev.scharkenberg.purpledisc.ui.components.rememberListSort
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.platform.LocalContext
import android.text.format.Formatter

// Under this much free space the Downloads page warns.
private const val LOW_SPACE_BYTES = 1L shl 30

/** The Library tab: one row per page. Offline mode keeps the pages that need no network. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryScreen(offlineMode: Boolean, onNavigate: (String) -> Unit) {
    // Two groups, as every app has them: the account's music, then the rest of Deezer (Radio, the
    // recaps page with the year's story, the year on Deezer and the months, Music Together).
    // Notifications are behind Home's bell only.
    val music = buildList {
        if (!offlineMode) {
            add(Triple(Icons.Filled.Favorite, R.string.home_liked, Routes.LIKED))
            add(Triple(Icons.AutoMirrored.Filled.QueueMusic, R.string.playlists_title, Routes.PLAYLISTS))
            add(Triple(Icons.Filled.Album, R.string.section_albums, Routes.ALBUMS))
            add(Triple(Icons.Filled.Person, R.string.section_artists, Routes.ARTISTS))
            add(Triple(Icons.Filled.Podcasts, R.string.podcasts_title, Routes.PODCASTS))
        }
        add(Triple(Icons.Filled.DownloadDone, R.string.library_downloaded, Routes.DOWNLOADED))
        add(Triple(Icons.Filled.History, R.string.section_recently_played, Routes.HISTORY))
    }
    val more = if (offlineMode) emptyList() else listOf(
        Triple(Icons.Filled.Radio, R.string.radio_title, Routes.RADIO),
        Triple(Icons.Filled.AutoAwesome, R.string.recaps_title, Routes.MONTHS),
        Triple(Icons.Filled.Groups, R.string.together_title, Routes.GROUPS),
    )
    Scaffold(topBar = { TopAppBar(title = { Text(stringResource(R.string.nav_library)) }) }) { padding ->
        LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
            if (!offlineMode) item(key = "recap") { RecapBanner { onNavigate(Routes.RECAP) } }
            if (!offlineMode) item(key = "month") { MonthBanner(onNavigate) }
            item(key = "musicHead") { LibraryHeader(stringResource(R.string.library_your_music)) }
            items(music, key = { it.third }) { (icon, label, route) -> LibraryRow(icon, stringResource(label)) { onNavigate(route) } }
            if (more.isNotEmpty()) {
                item(key = "moreHead") { LibraryHeader(stringResource(R.string.library_more)) }
                items(more, key = { it.third }) { (icon, label, route) -> LibraryRow(icon, stringResource(label)) { onNavigate(route) } }
            }
        }
    }
}

@Composable
private fun LibraryHeader(label: String) {
    Text(label, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary,
        modifier = Modifier.padding(start = Space.l, end = Space.l, top = Space.l, bottom = Space.xs).semantics { heading() })
}

@Composable
private fun LibraryRow(icon: ImageVector, label: String, onClick: () -> Unit) {
    ListItem(onClick = onClick, leadingContent = { Icon(icon, contentDescription = null) }) { Text(label) }
}

/** The account's favorite albums, artists or podcasts ([kind]). */
@Composable
fun LibraryListScreen(kind: String, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val title = stringResource(
        when (kind) {
            "album" -> R.string.section_albums
            "artist" -> R.string.section_artists
            else -> R.string.podcasts_title
        },
    )
    val icon = when (kind) {
        "album" -> Icons.Filled.Album
        "artist" -> Icons.Filled.Person
        else -> Icons.Filled.Podcasts
    }
    // One row shape for the three kinds: title, subtitle, cover, route.
    val (load, retry) = rememberLoad("library:$kind") {
        when (kind) {
            "album" -> Engine.libraryAlbums()?.map { listOf(it.name, it.artistLine, it.artworkUrl, Routes.album(it.id, it.name), it.id) }
            "artist" -> Engine.libraryArtists()?.map { listOf(it.name, "", it.artworkUrl, Routes.artist(it.id, it.name), it.id) }
            else -> Engine.libraryPodcasts()?.map { listOf(it.name, "", it.artworkUrl, Routes.podcast(it.id, it.name), it.id) }
        }
    }
    // A filter and a sort, as the track lists have; the sort is kept by the engine per list.
    var query by rememberSaveable { mutableStateOf("") }
    var sort by rememberListSort("library:$kind")
    Scaffold(topBar = { PageBar(title, onBack) }) { padding ->
        LoadView(load, retry, icon, stringResource(R.string.tracklist_empty), Modifier.padding(padding), isEmpty = { it.isEmpty() }) { list ->
            val shown = remember(list, query, sort) {
                val q = query.trim()
                val found = if (q.isEmpty()) list else list.filter { it[0].contains(q, ignoreCase = true) || it[1].contains(q, ignoreCase = true) }
                when (sort) {
                    dev.scharkenberg.purpledisc.ui.components.TrackSort.TITLE -> found.sortedBy { it[0].lowercase() }
                    dev.scharkenberg.purpledisc.ui.components.TrackSort.ARTIST -> found.sortedBy { it[1].lowercase() }
                    else -> found
                }
            }
            LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
                item(key = "controls") { ListControls(query, { query = it }, sort, { sort = it }) }
                items(shown, key = { it[3] }) { (name, sub, art, route, id) ->
                    CoverRow(name, sub, art, onClick = { onNavigate(route) }, round = kind == "artist", favorite = kind to id)
                }
            }
        }
    }
}

/**
 * The music kept offline: the pinned albums and playlists, with how far their fetch got,
 * then the tracks kept one by one. It follows the fetches as they go.
 */
@Composable
fun DownloadedScreen(player: PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val offlineIds by player.offlineIds.collectAsStateWithLifecycle()
    // Retry reads again even when the kept ids did not change; a fetch under way is read each
    // second, so its count moves.
    var attempt by remember { mutableIntStateOf(0) }
    // What the music kept offline takes, against the space left on the phone.
    var used by remember { mutableLongStateOf(0L) }
    val ctx = LocalContext.current
    val free = remember(used) { android.os.StatFs(ctx.filesDir.path).availableBytes }
    val load by produceState<Load<Pair<List<OfflineCollection>, List<Track>>>>(Load.Loading, offlineIds, attempt) {
        val collections = Engine.offlineCollections()
        val tracks = Engine.offlineTracksOrNull("track", "")
        used = collections?.sumOf { it.bytes } ?: used
        value = if (collections == null || tracks == null) Load.Failed else Load.Ready(collections.filter { it.kind != "track" } to tracks)
    }
    // While a collection fetches, its count is read again each second, only with the page in
    // sight: an Activity in the background keeps its composition and this effect, which would
    // otherwise read the engine each second for nobody.
    val lifecycle = androidx.lifecycle.compose.LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(load) {
        val fetching = (load as? Load.Ready)?.value?.first?.any { it.fetched < it.trackCount } == true
        if (fetching) {
            kotlinx.coroutines.delay(1000)
            lifecycle.currentStateFlow.first { it.isAtLeast(androidx.lifecycle.Lifecycle.State.STARTED) }
            attempt++
        }
    }
    val jobs by player.downloads.collectAsStateWithLifecycle()
    val context = ListenContext.NONE
    Scaffold(topBar = { PageBar(stringResource(R.string.library_downloaded), onBack) }) { padding ->
      Column(Modifier.fillMaxSize().padding(padding)) {
        // The downloads to the folder, while this session has any, above the music kept offline.
        Box(Modifier.readableWidth()) { DownloadJobs(jobs, player::cancelDownload) }
        LoadView(load, { attempt++; player.refreshOfflineIds() }, Icons.Filled.DownloadDone, stringResource(R.string.offline_empty), isEmpty = { it.first.isEmpty() && it.second.isEmpty() }) { (collections, tracks) ->
            LazyColumn(Modifier.fillMaxSize().readableWidth(), contentPadding = listEnd()) {
                item(key = "storage") {
                    Column(Modifier.padding(horizontal = Space.l, vertical = Space.s)) {
                        Text(
                            stringResource(R.string.storage_line, Formatter.formatShortFileSize(ctx, used), Formatter.formatShortFileSize(ctx, free)),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        if (free < LOW_SPACE_BYTES) {
                            Text(stringResource(R.string.storage_low), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
                        }
                    }
                }
                items(collections, key = { "${it.kind}:${it.id}" }) { c ->
                    val count = pluralStringResource(R.plurals.n_tracks, c.trackCount, c.trackCount)
                    val line = if (c.fetched < c.trackCount) stringResource(R.string.offline_progress, c.fetched, c.trackCount)
                        else if (c.bytes > 0) "$count · ${Formatter.formatShortFileSize(ctx, c.bytes)}" else count
                    // Smart downloads' newest liked tracks: a pin of their own, with no menu.
                    val smart = c.kind == "liked"
                    CoverRow(if (smart) stringResource(R.string.smart_collection) else c.title, line, c.cover, favorite = ("album" to c.id).takeIf { c.kind == "album" },
                        menu = if (smart) null else CollectionSheetRequest(c.kind, c.id, c.title), onClick = {
                        onNavigate(when (c.kind) { "album" -> Routes.album(c.id, c.title); "liked" -> Routes.SMART; else -> Routes.playlist(c.id, c.title) })
                    })
                }
                if (tracks.isNotEmpty()) {
                    item(key = "tracks") { SectionHeader(stringResource(R.string.section_tracks)) }
                    itemsIndexed(tracks, key = { _, t -> "t-${t.id}" }) { i, t ->
                        TrackRow(t, player, context, onClick = { player.playQueue(tracks, i, context) })
                    }
                }
            }
        }
      }
    }
}

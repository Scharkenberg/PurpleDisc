package dev.scharkenberg.purpledisc.tv

import dev.scharkenberg.purpledisc.ui.components.menuOf
import dev.scharkenberg.purpledisc.ui.components.LocalCollectionSheet
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.CollectionSheet
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.DeleteSweep
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Quiz
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Podcasts
import androidx.compose.material.icons.filled.Radio
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Mic
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material.icons.filled.Speaker
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Stream
import androidx.compose.material.ripple.RippleAlpha
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalRippleConfiguration
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RippleConfiguration
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import dev.scharkenberg.purpledisc.AppViewModel
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Playlist
import dev.scharkenberg.purpledisc.engine.SearchItem
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.heartKey
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.engine.secondLine
import dev.scharkenberg.purpledisc.ui.components.liveLabel
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.player.PlayerState
import dev.scharkenberg.purpledisc.player.eventMessage
import dev.scharkenberg.purpledisc.ui.LocalWindowLayout
import dev.scharkenberg.purpledisc.ui.WindowLayout
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.LocalOfflineIds
import dev.scharkenberg.purpledisc.ui.components.LocalOfflineMode
import dev.scharkenberg.purpledisc.ui.components.LocalIsPlaying
import dev.scharkenberg.purpledisc.ui.components.LocalPlayingId
import dev.scharkenberg.purpledisc.ui.components.LocalTrackSheet
import dev.scharkenberg.purpledisc.ui.components.TrackSheet
import dev.scharkenberg.purpledisc.ui.components.TrackSheetRequest
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.greeting
import dev.scharkenberg.purpledisc.ui.components.historyTrack
import dev.scharkenberg.purpledisc.ui.components.openPinned
import dev.scharkenberg.purpledisc.ui.components.rememberFlowMoods
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.components.rememberPinned
import dev.scharkenberg.purpledisc.ui.components.rememberPlayingFrom
import dev.scharkenberg.purpledisc.ui.components.rememberSearch
import dev.scharkenberg.purpledisc.ui.components.routeOf
import dev.scharkenberg.purpledisc.ui.screens.ArtistProfileScreen
import dev.scharkenberg.purpledisc.ui.screens.ChartsScreen
import dev.scharkenberg.purpledisc.ui.screens.ClearQueueDialog
import dev.scharkenberg.purpledisc.ui.screens.CollectionScreen
import dev.scharkenberg.purpledisc.ui.screens.HistoryScreen
import dev.scharkenberg.purpledisc.ui.screens.StatsScreen
import dev.scharkenberg.purpledisc.ui.screens.RecapScreen
import dev.scharkenberg.purpledisc.ui.screens.DownloadedScreen
import dev.scharkenberg.purpledisc.ui.screens.EpisodesScreen
import dev.scharkenberg.purpledisc.ui.screens.EqualizerScreen
import dev.scharkenberg.purpledisc.ui.screens.LibraryListScreen
import dev.scharkenberg.purpledisc.ui.screens.LyricsScreen
import dev.scharkenberg.purpledisc.ui.screens.NowPlayingScreen
import dev.scharkenberg.purpledisc.ui.screens.PlaylistsScreen
import dev.scharkenberg.purpledisc.ui.screens.SettingsScreen
import dev.scharkenberg.purpledisc.ui.theme.DeezerPurple
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.ui.components.favoriteOf
import dev.scharkenberg.purpledisc.ui.components.trackOf
import dev.scharkenberg.purpledisc.ui.components.LocalFavoriteKeys
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.distinctUntilChanged
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.foundation.layout.width
import dev.scharkenberg.purpledisc.data.Library

/**
 * The TV app: the rail's pages (Home, Search, Library, History, Queue, Settings) drawn for the
 * 10-foot view, and the pages they open (album, playlist, artist, podcast, charts, the player,
 * lyrics, the library lists, downloads, all settings) shared with the phone app, so both offer
 * the same features with the same loading, error and retry states. BACK goes back a page, then
 * to Home; on Home it leaves the app.
 */
// The tuner's chip among Flow's moods (no mood has this id).
private const val TUNE = "\u0000tune"

private data class TopState(val playingId: String?, val playing: Boolean, val bar: Boolean)

/** The player bar with the whole player state, collected here and nowhere above. */
@Composable
private fun TvNowPlayingBarHost(player: dev.scharkenberg.purpledisc.player.PlayerController, onOpen: () -> Unit, onPlayHere: (dev.scharkenberg.purpledisc.engine.Track) -> Unit, modifier: Modifier) {
    val state by player.state.collectAsStateWithLifecycle()
    TvNowPlayingBar(state = state, player = player, onOpen = onOpen, onPlayHere = onPlayHere, modifier = modifier)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TvRootScreen(vm: AppViewModel) {
    val navController = rememberNavController()
    val player = vm.player
    // Only what the frame needs (the playing id, playing or not, a bar to show): a queue edit, a
    // format chip or the volume recomposes the bar alone, not the whole TV UI.
    val top by remember(player) {
        player.state.map { TopState(it.current?.id, it.isPlaying, it.current != null || it.showElsewhere) }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(TopState(null, false, false))
    val offlineIds by player.offlineIds.collectAsStateWithLifecycle()
    var sheet by remember { mutableStateOf<TrackSheetRequest?>(null) }
    // An album's, playlist's or station's sheet, on a held OK on its card.
    var collectionSheet by remember { mutableStateOf<CollectionSheetRequest?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current

    val route = navController.currentBackStackEntryAsState().value?.destination?.route
    // The rail marks the page's own tab, else the tab it was opened from.
    var tab by rememberSaveable { mutableStateOf(TvNav.Home) }
    TvNav.entries.firstOrNull { it.route == route }?.let { tab = it }

    fun nav(r: String) = navController.navigate(r) { launchSingleTop = true }
    fun select(t: TvNav) {
        // The tab already shown goes back to its first page.
        if (t == tab && navController.popBackStack(t.route, inclusive = false)) return
        tab = t
        navController.navigate(t.route) {
            popUpTo(navController.graph.findStartDestination().id) { saveState = true }
            launchSingleTop = true
            restoreState = true
        }
    }
    val back: () -> Unit = { if (navController.previousBackStackEntry != null) navController.popBackStack() }
    // A tab's own page goes back to Home; Home itself leaves the app.
    BackHandler(enabled = navController.previousBackStackEntry == null && route != Routes.HOME) { select(TvNav.Home) }

    fun message(text: String) = Toast.makeText(context, text, Toast.LENGTH_SHORT).show()
    // Player outcomes (downloads, failed plays) and a reverted Like as a Toast: TV has no snackbar.
    LaunchedEffect(player) { player.events.collect { message(eventMessage(context, it)) } }
    LaunchedEffect(Unit) { Favorites.failures.collect { message(context.getString(R.string.favorite_update_failed)) } }

    // Not under the player and the lyrics, which show the track themselves.
    val showBar = top.bar && route != Routes.NOW_PLAYING && route != Routes.LYRICS
    // A page that opens takes the focus, so the D-pad moves on it and not on the rail. A page still
    // loading has nothing to focus yet: the focus goes to it once it has, within a few seconds.
    val contentFocus = remember { FocusRequester() }
    var contentHasFocus by remember { mutableStateOf(false) }
    // The remote's keys pressed: the first one ends the wait below (the user moves the focus now).
    var keys by remember { mutableIntStateOf(0) }
    val focusManager = LocalFocusManager.current
    LaunchedEffect(route) {
        if (route == null) return@LaunchedEffect
        val until = System.currentTimeMillis() + FOCUS_WAIT_MS
        val keysAtStart = keys
        var held = 0
        while (System.currentTimeMillis() < until && keys == keysAtStart) {
            withFrameNanos {}
            // Held a few checks in a row: on the new page, not on one leaving.
            if (contentHasFocus) {
                if (++held >= FOCUS_HELD) break
                delay(FOCUS_RETRY_MS)
                continue
            }
            held = 0
            // From the rail's top, as the remote's Right does, so the page takes it at its top; with
            // nothing focused, the page's first item.
            repeat(TvNav.entries.size) { focusManager.moveFocus(FocusDirection.Up) }
            if (!focusManager.moveFocus(FocusDirection.Right)) contentFocus.requestFocus()
            delay(FOCUS_RETRY_MS)
        }
    }
    val favoriteKeys by Favorites.ids.collectAsStateWithLifecycle()
    CompositionLocalProvider(
        LocalFavoriteKeys provides favoriteKeys,
        // Focus shows strongly on the pages shared with the phone too, seen from the sofa.
        LocalRippleConfiguration provides RippleConfiguration(DeezerPurple, TvFocusAlpha),
        LocalPlayingId provides top.playingId.orEmpty(),
        LocalIsPlaying provides top.playing,
        LocalOfflineIds provides offlineIds,
        LocalTrackSheet provides { sheet = it },
        LocalCollectionSheet provides { collectionSheet = it },
        LocalOfflineMode provides vm.offlineMode,
        dev.scharkenberg.purpledisc.ui.components.LocalTv provides true,
    ) {
        // Home has a faint purple wash at the top, as on the phone.
        Box(
            Modifier.fillMaxSize().background(TvPalette.Ink).then(if (route == Routes.HOME) Modifier.background(TvPalette.wash) else Modifier)
                .onPreviewKeyEvent { if (it.type == KeyEventType.KeyDown) keys++; false },
        ) {
            Box(Modifier.fillMaxSize().padding(bottom = if (showBar) TvSpace.bar else 0.dp)) {
                BoxWithConstraints(
                    // The rail's pages run their shelves to near the edge; the phone's keep to the safe area.
                    Modifier.fillMaxSize().padding(start = TvSpace.rail, top = TvSpace.safeV, end = if (TvNav.entries.any { it.route == route }) TvSpace.safeH - TvSpace.page else TvSpace.safeH)
                        .onFocusChanged { contentHasFocus = it.hasFocus }
                        .focusRequester(contentFocus).focusGroup(),
                ) {
                    val layout = remember(maxWidth, maxHeight) { WindowLayout.of(maxWidth, maxHeight) }
                    CompositionLocalProvider(LocalWindowLayout provides layout) {
                        // Pages switch at once: a page fading out would hold the focus until it is gone.
                        NavHost(
                            navController,
                            startDestination = Routes.HOME,
                            modifier = Modifier.fillMaxSize(),
                            enterTransition = { EnterTransition.None },
                            exitTransition = { ExitTransition.None },
                        ) {
                            composable(Routes.HOME) { TvHome(player, ::nav) }
                            composable(Routes.SEARCH) { TvSearch(player, ::nav) }
                            composable(Routes.LIBRARY) { TvLibrary(player, ::nav) }
                            // The phone's page: the recent plays with their filter and sort, and the way to the stats.
        composable(Routes.HISTORY) { HistoryScreen(player, back, onStats = { nav(Routes.STATS) }) }
        composable(Routes.STATS) { StatsScreen(player, back, ::nav) }
        composable(Routes.MONTHS) { dev.scharkenberg.purpledisc.ui.screens.MonthsScreen(back, ::nav) }
        composable(Routes.INBOX) { dev.scharkenberg.purpledisc.ui.screens.InboxScreen(back, ::nav) }
        composable(Routes.GROUPS) { dev.scharkenberg.purpledisc.ui.screens.GroupsScreen(player, back, ::nav) }
        composable(Routes.WEB) { e ->
            RecapScreen(e.arguments?.getString("kind").orEmpty(), e.arguments?.getString("id").orEmpty().trim(), back, ::nav)
        }
        composable(Routes.RECAP) { dev.scharkenberg.purpledisc.ui.screens.RecapYearScreen(back, ::nav) }
        composable(Routes.CHANNEL) { e -> dev.scharkenberg.purpledisc.ui.screens.ChannelScreen(e.arguments?.getString("page").orEmpty(), back, ::nav) }
        composable(Routes.MONTH) { e ->
            dev.scharkenberg.purpledisc.ui.screens.RecapMonthScreen(e.arguments?.getString("year")?.toIntOrNull() ?: 0, e.arguments?.getString("month")?.toIntOrNull() ?: 0, player, back, ::nav)
        }
        composable(Routes.SMART) { CollectionScreen("smart", "smart", stringResource(R.string.smart_collection), player, back) }
                            composable(Routes.QUEUE) { TvQueue(player) }
                            composable(TvNav.Settings.route) {
                                TvSettingsScreen(account = vm.account, onLogout = { vm.logout() }, onMore = { nav(Routes.SETTINGS) }, onSwitchProfile = vm::switchProfile)
                            }
                            // The pages shared with the phone app.
                            composable(Routes.LIKED) { CollectionScreen("liked", "", stringResource(R.string.home_liked), player, back) }
                            composable(Routes.PLAYLISTS) { PlaylistsScreen(onBack = back, onNavigate = ::nav, onMessage = ::message, scope = scope) }
                            composable(Routes.ALBUMS) { LibraryListScreen("album", back, ::nav) }
                            composable(Routes.ARTISTS) { LibraryListScreen("artist", back, ::nav) }
                            composable(Routes.PODCASTS) { LibraryListScreen("podcast", back, ::nav) }
            composable(Routes.RADIO) { TvRadio(player) }
                            composable(Routes.DOWNLOADED) { DownloadedScreen(player, back, ::nav) }
                            composable(Routes.PLAYLIST) { e -> CollectionScreen("playlist", e.arg("id"), e.arg("name"), player, back) }
                            composable(Routes.ALBUM) { e -> CollectionScreen("album", e.arg("id"), e.arg("name"), player, back) }
                            composable(Routes.ARTIST) { e -> ArtistProfileScreen(e.arg("id"), e.arg("name"), player, back, ::nav) }
                            composable(Routes.PODCAST) { e -> EpisodesScreen(e.arg("id"), e.arg("name"), player, back) }
                            composable(Routes.CHARTS) { ChartsScreen(player, back, ::nav) }
                            composable(Routes.NOW_PLAYING) {
                                NowPlayingScreen(player = player, onBack = back, onNavigate = ::nav, onCast = { select(TvNav.Settings) })
                            }
                            composable(Routes.LYRICS) { LyricsScreen(player = player, onBack = back) }
                            composable(Routes.SETTINGS) {
                                SettingsScreen(
                                    account = vm.account,
                                    offlineMode = vm.offlineMode,
                                    onOfflineMode = vm::switchOfflineMode,
                                    onSwitchAccount = vm::switchAccount,
                                    onSwitchProfile = vm::switchProfile,
                                    onBack = back,
                                    onEqualizer = { nav(Routes.EQUALIZER) },
                                    onLogout = vm::logout,
                                )
                            }
                            composable(Routes.EQUALIZER) { EqualizerScreen(onBack = back) }
                        }
                    }
                }
                TvNavRail(selected = tab, onSelect = ::select, playingId = top.playingId)
            }

            if (showBar) {
                TvNowPlayingBarHost(
                    player = player,
                    onOpen = { nav(Routes.NOW_PLAYING) },
                    onPlayHere = { t -> scope.launch { if (!player.takeOver(t)) player.playSingle(t, ListenContext.NONE) } },
                    modifier = Modifier.align(Alignment.BottomCenter),
                )
            }

            sheet?.let { request ->
                TrackSheet(
                    request = request,
                    player = player,
                    offlineMode = vm.offlineMode,
                    onDismiss = { sheet = null },
                    onArtist = { id, name -> nav(Routes.artist(id, name)) },
                    onAlbum = { id, name -> nav(Routes.album(id, name)) },
                    onMessage = ::message,
                    scope = scope,
                )
            }
            collectionSheet?.let { request ->
                CollectionSheet(request, player, scope, onMessage = ::message, onDismiss = { collectionSheet = null })
            }
        }
    }
}

// The focus layer of the phone's buttons and rows, strong enough to follow across a room.
private val TvFocusAlpha = RippleAlpha(draggedAlpha = 0.16f, focusedAlpha = 0.40f, hoveredAlpha = 0.08f, pressedAlpha = 0.32f)

private const val FOCUS_WAIT_MS = 3_000L
private const val FOCUS_RETRY_MS = 100L
private const val FOCUS_HELD = 3

private fun NavBackStackEntry.arg(name: String) = arguments?.getString(name).orEmpty()

// A rail page's list: the page's top and bottom margins, its sections apart.
private val pageList = PaddingValues(top = TvSpace.pageV, bottom = TvSpace.pageV)

// A track's actions, as on the phone: held OK on its card or tile.
@Composable
private fun trackActions(t: Track, listen: ListenContext): () -> Unit {
    val open = LocalTrackSheet.current
    return { open(TrackSheetRequest(t, listen)) }
}

@Composable
private fun TvLoadError(onRetry: () -> Unit) {
    TvMessage(stringResource(R.string.tv_load_error)) { TvButton(stringResource(R.string.action_retry), onClick = onRetry) }
}

@Composable
private fun TvSpinner(modifier: Modifier = Modifier.fillMaxSize()) {
    Box(modifier, contentAlignment = Alignment.Center) { CircularProgressIndicator(color = DeezerPurple) }
}

/**
 * Home, as on the phone and on Windows: the greeting; Flow, Charts and Liked songs as tiles; Flow's
 * moods; then the pins, playlists, albums and the top tracks.
 */
@Composable
private fun TvHome(player: PlayerController, onNavigate: (String) -> Unit) {
    val (load, retry) = rememberLoad("home") { Engine.homeOrNull() }
    val offline = LocalOfflineMode.current
    val moods = rememberFlowMoods()
    val pinned = rememberPinned(offline)
    val releases = rememberLoad("newReleases") { Engine.newReleases() }.first.let { (it as? Load.Ready)?.value.orEmpty() }
    // The last plays on this device, as on the phone's Home (episodes play from their podcast).
    val recent = rememberLoad("homeRecent") { Engine.historyRecent(TvCount.recent).filter { it.kind != "episode" } }.first.let { (it as? Load.Ready)?.value.orEmpty() }
    var tuning by remember { mutableStateOf(false) }
    val from by rememberPlayingFrom(player)
    if (tuning) {
        val playingMood = moods.firstOrNull { from == player.flowContext(it.first) }?.first.orEmpty()
        dev.scharkenberg.purpledisc.ui.screens.FlowTuneSheet(moods, playingMood) { tuning = false }
    }
    val greeting = greeting()
    // Home opens on Flow.
    val first = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        withFrameNanos {}
        try { first.requestFocus() } catch (e: IllegalStateException) {} // not placed yet: the user moves focus
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = pageList, verticalArrangement = Arrangement.spacedBy(TvSpace.shelf)) {
        item { TvTitle(greeting, style = MaterialTheme.typography.headlineSmall) }
        item {
            Row(Modifier.fillMaxWidth().padding(horizontal = TvSpace.page), horizontalArrangement = Arrangement.spacedBy(TvSpace.gap)) {
                // Flow plays at once, endlessly; while it plays, the tile pauses it.
                val flowing = from == player.flowContext()
                TvQuickTile("Flow", if (flowing) Icons.Filled.Pause else Icons.Filled.Stream, { player.playFlow() }, Modifier.weight(1f), enabled = !offline, focusRequester = first)
                TvQuickTile(stringResource(R.string.charts_title), Icons.Filled.BarChart, { onNavigate(Routes.CHARTS) }, Modifier.weight(1f))
                TvQuickTile(stringResource(R.string.home_liked), Icons.Filled.Favorite, { onNavigate(Routes.LIKED) }, Modifier.weight(1f))
            }
        }
        if (moods.isNotEmpty()) item {
            // The moods, then the tuner that picks each Flow's genres, as on the phone.
            TvChips(stringResource(R.string.tv_flow_moods), moods + (TUNE to stringResource(R.string.flow_tune))) { (id, name) ->
                if (id == TUNE) TvChip(name, selected = false, onClick = { tuning = true }, enabled = !offline)
                else TvChip(name, selected = from == player.flowContext(id), onClick = { player.playFlow(id) }, enabled = !offline)
            }
        }
        if (pinned.isNotEmpty()) item {
            TvRow(stringResource(R.string.home_pinned), pinned) { _, p ->
                TvCard(p.title, p.subtitle, p.picture, onClick = { openPinned(p, player, onNavigate) }, round = p.type == "Artist", favorite = favoriteOf(p), menu = menuOf(p.type, p.id, p.title))
            }
        }
        if (recent.isNotEmpty()) item {
            val tracks = remember(recent) { recent.map { historyTrack(it.trackId, it.title, it.artist, it.album, it.artworkUrl, 0L, it.kind) } }
            TvRow(stringResource(R.string.section_recently_played), tracks) { i, t ->
                TvCard(t.name, t.artistLine, t.artworkUrl, onClick = { player.playQueue(tracks, i, ListenContext("history_song", "")) })
            }
        }
        // The new releases of the artists the account follows, as on the phone's Home.
        if (releases.isNotEmpty()) item {
            TvRow(stringResource(R.string.new_releases), releases) { _, a ->
                TvCard(a.name, a.artistLine, a.artworkUrl, onClick = { onNavigate(Routes.album(a.id, a.name)) }, favorite = "album" to a.id)
            }
        }
        when (load) {
            is Load.Ready -> {
                val h = load.value
                item {
                    TvRow(stringResource(R.string.section_your_playlists), h.playlists) { _, pl ->
                        val sub = if (pl.trackCount > 0) pluralStringResource(R.plurals.n_tracks, pl.trackCount, pl.trackCount) else pl.owner
                        // No heart over the covers: every playlist here is the account's.
                        TvCard(pl.name, sub, pl.artworkUrl, onClick = { onNavigate(Routes.playlist(pl.id, pl.name)) }, menu = CollectionSheetRequest("playlist", pl.id, pl.name))
                    }
                }
                item {
                    TvRow(stringResource(R.string.section_albums), h.topAlbums) { _, a ->
                        TvCard(a.name, a.artistLine, a.artworkUrl, onClick = { onNavigate(Routes.album(a.id, a.name)) }, favorite = "album" to a.id, menu = CollectionSheetRequest("album", a.id, a.name))
                    }
                }
                if (h.topTracks.isNotEmpty()) {
                    val listen = ListenContext("tops_track", "0")
                    val header = @Composable { TvSectionHeader(stringResource(R.string.section_top_tracks), stringResource(R.string.action_show_all)) { onNavigate(Routes.CHARTS) } }
                    tvGrid(h.topTracks.take(TvCount.topTracks), key = "top", header = header) { i, t ->
                        TvTrackTile(t, onClick = { player.playQueue(h.topTracks, i, listen) }, onLongClick = trackActions(t, listen))
                    }
                }
            }
            Load.Failed -> item { Box(Modifier.height(240.dp)) { TvLoadError(retry) } }
            else -> item { TvSpinner(Modifier.fillMaxWidth().height(240.dp)) }
        }
    }
}

/** A section's title with an action at its end ("Show all"). */
@Composable
private fun TvSectionHeader(title: String, action: String, onAction: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(end = TvSpace.page), verticalAlignment = Alignment.CenterVertically) {
        TvSectionTitle(title, Modifier.weight(1f))
        TvButton(action, onClick = onAction)
    }
}


@Composable
private fun TvSearch(player: PlayerController, onNavigate: (String) -> Unit) {
    var query by rememberSaveable { mutableStateOf("") }
    // The query the shown results are for; "" shows the recent searches.
    var searched by rememberSaveable { mutableStateOf("") }
    // A box stands for the field on the page and takes its focus; OK opens the field in a dialog.
    // Android TV opens its keyboard for a focused editor as its window takes the focus: a field on
    // the page would open it with the page, covering it and holding the remote's keys, while the
    // dialog's window brings it up at once.
    val fieldFocus = remember { FocusRequester() }
    var editing by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { if (searched.isEmpty()) runCatching { fieldFocus.requestFocus() } }
    fun run(q: String) {
        val text = q.trim()
        editing = false
        if (text.isEmpty()) return
        query = text
        Engine.addSearchQuery(text)
        searched = text
    }
    // Opening a result records it in the account's search history, as on the phone.
    fun opened(type: String, id: String, route: String?) {
        Engine.addSearchHistory(type, id)
        route?.let(onNavigate)
    }
    if (editing) TvSearchDialog(query, onQuery = { query = it }, onSearch = { run(query) }, onDismiss = { editing = false })

    Column(Modifier.fillMaxSize().padding(top = TvSpace.pageV), verticalArrangement = Arrangement.spacedBy(TvSpace.gap)) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = TvSpace.page),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(TvSpace.gap),
        ) {
            TvSearchBox(query, onClick = { editing = true }, modifier = Modifier.weight(1f).focusRequester(fieldFocus))
            // The remote's microphone, where the TV has a speech recognizer: what it hears is searched.
            val context = LocalContext.current
            val speech = remember { android.content.Intent(android.speech.RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
                .putExtra(android.speech.RecognizerIntent.EXTRA_LANGUAGE_MODEL, android.speech.RecognizerIntent.LANGUAGE_MODEL_FREE_FORM) }
            val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
                r.data?.getStringArrayListExtra(android.speech.RecognizerIntent.EXTRA_RESULTS)?.firstOrNull()?.let(::run)
            }
            if (remember { speech.resolveActivity(context.packageManager) != null }) {
                TvButton(stringResource(R.string.voice_search), onClick = { listen.launch(speech) }, leadingIcon = Icons.Filled.Mic)
            }
            TvButton(stringResource(R.string.search_title), onClick = { run(query) }, leadingIcon = Icons.Filled.Search, primary = true)
        }
        if (searched.isEmpty()) {
            TvRecentSearches(onQuery = ::run, onPick = { item ->
                val route = routeOf(item)
                if (route == null) run(item.title) else opened(item.type, item.id, route)
            }, onEmptied = { runCatching { fieldFocus.requestFocus() } })
            return@Column
        }
        TvResults(searched, player, ::opened, onNoFocus = { runCatching { fieldFocus.requestFocus() } })
    }
}

/** The search field at rest: the query or the hint; OK opens the field. Focus rings it in purple. */
@Composable
private fun TvSearchBox(query: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier
            .heightIn(min = 56.dp)
            .onFocusChanged { focused = it.isFocused }
            .clip(TvShape.card)
            .background(if (focused) TvPalette.Raised else Color.Transparent)
            .border(if (focused) 2.dp else 1.dp, if (focused) TvPalette.Accent else TvPalette.TextDim.copy(alpha = 0.5f), TvShape.card)
            .clickable(interactionSource = null, indication = null, onClickLabel = stringResource(R.string.search_title), onClick = onClick)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(Icons.Filled.Search, contentDescription = null, tint = if (focused) TvPalette.Text else TvPalette.TextDim)
        Text(
            query.ifEmpty { stringResource(R.string.tv_search_hint) },
            style = MaterialTheme.typography.bodyLarge,
            color = if (query.isEmpty()) TvPalette.TextDim else TvPalette.Text,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** The field with the keyboard, over the page; the keyboard's Search runs the query, BACK closes it. */
@Composable
private fun TvSearchDialog(query: String, onQuery: (String) -> Unit, onSearch: () -> Unit, onDismiss: () -> Unit) {
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }
    // At the top, where the page's field is: the keyboard takes the screen's lower half.
    androidx.compose.ui.window.Dialog(onDismissRequest = onDismiss, properties = androidx.compose.ui.window.DialogProperties(usePlatformDefaultWidth = false)) {
        Box(Modifier.fillMaxSize().padding(top = TvSpace.safeV + TvSpace.pageV), contentAlignment = Alignment.TopCenter) {
            Box(Modifier.width(TvSpace.searchDialog).clip(TvShape.panel).background(TvPalette.Surface).padding(TvSpace.gap)) {
                OutlinedTextField(
                    value = query,
                    onValueChange = onQuery,
                    singleLine = true,
                    placeholder = { Text(stringResource(R.string.tv_search_hint)) },
                    leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                    textStyle = MaterialTheme.typography.bodyLarge,
                    shape = TvShape.card,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { onSearch() }),
                    modifier = Modifier.fillMaxWidth().focusRequester(focus),
                )
            }
        }
    }
}

@Composable
private fun TvResults(searched: String, player: PlayerController, opened: (String, String, String?) -> Unit, onNoFocus: () -> Unit) {
    val (load, retry) = rememberSearch(searched)
    val (podLoad, podRetry) = rememberLoad("podcasts:$searched") { Engine.searchPodcastsOrNull(searched) }
    // Stations matching the words, as on the phone: a card plays its station, the ones found as the queue.
    val (stationLoad, _) = rememberLoad("stations:$searched") { Engine.searchStations(searched) }
    val p = when (load) {
        Load.Loading -> return TvSpinner()
        Load.Failed -> return TvLoadError { retry(); podRetry() }
        is Load.Ready -> load.value
    }
    val r = p.results
    val podcasts = (podLoad as? Load.Ready)?.value.orEmpty()
    val stations = (stationLoad as? Load.Ready)?.value.orEmpty()
    Column {
        // The results take the focus: what was focused (a recent search) is gone.
        val resultsFocus = remember { FocusRequester() }
        LaunchedEffect(p) {
            withFrameNanos {}
            // No top result and no tracks (nothing holds resultsFocus): the field keeps the focus.
            if (runCatching { resultsFocus.requestFocus() }.isFailure) onNoFocus()
        }
        if (r.isEmpty && podcasts.isEmpty() && stations.isEmpty()) {
            TvMessage(stringResource(R.string.search_no_results))
            return@Column
        }
        val listen = ListenContext("search_track", searched)
        // The phone's filters: All, then one kind of result.
        var filter by rememberSaveable(searched) { mutableIntStateOf(0) }
        fun shows(n: Int) = filter == 0 || filter == n
        fun playTrack(i: Int) {
            opened("Track", r.tracks[i].id, null)
            player.playFromSearch(r.tracks, i, listen)
        }
        LazyColumn(contentPadding = PaddingValues(bottom = TvSpace.pageV), verticalArrangement = Arrangement.spacedBy(TvSpace.shelf)) {
            item {
                TvChips(null, SEARCH_FILTERS.indices.toList()) { n ->
                    TvChip(stringResource(SEARCH_FILTERS[n]), selected = filter == n, onClick = { filter = n })
                }
            }
            // The top result is drawn as the results of its kind are: a track tile with its
            // actions, or a card with its heart.
            p.best?.takeIf { filter == 0 }?.let { best ->
                val bi = r.tracks.indexOfFirst { it.id == best.id }
                val track = r.tracks.getOrNull(bi) ?: trackOf(best)
                if (track != null) {
                    tvGrid(listOf(track), key = "best", header = { TvSectionTitle(stringResource(R.string.search_top_result)) }) { _, t ->
                        TvTrackTile(t, modifier = Modifier.focusRequester(resultsFocus), onLongClick = trackActions(t, listen), onClick = {
                            if (bi >= 0) playTrack(bi) else { opened("Track", t.id, null); player.playFromSearch(listOf(t), 0, listen) }
                        })
                    }
                } else item {
                    TvRow(stringResource(R.string.search_top_result), listOf(best)) { _, b ->
                        TvCard(b.title, b.subtitle, b.picture, modifier = Modifier.focusRequester(resultsFocus), round = b.type == "Artist", favorite = favoriteOf(b), menu = menuOf(b.type, b.id, b.title), onClick = {
                            opened(b.type, b.id, routeOf(b))
                        })
                    }
                }
            }
            if (r.tracks.isNotEmpty() && shows(1)) {
                tvGrid(r.tracks.take(TvCount.topTracks), key = "tracks", header = { TvSectionTitle(stringResource(R.string.section_tracks)) }) { i, t ->
                    val first = if ((p.best == null || filter != 0) && i == 0) Modifier.focusRequester(resultsFocus) else Modifier
                    TvTrackTile(t, onClick = { playTrack(i) }, modifier = first, onLongClick = trackActions(t, listen))
                }
            }
            if (r.albums.isNotEmpty() && shows(2)) item {
                TvRow(stringResource(R.string.section_albums), r.albums) { _, a ->
                    TvCard(a.name, a.artistLine, a.artworkUrl, onClick = { opened("Album", a.id, Routes.album(a.id, a.name)) }, favorite = "album" to a.id, menu = CollectionSheetRequest("album", a.id, a.name))
                }
            }
            if (r.artists.isNotEmpty() && shows(3)) item {
                TvRow(stringResource(R.string.section_artists), r.artists) { _, a ->
                    val fans = if (a.nbFans > 0) pluralStringResource(R.plurals.n_fans, a.nbFans, a.nbFans) else ""
                    TvCard(a.name, fans, a.artworkUrl, round = true, onClick = { opened("Artist", a.id, Routes.artist(a.id, a.name)) }, favorite = "artist" to a.id)
                }
            }
            if (r.playlists.isNotEmpty() && shows(4)) item {
                TvRow(stringResource(R.string.section_playlists), r.playlists) { _, pl ->
                    TvCard(pl.name, pl.owner, pl.artworkUrl, onClick = { opened("Playlist", pl.id, Routes.playlist(pl.id, pl.name)) }, favorite = "playlist" to pl.id, menu = CollectionSheetRequest("playlist", pl.id, pl.name))
                }
            }
            if (podcasts.isNotEmpty() && shows(5)) item {
                TvRow(stringResource(R.string.podcasts_title), podcasts) { _, pod ->
                    val sub = if (pod.episodeCount > 0) pluralStringResource(R.plurals.n_episodes, pod.episodeCount, pod.episodeCount) else ""
                    TvCard(pod.name, sub, pod.artworkUrl, onClick = { opened("Podcast", pod.id, Routes.podcast(pod.id, pod.name)) }, favorite = "podcast" to pod.id)
                }
            }
            if (stations.isNotEmpty() && filter == 0) item {
                val tracks = remember(stations) { stations.map { it.asTrack() } }
                TvRow(stringResource(R.string.radio_stations), stations) { _, s ->
                    TvCard(
                        s.name,
                        if (s.playable) s.country else stringResource(R.string.radio_unplayable),
                        s.picture,
                        onClick = { opened("Livestream", s.id, null); player.playStation(s, stations) },
                        favorite = "livestream" to s.id,
                        menu = CollectionSheetRequest("livestream", s.id, s.name, tracks, ListenContext("livestream", s.id)),
                    )
                }
            }
        }
    }
}

/** The queries searched on this device, then the account's recent picks, and Clear. */
@Composable
private fun TvRecentSearches(onQuery: (String) -> Unit, onPick: (SearchItem) -> Unit, onEmptied: () -> Unit) {
    val scope = rememberCoroutineScope()
    var cleared by remember { mutableIntStateOf(0) }
    val queries by produceState<List<String>>(emptyList(), cleared) { value = Engine.searchQueries(TV_HISTORY_SIZE) }
    val picks by produceState<List<SearchItem>>(emptyList(), cleared) { value = Engine.searchHistory(TV_HISTORY_SIZE).orEmpty() }
    if (queries.isEmpty() && picks.isEmpty()) {
        TvMessage(stringResource(R.string.search_empty_prompt))
        return
    }
    LazyColumn(contentPadding = PaddingValues(bottom = TvSpace.pageV), verticalArrangement = Arrangement.spacedBy(TvSpace.shelf)) {
        item {
            // A held OK forgets one search, as the phone's remove button does.
            val removeLabel = stringResource(R.string.search_query_remove)
            TvChips(stringResource(R.string.search_recent_queries), queries) { q ->
                TvChip(q, selected = false, onClick = { onQuery(q) }, leadingIcon = Icons.Filled.History, onLongClickLabel = removeLabel, onLongClick = {
                    scope.launch {
                        Engine.removeSearchQuery(q)
                        if (queries.size == 1 && picks.isEmpty()) onEmptied() // its chip goes: the focus to the field first
                        cleared++
                    }
                })
            }
        }
        item {
            TvRow(stringResource(R.string.search_recent_picks), picks) { _, it ->
                TvCard(it.title, it.subtitle, it.picture, round = it.type == "Artist", onClick = { onPick(it) }, favorite = favoriteOf(it), menu = menuOf(it.type, it.id, it.title))
            }
        }
        item {
            Box(Modifier.padding(horizontal = TvSpace.page)) {
                TvButton(stringResource(R.string.search_clear_recent), onClick = { scope.launch { Engine.clearSearchHistory(); onEmptied(); cleared++ } }, leadingIcon = Icons.Filled.DeleteSweep)
            }
        }
    }
}

private const val TV_HISTORY_SIZE = 12

// Search's filters, as on the phone.
private val SEARCH_FILTERS = listOf(R.string.filter_all, R.string.section_tracks, R.string.section_albums, R.string.section_artists, R.string.section_playlists, R.string.podcasts_title)

@Composable
private fun TvLibrary(player: PlayerController, onNavigate: (String) -> Unit) {
    var recap by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { recap = Engine.recapBanner() }

    // The liked songs and the playlists as the app keeps them (the phone's pages share them): a
    // visit shows them at once and reads them again only when they are stale.
    val (likedLoad, likedRetry) = rememberLoad("liked:") { Engine.favoritesOrNull() }
    val (playlistsLoad, playlistsRetry) = rememberLoad("playlists") { Engine.playlistsOrNull() }
    val playlists = (playlistsLoad as? Load.Ready)?.value.orEmpty()
    if (likedLoad is Load.Failed && playlistsLoad is Load.Failed) return TvLoadError { likedRetry(); playlistsRetry() }
    if (likedLoad is Load.Loading) return TvSpinner()
    val likedList = (likedLoad as? Load.Ready)?.value.orEmpty()
    val offline = LocalOfflineMode.current
    // The bell's count, as the phone's: the center's read, kept for the session.
    val unseen = (rememberLoad("inbox") { Engine.inbox() }.first as? Load.Ready)?.value?.unseen ?: 0
    val firstPage = remember { FocusRequester() }
    val pages = listOf(
        Triple(R.string.home_liked, Icons.Filled.Favorite, Routes.LIKED),
        Triple(R.string.playlists_title, Icons.AutoMirrored.Filled.QueueMusic, Routes.PLAYLISTS),
        Triple(R.string.section_albums, Icons.Filled.Album, Routes.ALBUMS),
        Triple(R.string.section_artists, Icons.Filled.Person, Routes.ARTISTS),
        Triple(R.string.podcasts_title, Icons.Filled.Podcasts, Routes.PODCASTS),
        Triple(R.string.radio_title, Icons.Filled.Radio, Routes.RADIO),
        Triple(R.string.library_downloaded, Icons.Filled.DownloadDone, Routes.DOWNLOADED),
        // The year's story, the year on Deezer and the months: one page, as on the phone.
        Triple(R.string.recaps_title, Icons.Filled.AutoAwesome, Routes.MONTHS),
        Triple(R.string.inbox_title, Icons.Filled.Notifications, Routes.INBOX),
        Triple(R.string.together_title, Icons.Filled.Groups, Routes.GROUPS),
        Triple(R.string.quiz_title, Icons.Filled.Quiz, Routes.web("quiz", "")),
        Triple(R.string.ai_playlist_title, Icons.Filled.AutoAwesome, Routes.web("aiplaylist", "")),
    ).filter { (_, _, route) ->
        // Offline, the pages that need Deezer stay out, as the phone leaves them out.
        !offline || route in listOf(Routes.LIKED, Routes.PLAYLISTS, Routes.ALBUMS, Routes.ARTISTS, Routes.PODCASTS, Routes.DOWNLOADED)
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = pageList, verticalArrangement = Arrangement.spacedBy(TvSpace.shelf)) {
        item { TvTitle(stringResource(R.string.tv_your_library)) }
        // My Deezer Year, while Deezer has a story and its banner was not closed this year.
        if (recap) item {
            Row(
                Modifier.padding(horizontal = TvSpace.page, vertical = TvSpace.focusRoom),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                TvButton(stringResource(R.string.recap_title), onClick = { onNavigate(Routes.RECAP) }, leadingIcon = Icons.Filled.AutoAwesome, primary = true)
                Text(stringResource(R.string.recap_banner), style = MaterialTheme.typography.bodyLarge, color = TvPalette.TextDim, modifier = Modifier.weight(1f, fill = false))
                // The focus moves to the first page before the banner goes, so something stays focused.
                TvButton("", onClick = { runCatching { firstPage.requestFocus() }; Engine.dismissRecapBanner(); recap = false }, leadingIcon = Icons.Filled.Close, contentDescription = stringResource(R.string.action_close))
            }
        }
        // My Deezer Month, while the newest month is unlocked and not opened, as on the phone.
        if (!offline) item { dev.scharkenberg.purpledisc.ui.screens.MonthBanner(onNavigate) }
        item {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(12.dp), contentPadding = PaddingValues(horizontal = TvSpace.page, vertical = TvSpace.focusRoom)) {
                itemsIndexed(pages) { i, (label, icon, route) ->
                    val text = if (route == Routes.INBOX && unseen > 0) stringResource(R.string.inbox_new, unseen) else stringResource(label)
                    TvButton(text, onClick = { onNavigate(route) }, leadingIcon = icon, focusRequester = if (i == 0) firstPage else null)
                }
            }
        }
        item {
            TvRow(stringResource(R.string.tv_your_playlists), playlists) { _, p ->
                val sub = if (p.trackCount > 0) pluralStringResource(R.plurals.n_tracks, p.trackCount, p.trackCount) else p.owner
                TvCard(p.name, sub, p.artworkUrl, onClick = { onNavigate(Routes.playlist(p.id, p.name)) }, menu = CollectionSheetRequest("playlist", p.id, p.name))
            }
        }
        if (likedList.isNotEmpty()) {
            val listen = ListenContext("profile_loved", Engine.userId())
            val header = @Composable { TvSectionHeader(stringResource(R.string.tv_liked_songs), stringResource(R.string.action_show_all)) { onNavigate(Routes.LIKED) } }
            tvGrid(likedList.take(TvCount.topTracks), key = "liked", header = header) { i, t ->
                TvTrackTile(t, onClick = { player.playQueue(likedList, i, listen) }, onLongClick = trackActions(t, listen))
            }
        }
        if (likedList.isEmpty() && playlists.isEmpty()) {
            item { TvMessage(stringResource(R.string.tv_nothing_saved), Modifier.height(200.dp)) }
        }
    }
}




/**
 * The bar under every page, as on Windows: the playing track (OK opens the player) and the
 * transport; or, while another player of the account plays, its track with Play here.
 */
@Composable
private fun TvNowPlayingBar(
    state: PlayerState,
    player: PlayerController,
    onOpen: () -> Unit,
    onPlayHere: (Track) -> Unit,
    modifier: Modifier = Modifier,
) {
    val progress by player.progress.collectAsStateWithLifecycle()
    val elsewhere = state.elsewhere?.track?.takeIf { state.showElsewhere }
    val track = elsewhere ?: state.current ?: return
    var focused by remember { mutableStateOf(false) }
    val stationSheet = LocalCollectionSheet.current
    Column(modifier.fillMaxWidth().height(TvSpace.bar).background(TvPalette.Surface)) {
        if (elsewhere == null) {
            LinearProgressIndicator(
                progress = { if (progress.durationMs > 0) (progress.positionMs.toFloat() / progress.durationMs).coerceIn(0f, 1f) else 0f },
                modifier = Modifier.fillMaxWidth().height(3.dp),
                color = DeezerPurple,
                trackColor = TvPalette.Raised,
                drawStopIndicator = {},
                gapSize = 0.dp,
            )
        } else {
            Spacer(Modifier.height(3.dp))
        }
        Row(
            Modifier.fillMaxSize().padding(start = TvSpace.safeH - 8.dp, end = TvSpace.safeH),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(TvSpace.gap),
        ) {
            Row(
                Modifier
                    .weight(1f)
                    .clip(TvShape.panel)
                    .background(if (focused) TvPalette.Highest else Color.Transparent)
                    .onFocusChanged { focused = it.isFocused }
                    // A long press on a playing station opens its own sheet: favorite, share.
                    .combinedClickable(
                        interactionSource = null, indication = null,
                        onClickLabel = stringResource(if (elsewhere == null) R.string.tv_open_player else R.string.action_play_here),
                        onLongClick = if (track.isLive && elsewhere == null) {
                            { stationSheet(CollectionSheetRequest("livestream", track.id, track.station.ifBlank { track.name }, context = ListenContext("livestream", track.id))) }
                        } else null,
                        onClick = { if (elsewhere == null) onOpen() else onPlayHere(elsewhere) },
                    )
                    .padding(8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(TvSpace.gap),
            ) {
                Artwork(track.artworkUrl, Modifier.size(TvSpace.barArt), shape = TvShape.small, shown = TvSpace.barArt)
                Column(Modifier.weight(1f)) {
                    Text(track.name, style = MaterialTheme.typography.titleMedium, color = TvPalette.Text, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    // A station: its song's artist and the station, else LIVE.
                    Text(
                        when {
                            elsewhere != null -> stringResource(R.string.playing_elsewhere)
                            track.isLive -> track.secondLine.ifBlank { liveLabel(track) }
                            else -> track.artistLine
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = TvPalette.TextDim,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                // The stream's chip, the engine's text, where every app's player has it: after the title.
                if (elsewhere == null && state.formatChip.isNotBlank()) {
                    Text(
                        state.formatChip,
                        style = MaterialTheme.typography.labelMedium,
                        color = TvPalette.TextDim,
                        modifier = Modifier.clip(TvShape.small).background(TvPalette.Raised).padding(horizontal = 8.dp, vertical = 2.dp),
                    )
                }
                // The private session's mark: nothing played is recorded.
                val private by Engine.privateSession.collectAsStateWithLifecycle()
                if (private) Icon(Icons.Filled.VisibilityOff, contentDescription = stringResource(R.string.private_mark), tint = TvPalette.TextDim)
            }
            if (elsewhere != null) {
                TvButton(stringResource(R.string.action_play_here), onClick = { onPlayHere(elsewhere) }, leadingIcon = Icons.Filled.Speaker, primary = true)
            } else {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    val favKeys by Favorites.ids.collectAsStateWithLifecycle()
                    track.heartKey?.takeIf { !track.isEpisode }?.let { key -> TvHeart(key in favKeys) { player.toggleFavorite(track) } }
                    TvButton("", onClick = player::prev, leadingIcon = Icons.Filled.SkipPrevious, contentDescription = stringResource(R.string.action_previous))
                    TvButton(
                        "",
                        onClick = player::togglePause,
                        leadingIcon = if (state.isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow,
                        primary = true,
                        contentDescription = stringResource(R.string.cd_play_pause),
                    )
                    TvButton("", onClick = player::next, leadingIcon = Icons.Filled.SkipNext, contentDescription = stringResource(R.string.action_next))
                }
            }
        }
    }
}

/** Live radio for the 10-foot view: the favorite stations, then Deezer's rows; a card plays its station. */
@Composable
private fun TvRadio(player: PlayerController) {
    val (load, retry) = rememberLoad("radio") { Engine.radioOrNull() }
    val favKeys by Favorites.ids.collectAsStateWithLifecycle()
    val stationKeys = remember(favKeys) { favKeys.filter { it.startsWith("livestream:") }.toSet() }
    val first = remember { booleanArrayOf(true) }
    LaunchedEffect(stationKeys) { if (first[0]) first[0] = false else retry() }
    val page = when (load) {
        is Load.Ready -> load.value
        is Load.Failed -> return TvLoadError(retry)
        else -> return TvSpinner()
    }
    if (page.favorites.isEmpty() && page.sections.isEmpty()) return TvMessage(stringResource(R.string.radio_empty))
    val rows = listOf(stringResource(R.string.radio_favorites) to page.favorites) + page.sections.map { it.title to it.stations }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = pageList, verticalArrangement = Arrangement.spacedBy(TvSpace.shelf)) {
        item { TvTitle(stringResource(R.string.radio_title)) }
        rows.filter { it.second.isNotEmpty() }.forEach { (title, stations) ->
            // Keyed by section and station: a first favorite or a last unfavorite moves no focus.
            item(key = "s:$title") {
                val tracks = remember(stations) { stations.map { it.asTrack() } }
                TvRow(title, stations, key = { it.id }) { _, s ->
                    TvCard(
                        s.name,
                        if (s.playable) s.country else stringResource(R.string.radio_unplayable),
                        s.picture,
                        onClick = { player.playStation(s, stations) },
                        favorite = "livestream" to s.id,
                        menu = CollectionSheetRequest("livestream", s.id, s.name, tracks, ListenContext("livestream", s.id)),
                    )
                }
            }
        }
    }
}

/**
 * The 10-foot queue editor. D-pad reorder is impractical, so each row offers move up and down,
 * remove and (premium) download as buttons; Clear queue, once confirmed, keeps the playing row. Every edit goes through the
 * engine, so the list stays in step with playback.
 */
@Composable
private fun TvQueue(player: PlayerController) {
    val state by player.state.collectAsStateWithLifecycle()
    val offlineIds by player.offlineIds.collectAsStateWithLifecycle()
    val liked by player.likedIds.collectAsStateWithLifecycle()
    val queue = state.queue
    var clearing by remember { mutableStateOf(false) }
    if (clearing) ClearQueueDialog({ player.clearQueue() }) { clearing = false }
    var naming by remember { mutableStateOf(false) }
    val queueScope = rememberCoroutineScope()
    val queueContext = LocalContext.current
    if (naming) {
        dev.scharkenberg.purpledisc.ui.components.NameDialog(stringResource(R.string.queue_save_playlist), "", onDismiss = { naming = false }) { title ->
            naming = false
            val ids = queue.map { it.track }.filterNot { it.isEpisode }.map { it.id }
            queueScope.launch {
                val ok = Engine.createPlaylistWith(title, ids) != null
                if (ok) {
                    Library.drop("playlists")
                    Library.drop("ownPlaylists")
                }
                Toast.makeText(queueContext, if (ok) queueContext.getString(R.string.queue_saved_playlist, title) else queueContext.getString(R.string.load_failed), Toast.LENGTH_SHORT).show()
            }
        }
    }

    Column(Modifier.fillMaxSize().padding(top = TvSpace.pageV), verticalArrangement = Arrangement.spacedBy(TvSpace.gap)) {
        Row(Modifier.fillMaxWidth().padding(end = TvSpace.page), verticalAlignment = Alignment.CenterVertically) {
            TvTitle(stringResource(R.string.queue_title), Modifier.weight(1f))
            if (queue.isNotEmpty()) {
                // The queue as a new playlist of the account, its episodes left out, as on the phone.
                if (queue.any { !it.track.isEpisode } && !LocalOfflineMode.current) {
                    TvButton(stringResource(R.string.queue_save_playlist), onClick = { naming = true }, leadingIcon = Icons.AutoMirrored.Filled.PlaylistAdd)
                    Spacer(Modifier.width(TvSpace.gap))
                }
                TvButton(stringResource(R.string.action_clear_queue), onClick = { clearing = true }, leadingIcon = Icons.Filled.DeleteSweep)
            }
        }
        // A button that goes with the change it makes (Up on the first row, Down on the last, Play on
        // the playing row, a removed row's Remove) hands the focus to the neighboring row's same
        // button once the rows changed: the D-pad stays in the list.
        val focusers = remember { HashMap<Pair<Long, String>, FocusRequester>() }
        fun focuser(uid: Long, which: String) = focusers.getOrPut(uid to which) { FocusRequester() }
        var focusNext by remember { mutableStateOf<Pair<Long, String>?>(null) }
        LaunchedEffect(focusNext, queue) {
            val target = focusNext ?: return@LaunchedEffect
            withFrameNanos {}
            runCatching { focusers[target]?.requestFocus() }
            focusNext = null
        }
        if (queue.isEmpty()) {
            TvMessage(stringResource(R.string.queue_empty))
        } else {
            LazyColumn(contentPadding = PaddingValues(start = TvSpace.page, end = TvSpace.page, bottom = TvSpace.pageV), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                itemsIndexed(queue, key = { _, e -> e.uid }) { i, e ->
                    val t = e.track
                    TvQueueRow(
                        track = t,
                        isCurrent = i == state.index,
                        offlineDownloaded = offlineIds.contains(t.id),
                        liked = t.id in liked,
                        onLike = { player.toggleFavorite(t) },
                        premium = player.premium,
                        canUp = i > 0,
                        canDown = i < queue.lastIndex,
                        onPlay = {
                            // The playing row gets Play back: the focus goes there.
                            queue.getOrNull(state.index)?.let { focusNext = it.uid to "play" }
                            player.jumpTo(e.uid)
                        },
                        onUp = {
                            if (i == 1) focusNext = queue[0].uid to "up" // the row it passes keeps an Up
                            player.moveInQueue(i, i - 1)
                        },
                        onDown = {
                            if (i == queue.lastIndex - 1) focusNext = queue[queue.lastIndex].uid to "down"
                            player.moveInQueue(i, i + 1)
                        },
                        onRemove = {
                            val n = if (i + 1 <= queue.lastIndex) i + 1 else i - 1
                            queue.getOrNull(n)?.let { focusNext = it.uid to if (n == state.index) "like" else "remove" }
                            player.removeFromQueue(e.uid)
                        },
                        onDownloadOffline = { player.downloadForOffline(t) },
                        focuser = { which -> focuser(e.uid, which) },
                    )
                }
            }
        }
    }
}

@Composable
private fun TvQueueRow(
    track: Track,
    isCurrent: Boolean,
    offlineDownloaded: Boolean,
    liked: Boolean,
    onLike: () -> Unit,
    premium: Boolean,
    canUp: Boolean,
    canDown: Boolean,
    onPlay: () -> Unit,
    onUp: () -> Unit,
    onDown: () -> Unit,
    onRemove: () -> Unit,
    onDownloadOffline: () -> Unit,
    focuser: (String) -> FocusRequester,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(TvShape.panel)
            .background(if (isCurrent) DeezerPurple.copy(alpha = 0.16f) else Color.Transparent)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Artwork(track.artworkUrl, Modifier.size(TvSpace.tileArt), shape = TvShape.small, shown = TvSpace.tileArt)
        Column(Modifier.weight(1f)) {
            Text(
                track.name,
                style = MaterialTheme.typography.bodyLarge,
                color = if (isCurrent) MaterialTheme.colorScheme.primary else TvPalette.Text,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(track.artistLine, style = MaterialTheme.typography.bodyMedium, color = TvPalette.TextDim, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (offlineDownloaded) {
            Icon(Icons.Filled.DownloadDone, contentDescription = stringResource(R.string.cd_downloaded), tint = DeezerPurple)
        }
        if (isCurrent) {
            Text(stringResource(R.string.cd_now_playing), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
        } else {
            TvButton("", onClick = onPlay, focusRequester = focuser("play"), leadingIcon = Icons.Filled.PlayArrow, contentDescription = stringResource(R.string.action_play))
        }
        if (!track.isEpisode) Box(Modifier.focusRequester(focuser("like"))) { TvHeart(liked, onLike) }
        // Icon buttons with their names for TalkBack.
        if (canUp) TvButton("", onClick = onUp, focusRequester = focuser("up"), leadingIcon = Icons.Filled.KeyboardArrowUp, contentDescription = stringResource(R.string.move_up, track.name))
        if (canDown) TvButton("", onClick = onDown, focusRequester = focuser("down"), leadingIcon = Icons.Filled.KeyboardArrowDown, contentDescription = stringResource(R.string.move_down, track.name))
        if (premium) {
            TvButton("", onClick = onDownloadOffline, leadingIcon = if (offlineDownloaded) Icons.Filled.DownloadDone else Icons.Filled.DownloadForOffline,
                contentDescription = stringResource(if (offlineDownloaded) R.string.cd_downloaded else R.string.offline_keep))
        }
        if (!isCurrent) TvButton("", onClick = onRemove, focusRequester = focuser("remove"), leadingIcon = Icons.Filled.Delete, contentDescription = stringResource(R.string.queue_remove))
    }
}

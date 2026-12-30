package dev.scharkenberg.purpledisc.ui.screens

import dev.scharkenberg.purpledisc.ui.components.menuOf
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.SearchItem
import dev.scharkenberg.purpledisc.ui.components.listEnd
import androidx.compose.material.icons.filled.Pause
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.draw.alpha
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.ui.components.AppChip
import dev.scharkenberg.purpledisc.ui.components.DISABLED_ALPHA
import dev.scharkenberg.purpledisc.ui.components.LocalOfflineMode
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PageSize
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.Cast
import androidx.compose.material.icons.filled.CastConnected
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Stream
import androidx.compose.material.icons.filled.Tune
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import dev.scharkenberg.purpledisc.ui.theme.Move
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import dev.scharkenberg.purpledisc.ui.components.LocalPlayingId
import dev.scharkenberg.purpledisc.ui.components.LogoMark
import dev.scharkenberg.purpledisc.ui.components.rememberDrawIn
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.HomeData
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.MediaCard
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.TrackRow
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.components.greeting
import dev.scharkenberg.purpledisc.ui.components.openPinned
import dev.scharkenberg.purpledisc.ui.components.rememberFlowMoods
import dev.scharkenberg.purpledisc.ui.components.rememberPinned
import dev.scharkenberg.purpledisc.ui.components.rememberPlayingFrom
import dev.scharkenberg.purpledisc.ui.theme.Space
import java.util.Calendar
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.scharkenberg.purpledisc.ui.components.favoriteOf
import dev.scharkenberg.purpledisc.data.Favorites
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import dev.scharkenberg.purpledisc.ui.components.historyTrack

private const val TOP_COLUMN = 4
private const val TOP_COLUMNS = 5
private const val HOME_RECENT = 12
private const val HOME_WASH = 0.12f
private const val HOME_WASH_END = 0.35f

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(player: PlayerController, connected: Boolean, onNavigate: (String) -> Unit, onCast: () -> Unit) {
    val (load, retry) = rememberLoad("home") { Engine.homeOrNull() }
    val greeting = greeting()
    // The tile and the moods follow what plays.
    val from by rememberPlayingFrom(player)
    val offline = LocalOfflineMode.current
    val moods = rememberFlowMoods()
    // What the account pinned to Home, first under Flow.
    val pinned = rememberPinned(offline)
    val releases = rememberLoad("newReleases") { Engine.newReleases() }.first.let { (it as? Load.Ready)?.value.orEmpty() }
    // The last plays on this device (episodes play from their podcast page), as on every app's Home.
    val recent = rememberLoad("homeRecent") { Engine.historyRecent(HOME_RECENT).filter { it.kind != "episode" } }.first.let { (it as? Load.Ready)?.value.orEmpty() }
    var tuning by remember { mutableStateOf(false) }
    if (tuning) {
        val playingMood = moods.firstOrNull { from == player.flowContext(it.first) }?.first.orEmpty()
        FlowTuneSheet(moods, playingMood) { tuning = false }
    }
    // The title's slide, mirrored in a right-to-left layout.
    val slideSign = if (LocalLayoutDirection.current == LayoutDirection.Rtl) -1f else 1f
    // A faint wash of the primary color at the top, behind the bar and the greeting.
    val wash = MaterialTheme.colorScheme.primary.copy(alpha = HOME_WASH)
    Scaffold(
        modifier = Modifier.background(Brush.verticalGradient(0f to wash, HOME_WASH_END to Color.Transparent)),
        containerColor = Color.Transparent,
        topBar = {
            TopAppBar(
                colors = TopAppBarDefaults.topAppBarColors(containerColor = Color.Transparent),
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        val drawIn = rememberDrawIn()
                        LogoMark(LocalPlayingId.current, Modifier.size(Size.mark), drawIn)
                        Spacer(Modifier.width(Space.s))
                        Text(
                            stringResource(R.string.app_name),
                            Modifier.graphicsLayer {
                                alpha = drawIn.value
                                translationX = (1f - drawIn.value) * Move.titleSlide.toPx() * slideSign
                            },
                        )
                    }
                },
                actions = {
                    if (!offline) InboxButton(onNavigate)
                    AppIconButton(onClick = onCast) {
                        Icon(
                            if (connected) Icons.Filled.CastConnected else Icons.Filled.Cast,
                            contentDescription = stringResource(R.string.cd_connect),
                            tint = if (connected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    AppIconButton(onClick = { onNavigate(Routes.SETTINGS) }, turn = true) {
                        Icon(Icons.Filled.Settings, contentDescription = stringResource(R.string.settings_title))
                    }
                },
            )
        },
    ) { padding ->
        LazyColumn(Modifier.fillMaxSize().padding(padding), contentPadding = listEnd()) {
            item {
                Text(greeting, style = MaterialTheme.typography.headlineMedium, modifier = Modifier.padding(horizontal = Space.l, vertical = Space.s))
            }
            item {
                Row(Modifier.fillMaxWidth().padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                    // Flow plays at once, endlessly; while it plays, the tile pauses it.
                    val flowing = from == player.flowContext()
                    val flowState = stringResource(if (flowing) R.string.cd_flow_playing else R.string.cd_flow_play)
                    QuickButton("Flow", if (flowing) Icons.Filled.Pause else Icons.Filled.Stream, Modifier.weight(1f).semantics { stateDescription = flowState }, enabled = !offline) { player.playFlow() }
                    QuickButton(stringResource(R.string.charts_title), Icons.Filled.BarChart, Modifier.weight(1f)) { onNavigate(Routes.CHARTS) }
                }
            }
            // Flow's moods and genres, each one tap as Flow; the one playing is marked. The tuner
            // at the end picks each Flow's genres.
            if (moods.isNotEmpty()) item {
                LazyRow(contentPadding = PaddingValues(horizontal = Space.l, vertical = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.s),
                    verticalAlignment = Alignment.CenterVertically) {
                    items(moods, key = { it.first }) { (id, title) ->
                        AppChip(selected = from == player.flowContext(id), onClick = { player.playFlow(id) }, label = { Text(title) }, enabled = !offline)
                    }
                    if (!offline) item(key = "tune") {
                        AppIconButton(onClick = { tuning = true }) { Icon(Icons.Filled.Tune, contentDescription = stringResource(R.string.flow_tune)) }
                    }
                }
            }
            if (!offline) item(key = "web") { WebFeatureTiles(onNavigate) }
            if (!offline) item(key = "releases") { AlbumShelf(stringResource(R.string.new_releases), releases, onNavigate) }
            if (pinned.isNotEmpty()) {
                item { SectionHeader(stringResource(R.string.home_pinned)) }
                item {
                    CardRow(pinned, { "${it.type}:${it.id}" }) { p ->
                        MediaCard(p.title, p.subtitle, p.picture, { openPinned(p, player, onNavigate) }, round = p.type == "Artist", favorite = favoriteOf(p), menu = menuOf(p.type, p.id, p.title))
                    }
                }
            }
            if (recent.isNotEmpty()) {
                item { SectionHeader(stringResource(R.string.section_recently_played)) }
                item {
                    val tracks = remember(recent) { recent.map { historyTrack(it.trackId, it.title, it.artist, it.album, it.artworkUrl, 0L, it.kind) } }
                    CardRow(tracks, { it.id }) { t ->
                        MediaCard(t.name, t.artistLine, t.artworkUrl, { player.playQueue(tracks, tracks.indexOf(t), ListenContext("history_song", "")) })
                    }
                }
            }
            when (load) {
                is Load.Ready -> sections(load.value, player, onNavigate)
                else -> item { LoadView(load, retry, Icons.Filled.Home, "", Modifier.fillParentMaxHeight(0.5f)) {} }
            }
        }
    }
}

private fun LazyListScope.sections(data: HomeData, player: PlayerController, onNavigate: (String) -> Unit) {
    val context = ListenContext("tops_track", "0")
    if (data.playlists.isNotEmpty()) {
        item { SectionHeader(stringResource(R.string.section_your_playlists)) }
        item {
            CardRow(data.playlists, { it.id }) { pl ->
                MediaCard(
                    title = pl.name,
                    subtitle = if (pl.trackCount > 0) pluralStringResource(R.plurals.n_tracks, pl.trackCount, pl.trackCount) else pl.owner,
                    artworkUrl = pl.artworkUrl,
                    onClick = { onNavigate(Routes.playlist(pl.id, pl.name)) },
                    favorite = ("playlist" to pl.id).takeUnless { Favorites.isOwn(pl.ownerId) },
                )
            }
        }
    }
    if (data.topAlbums.isNotEmpty()) {
        item { SectionHeader(stringResource(R.string.section_albums)) }
        item {
            CardRow(data.topAlbums, { it.id }) { a ->
                MediaCard(a.name, a.artistLine, a.artworkUrl, onClick = { onNavigate(Routes.album(a.id, a.name)) }, favorite = "album" to a.id, menu = CollectionSheetRequest("album", a.id, a.name))
            }
        }
    }
    if (data.topTracks.isNotEmpty()) {
        item { SectionHeader(stringResource(R.string.section_top_tracks), action = stringResource(R.string.action_show_all)) { onNavigate(Routes.CHARTS) } }
        item(key = "tops") { TrackColumns(data.topTracks, player, context) }
    }
}

// Track rows in columns of four, swiped sideways a column at a time; the next column's edge shows.
@Composable
private fun TrackColumns(tracks: List<Track>, player: PlayerController, context: ListenContext) {
    val columns = remember(tracks) { tracks.take(TOP_COLUMN * TOP_COLUMNS).chunked(TOP_COLUMN) }
    val pager = rememberPagerState { columns.size }
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        HorizontalPager(
            pager,
            pageSize = PageSize.Fixed(minOf(maxWidth - Space.xl - Space.l, Size.trackColumn)),
            contentPadding = PaddingValues(end = Space.xl + Space.l),
            verticalAlignment = Alignment.Top,
        ) { page ->
            Column {
                columns[page].forEachIndexed { i, t ->
                    TrackRow(t, player, context, onClick = { player.playQueue(tracks, page * TOP_COLUMN + i, context) })
                }
            }
        }
    }
}

// A quiet tile, its glyph in the accent.
@Composable
private fun QuickButton(label: String, icon: ImageVector, modifier: Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    val shape = MaterialTheme.shapes.large
    Row(
        modifier
            .heightIn(min = Size.quickTile)
            .alpha(if (enabled) 1f else DISABLED_ALPHA)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceContainerHigh)
            .clickable(enabled = enabled, onClick = onClick, role = Role.Button)
            .padding(horizontal = Space.l),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, modifier = Modifier.padding(end = Space.m).size(Space.xl), tint = MaterialTheme.colorScheme.primary)
        Text(label, style = MaterialTheme.typography.titleSmall)
    }
}

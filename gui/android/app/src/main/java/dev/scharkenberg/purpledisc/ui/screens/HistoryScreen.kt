package dev.scharkenberg.purpledisc.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.History
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ArtistStat
import dev.scharkenberg.purpledisc.ui.components.EmptyLine
import dev.scharkenberg.purpledisc.engine.HistoryEntry
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.AppChip
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.ListControls
import dev.scharkenberg.purpledisc.ui.components.rememberListSort
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.STATS_PERIODS
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.TrackRow
import dev.scharkenberg.purpledisc.ui.components.TrackSort
import dev.scharkenberg.purpledisc.ui.components.formatTotal
import dev.scharkenberg.purpledisc.ui.components.historyTrack
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.rememberHistory
import dev.scharkenberg.purpledisc.ui.components.rememberStats
import dev.scharkenberg.purpledisc.ui.readableWidth
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import java.text.DateFormatSymbols
import androidx.compose.runtime.produceState
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.platform.LocalContext
import androidx.compose.material.icons.filled.SaveAlt
import dev.scharkenberg.purpledisc.ui.components.shareFile
import kotlinx.coroutines.launch

/** The tracks played on this device, with a filter and a sort (the engine's), and the way to the stats. */
@Composable
fun HistoryScreen(player: PlayerController, onBack: () -> Unit, onStats: () -> Unit) {
    val load = rememberHistory()
    val context = ListenContext("history_song", "")
    var query by rememberSaveable { mutableStateOf("") }
    var sort by rememberListSort("history") // as it was left, on every host
    Scaffold(topBar = {
        PageBar(stringResource(R.string.section_recently_played), onBack) {
            AppIconButton(onClick = onStats) { Icon(Icons.Filled.BarChart, contentDescription = stringResource(R.string.stats_title)) }
        }
    }) { padding ->
        LoadView(load, {}, Icons.Filled.History, stringResource(R.string.history_empty), Modifier.padding(padding), isEmpty = { it.isEmpty() }) { recent ->
            val shown by produceState(recent, recent, query, sort) {
                value = if (query.isBlank() && sort == TrackSort.DEFAULT) recent else Engine.filterRows("history", query.trim(), sort.key, recent) { it.trackId }
            }
            LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
                item { ListControls(query, { query = it }, sort, { sort = it }) }
                if (shown.isEmpty() && query.isNotBlank()) item {
                    EmptyLine(stringResource(R.string.list_no_match_format, query.trim()), stringResource(R.string.action_clear)) { query = "" }
                }
                items(shown, key = { "h-${it.trackId}-${it.startedAt}" }) { e: HistoryEntry ->
                    val t = historyTrack(e.trackId, e.title, e.artist, e.album, e.artworkUrl, e.durationMs, e.kind)
                    TrackRow(t, player, context, onClick = { player.playSingle(t, context) })
                }
            }
        }
    }
}

/** The listening stats over a period: the time, the top tracks, artists and albums, and plays by weekday and hour. */
@Composable
fun StatsScreen(player: PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    var period by rememberSaveable { mutableStateOf(STATS_PERIODS[0].first) }
    val load = rememberStats(period)
    // The artists' pictures not looked up before arrive with a second read (the network's).
    val pictured by produceState<List<ArtistStat>?>(null, load) {
        value = null
        val s = (load as? Load.Ready)?.value ?: return@produceState
        if (s.artists.any { it.pictureUrl.isEmpty() }) value = Engine.statsArtists(period)
    }
    val context = ListenContext("history_song", "")
    val androidContext = LocalContext.current
    val scope = rememberCoroutineScope()
    Scaffold(topBar = {
        PageBar(stringResource(R.string.stats_title), onBack) {
            // The whole local history as a CSV file, to the share sheet.
            AppIconButton(onClick = {
                scope.launch {
                    val csv = Engine.historyCsv()
                    if (csv.isNotEmpty()) shareFile(androidContext, "purple-disc-history.csv", "text/csv", csv.encodeToByteArray())
                }
            }) { Icon(Icons.Filled.SaveAlt, contentDescription = stringResource(R.string.history_export)) }
        }
    }) { padding ->
        Column(Modifier.fillMaxSize().padding(padding)) {
            LazyRow(contentPadding = PaddingValues(horizontal = Space.l, vertical = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                items(STATS_PERIODS) { (key, label) -> AppChip(selected = period == key, onClick = { period = key }, label = { Text(stringResource(label)) }) }
            }
            LoadView(load, {}, Icons.Filled.BarChart, stringResource(R.string.history_empty)) { s ->
                LazyColumn(Modifier.fillMaxSize().readableWidth(), contentPadding = listEnd()) {
                    item { RecapEntry { onNavigate(Routes.RECAP) } }
                    if (s.seconds == 0L) {
                        item { EmptyLine(stringResource(R.string.stats_empty)) }
                        return@LazyColumn
                    }
                    item {
                        Column(Modifier.padding(horizontal = Space.l, vertical = Space.s)) {
                            Text(formatTotal(s.seconds), style = MaterialTheme.typography.headlineSmall)
                            Text(stringResource(R.string.stats_time), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    if (s.tracks.isNotEmpty()) item { SectionHeader(stringResource(R.string.section_top_tracks)) }
                    // Entries without an id are grouped by artist and title: two can share an empty id.
                    items(s.tracks, key = { "t-${it.trackId.ifEmpty { it.artist + "\u0000" + it.title }}" }) { st ->
                        val plays = pluralStringResource(R.plurals.n_plays, st.plays, st.plays)
                        val t = historyTrack(st.trackId, st.title, listOf(st.artist, plays).filter { it.isNotBlank() }.joinToString(" · "), st.album, st.artworkUrl, st.durationMs, "track")
                        TrackRow(t, player, context, onClick = { player.playSingle(t, context) })
                    }
                    if (s.artists.isNotEmpty()) item { SectionHeader(stringResource(R.string.history_top_artists)) }
                    items(pictured ?: s.artists, key = { "a-${it.artist}" }) { a ->
                        ListItem(
                            leadingContent = { Artwork(a.pictureUrl, Modifier.size(Size.rowArt), shape = CircleShape, shown = Size.rowArt) },
                            supportingContent = { Text(pluralStringResource(R.plurals.n_plays, a.plays, a.plays)) },
                        ) { Text(a.artist.ifBlank { stringResource(R.string.unknown_title) }) }
                    }
                    if (s.albums.isNotEmpty()) item { SectionHeader(stringResource(R.string.stats_top_albums)) }
                    items(s.albums, key = { "al-${it.album}\u0000${it.artist}" }) { al ->
                        ListItem(
                            leadingContent = { Artwork(al.artworkUrl, Modifier.size(Size.rowArt), shown = Size.rowArt) },
                            supportingContent = { Text(al.artist) },
                            modifier = if (al.albumId.isEmpty()) Modifier else Modifier.clickable { onNavigate(Routes.album(al.albumId, al.album)) },
                        ) { Text(al.album) }
                    }
                    item { SectionHeader(stringResource(R.string.stats_by_weekday)) }
                    // DateFormatSymbols, not java.time: Android 7 has no java.time. Monday first.
                    val days = DateFormatSymbols.getInstance().shortWeekdays
                    item { Bars(s.weekdays) { days[(it + 1) % 7 + 1] } }
                    item { SectionHeader(stringResource(R.string.stats_by_hour)) }
                    item { Bars(s.hours) { if (it % 6 == 0) "$it" else "" } }
                }
            }
        }
    }
}

/** One bar per count, as tall as its share of the largest, with its label under it. */
@Composable
private fun Bars(counts: List<Int>, label: (Int) -> String) {
    val most = (counts.maxOrNull() ?: 0).coerceAtLeast(1)
    Row(Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
        counts.forEachIndexed { i, n ->
            val plays = pluralStringResource(R.plurals.n_plays, n, n)
            Column(Modifier.weight(1f).semantics { contentDescription = "${label(i)} $plays" }, horizontalAlignment = Alignment.CenterHorizontally) {
                Box(Modifier.height(Size.statsBars).fillMaxWidth(), contentAlignment = Alignment.BottomCenter) {
                    Box(Modifier.fillMaxWidth().fillMaxHeight(n.toFloat() / most).background(MaterialTheme.colorScheme.primary, MaterialTheme.shapes.extraSmall))
                }
                Text(label(i), style = MaterialTheme.typography.labelSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}
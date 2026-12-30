package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.HistoryEntry
import dev.scharkenberg.purpledisc.engine.Stats
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.SearchItem
import dev.scharkenberg.purpledisc.engine.SearchResults
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.player.PlayerController
import java.util.Calendar
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

// What the phone's and the TV's Home, Search and History load and decide; each draws it its own way.

@Composable
fun greeting(): String {
    val hour = Calendar.getInstance().get(Calendar.HOUR_OF_DAY)
    return stringResource(
        when {
            hour < 12 -> R.string.greeting_morning
            hour < 17 -> R.string.greeting_afternoon
            else -> R.string.greeting_evening
        },
    )
}

/** What plays (Flow, a mood, anything else) while it plays, else null. */
@Composable
fun rememberPlayingFrom(player: PlayerController): State<ListenContext?> =
    remember(player) {
        player.state.map { if (it.state == Engine.PLAYING) player.playingFrom() else null }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(null)

/** Flow's moods as (id, title), kept for the session once read. */
@Suppress("UNCHECKED_CAST")
@Composable
fun rememberFlowMoods(): List<Pair<String, String>> {
    val moods by produceState(Library.peek("flowMoods") as List<Pair<String, String>>? ?: emptyList()) {
        if (value.isEmpty()) value = Engine.flowMoods().also { if (it.isNotEmpty()) Library.store("flowMoods", it) }
    }
    return moods
}

/** What the account pinned to Home; none offline. */
@Suppress("UNCHECKED_CAST")
@Composable
fun rememberPinned(offline: Boolean): List<SearchItem> {
    // As last read at once, then read again: Home keeps its place on the way back.
    val pinned by produceState(if (offline) emptyList() else Library.peek("pinned") as List<SearchItem>? ?: emptyList(), offline) {
        if (offline) value = emptyList()
        else Engine.pinned()?.let { value = it; Library.store("pinned", it) } // a failed read keeps what shows
    }
    return pinned
}

/** The page a search item or pin opens; a track has none. Deezer names the types "Track", "Album", ... */
fun routeOf(item: SearchItem): String? = when (item.type) {
    "Album" -> Routes.album(item.id, item.title)
    "Artist" -> Routes.artist(item.id, item.title)
    "Playlist" -> Routes.playlist(item.id, item.title)
    "Podcast" -> Routes.podcast(item.id, item.title)
    else -> null
}

/** A search item or pin that is a track, as a track; null for another kind. */
fun trackOf(item: SearchItem): Track? = if (item.type != "Track") null else
    Track(id = item.id, name = item.title, durationMs = 0L, artists = emptyList(), artistLine = item.subtitle, albumName = "", artworkUrl = item.picture, explicit = false)

/** A search item's heart: its kind ("album", ...) and id; null for a track, which has the player's. */
fun favoriteOf(item: SearchItem): Pair<String, String>? =
    item.type.lowercase().takeIf { it in setOf("album", "artist", "playlist", "podcast") }?.let { it to item.id }

/** A pin opens its page; a pinned track plays. */
fun openPinned(p: SearchItem, player: PlayerController, onNavigate: (String) -> Unit) {
    val route = routeOf(p)
    if (route != null) {
        onNavigate(route)
    } else if (p.type == "Track") {
        player.playSingle(trackOf(p)!!, ListenContext.NONE)
    }
}

class SearchPage(val results: SearchResults, val best: SearchItem?)

/** The results for [q] with Deezer's top result; the second value retries. */
@Composable
fun rememberSearch(q: String): Pair<Load<SearchPage>, () -> Unit> = rememberLoad("search:$q") {
    coroutineScope {
        val best = async { Engine.bestResult(q) }
        Engine.searchOrNull(q)?.let { SearchPage(it, best.await()) }
    }
}

/** The last 50 plays on this device. */
@Composable
fun rememberHistory(): Load<List<HistoryEntry>> {
    val load by produceState<Load<List<HistoryEntry>>>(Load.Loading) { value = Load.Ready(Engine.historyRecent(50)) }
    return load
}

/** The Stats periods, in the engine's order, with their names. */
val STATS_PERIODS = listOf("4w" to R.string.stats_period_4w, "6m" to R.string.stats_period_6m, "year" to R.string.stats_period_year, "all" to R.string.stats_period_all)

/** The listening stats over [period], read when it changes. */
@Composable
fun rememberStats(period: String): Load<Stats> {
    val load by produceState<Load<Stats>>(Load.Loading, period) { value = Load.Loading; value = Load.Ready(Engine.stats(period)) }
    return load
}

/**
 * A history row as a track of the engine's [kind] ("track", "episode", "live" a station, which
 * keeps its name). History keeps no album id or explicit flag; the engine reads the rest when it plays.
 */
fun historyTrack(id: String, title: String, artistLine: String, album: String, artwork: String, durationMs: Long, kind: String) =
    Track(
        id, title, durationMs, emptyList(), artistLine, album, artwork, false,
        isEpisode = kind == "episode", isLive = kind == "live", station = if (kind == "live") title else "",
    )

package dev.scharkenberg.purpledisc.ui.screens

import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Radio
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Station
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.MediaCard
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.readableWidth

/**
 * Live radio: the favorite stations (kept on this device) first, then Deezer's rows of stations
 * for the account's country. A station plays when tapped, its row becoming the queue.
 */
@Composable
fun RadioScreen(player: PlayerController, onBack: () -> Unit) {
    val (load, retry) = rememberLoad("radio") { Engine.radioOrNull() }
    // A favorite added or removed: the favorites row is read again.
    val favs by Favorites.ids.collectAsStateWithLifecycle()
    val stationKeys = remember(favs) { favs.filter { it.startsWith("livestream:") }.toSet() }
    val first = remember { booleanArrayOf(true) }
    LaunchedEffect(stationKeys) {
        if (first[0]) first[0] = false else retry()
    }
    Scaffold(topBar = { PageBar(stringResource(R.string.radio_title), onBack) }) { padding ->
        Column(Modifier.padding(padding)) {
            LoadView(load, retry, Icons.Filled.Radio, stringResource(R.string.radio_empty), Modifier,
                isEmpty = { it.favorites.isEmpty() && it.sections.isEmpty() }) { page ->
                val favTitle = stringResource(R.string.radio_favorites)
                LazyColumn(Modifier.fillMaxSize().readableWidth(), contentPadding = listEnd()) {
                    stationRow(favTitle, page.favorites, player)
                    page.sections.forEach { stationRow(it.title, it.stations, player) }
                }
            }
        }
    }
}

/** A titled row of station cards; a card plays its station, the row as the queue. */
fun LazyListScope.stationRow(title: String, stations: List<Station>, player: PlayerController) {
    if (stations.isEmpty()) return
    item(key = "h:$title:${stations.first().id}") { SectionHeader(title) }
    item(key = "r:$title:${stations.first().id}") {
        val rows = remember(stations) { stations.map { it.asTrack() } }
        CardRow(stations, { it.id }) { s ->
            MediaCard(
                s.name,
                if (s.playable) s.country else stringResource(R.string.radio_unplayable),
                s.picture,
                { player.playStation(s, stations) },
                favorite = "livestream" to s.id,
                menu = CollectionSheetRequest("livestream", s.id, s.name, rows, ListenContext("livestream", s.id)),
            )
        }
    }
}

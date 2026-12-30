package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.BuildConfig
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.ui.theme.Space

/** How a track list can be ordered, in the engine's order (its sort keys). */
enum class TrackSort(val label: Int, val key: String) {
    DEFAULT(R.string.sort_default, ""),
    TITLE(R.string.sort_title_az, "title"),
    ARTIST(R.string.sort_artist_az, "artist"),
    ALBUM(R.string.sort_album_az, "album"),
    ADDED(R.string.sort_added, "added"),
    LENGTH(R.string.sort_length, "length");

    companion object {
        fun of(key: String) = entries.firstOrNull { it.key == key } ?: DEFAULT
    }
}

/** A list's sort as the engine keeps it across runs (engine.ListSort), the same on every host;
 * a change is kept at once. */
@Composable
fun rememberListSort(list: String): androidx.compose.runtime.MutableState<TrackSort> {
    val state = androidx.compose.runtime.remember(list) { androidx.compose.runtime.mutableStateOf(TrackSort.of(Engine.listSort(list))) }
    return androidx.compose.runtime.remember(state, list) {
        object : androidx.compose.runtime.MutableState<TrackSort> by state {
            override var value: TrackSort
                get() = state.value
                set(v) { state.value = v; Engine.setListSort(list, v.key) }
        }
    }
}

/**
 * [all] as a list's filter and sort show them: the engine filters and sorts [list] as it last
 * fetched it (title, artist or album, ignoring case and accents); unfiltered in its own order,
 * the list as it came.
 */
@Composable
fun rememberArranged(list: String, all: List<Track>, query: String, sort: TrackSort): List<Track> {
    val shown by produceState(all, list, all, query, sort) {
        value = if (query.isBlank() && sort == TrackSort.DEFAULT) all else Engine.filterRows(list, query.trim(), sort.key, all) { it.id }
    }
    return shown
}

/**
 * A list's search field and its sort menu. On a TV the field takes D-pad focus without the
 * keyboard (focus lands on it as a page opens); the centre key starts typing.
 */
@Composable
fun ListControls(query: String, onQuery: (String) -> Unit, sort: TrackSort, onSort: (TrackSort) -> Unit, modifier: Modifier = Modifier) {
    var menu by remember { mutableStateOf(false) }
    val tv = BuildConfig.FLAVOR == "tv"
    var typing by remember { mutableStateOf(!tv) }
    var pressed by remember { mutableStateOf(false) } // the centre key went down here, not on the rail
    val keyboard = LocalSoftwareKeyboardController.current
    Row(modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.xs), verticalAlignment = Alignment.CenterVertically) {
        OutlinedTextField(
            value = query,
            onValueChange = onQuery,
            singleLine = true,
            placeholder = { Text(stringResource(R.string.list_search)) },
            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
            trailingIcon = if (query.isEmpty()) null else {
                { AppIconButton(onClick = { onQuery("") }) { Icon(Icons.Filled.Clear, contentDescription = stringResource(R.string.action_clear)) } }
            },
            shape = MaterialTheme.shapes.large,
            readOnly = !typing,
            modifier = Modifier.weight(1f)
                .onFocusChanged { if (tv && !it.isFocused) { typing = false; pressed = false } }
                .onPreviewKeyEvent { e ->
                    val centre = !typing && (e.key == Key.DirectionCenter || e.key == Key.Enter)
                    if (centre && e.type == KeyEventType.KeyDown) pressed = true
                    if (centre && e.type == KeyEventType.KeyUp && pressed) { typing = true; keyboard?.show() }
                    centre
                },
        )
        Box {
            AppIconButton(onClick = { menu = true }) {
                Icon(Icons.AutoMirrored.Filled.Sort, contentDescription = stringResource(R.string.action_sort))
            }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                TrackSort.entries.forEach { s ->
                    DropdownMenuItem(
                        text = { Text(stringResource(s.label)) },
                        onClick = { menu = false; onSort(s) },
                        trailingIcon = if (s == sort) { { Icon(Icons.Filled.Check, contentDescription = null) } } else null,
                    )
                }
            }
        }
    }
}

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
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.ui.theme.Space

/** How a track list can be ordered, as the Windows app's lists offer it. */
enum class TrackSort(val label: Int) {
    DEFAULT(R.string.sort_default),
    TITLE(R.string.sort_title_az),
    ARTIST(R.string.sort_artist_az),
    ALBUM(R.string.sort_album_az),
}

/**
 * [tracks] as a list's search and sort show them: the search matches the title, the artists
 * and the album, whatever the case; the sort keeps the list's order for equal keys.
 */
fun arrangeTracks(tracks: List<Track>, query: String, sort: TrackSort): List<Track> {
    val q = query.trim()
    val found = if (q.isEmpty()) tracks else tracks.filter { t ->
        t.name.contains(q, ignoreCase = true) || t.artistLine.contains(q, ignoreCase = true) || t.albumName.contains(q, ignoreCase = true)
    }
    val key: ((Track) -> String)? = when (sort) {
        TrackSort.DEFAULT -> null
        TrackSort.TITLE -> Track::name
        TrackSort.ARTIST -> Track::artistLine
        TrackSort.ALBUM -> Track::albumName
    }
    return if (key == null) found else found.sortedWith(compareBy(String.CASE_INSENSITIVE_ORDER, key))
}

/** A list's search field and its sort menu. */
@Composable
fun ListControls(query: String, onQuery: (String) -> Unit, sort: TrackSort, onSort: (TrackSort) -> Unit, modifier: Modifier = Modifier) {
    var menu by remember { mutableStateOf(false) }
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
            modifier = Modifier.weight(1f),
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

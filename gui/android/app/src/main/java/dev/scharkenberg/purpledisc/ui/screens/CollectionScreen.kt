package dev.scharkenberg.purpledisc.ui.screens

import dev.scharkenberg.purpledisc.ui.components.ButtonLabel
import androidx.compose.material.icons.filled.Edit
import dev.scharkenberg.purpledisc.ui.components.EmptyLine
import dev.scharkenberg.purpledisc.ui.components.PlaylistEditDialog
import androidx.compose.runtime.saveable.rememberSaveable
import dev.scharkenberg.purpledisc.ui.components.ListControls
import dev.scharkenberg.purpledisc.ui.components.rememberListSort
import dev.scharkenberg.purpledisc.ui.components.TrackSort
import dev.scharkenberg.purpledisc.ui.components.rememberArranged
import kotlinx.coroutines.CoroutineScope
import android.widget.Toast
import androidx.compose.material.icons.filled.PushPin
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.AppButton
import androidx.compose.foundation.interaction.MutableInteractionSource
import dev.scharkenberg.purpledisc.ui.components.pressScale
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.PlaylistPlay
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.foundation.focusGroup
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.ui.LocalWindowLayout
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Playlist
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.ActionSheet
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.ButtonIcon
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.LocalOfflineMode
import dev.scharkenberg.purpledisc.ui.components.MoreButton
import dev.scharkenberg.purpledisc.ui.components.SheetItem
import dev.scharkenberg.purpledisc.ui.components.TrackRow
import dev.scharkenberg.purpledisc.ui.components.formatTotal
import dev.scharkenberg.purpledisc.ui.components.idKeys
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.components.WashedBar
import dev.scharkenberg.purpledisc.ui.components.WashedHeader
import dev.scharkenberg.purpledisc.ui.components.rememberWash
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.graphics.Color
import dev.scharkenberg.purpledisc.ui.components.shareLink
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.launch
import dev.scharkenberg.purpledisc.ui.components.FavoriteHeart
import dev.scharkenberg.purpledisc.ui.components.CollectionSheet
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.KeyboardArrowDown

/** An album, a playlist, Liked songs or Flow ([kind]): a header, then the tracks. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CollectionScreen(kind: String, id: String, title: String, player: PlayerController, onBack: () -> Unit) {
    val list = rememberLazyListState()
    var wash by remember { mutableStateOf<Color?>(null) }
    Scaffold(topBar = { WashedBar(title, list, wash ?: MaterialTheme.colorScheme.surface, onBack) }) { padding ->
        CollectionContent(kind, id, title, player, Modifier.fillMaxSize().padding(padding), list) { wash = it }
    }
}

/** The page body without its bar, for the fold's book layout too. */
@Composable
fun CollectionContent(
    kind: String,
    id: String,
    title: String,
    player: PlayerController,
    modifier: Modifier = Modifier,
    list: LazyListState = rememberLazyListState(),
    onWash: (Color) -> Unit = {},
) {
    val offlineMode = LocalOfflineMode.current
    val context = when (kind) {
        "album" -> ListenContext("album_page", id)
        "playlist" -> ListenContext("playlist_page", id)
        else -> ListenContext("profile_loved", Engine.userId())
    }
    val pinnable = kind == "album" || kind == "playlist"
    val (load, retry) = rememberLoad(if (offlineMode && pinnable) "$kind:$id:offline" else "$kind:$id") {
        when {
            kind == "smart" -> Engine.offlineTracksOrNull("liked", "smart")
            offlineMode && pinnable -> Engine.offlineTracksOrNull(kind, id)
            kind == "album" -> Engine.albumTracksOrNull(id)
            kind == "playlist" -> Engine.playlistTracksOrNull(id)
            else -> Engine.favoritesOrNull()
        }
    }
    // The account's playlists tell an own playlist (rename, remove a track) and its cover.
    @Suppress("UNCHECKED_CAST")
    val meta by produceState(Library.peek("playlists") as List<Playlist>?, kind) {
        if (kind == "playlist" && value == null) value = Engine.playlistsOrNull()?.also { Library.store("playlists", it) }
    }
    val playlist = meta?.takeIf { kind == "playlist" }?.firstOrNull { it.id == id }
    val ownId = playlist?.takeIf { it.ownerId.isNotEmpty() && it.ownerId == Engine.userId() }?.id
    // The list as the engine keeps it for its filter and sort.
    val listKey = when (kind) {
        "album", "playlist" -> "$kind:$id"
        "smart" -> "offline:liked:smart"
        else -> "liked"
    }
    var query by rememberSaveable(kind, id) { mutableStateOf("") }
    var sort by rememberListSort(listKey) // as it was left, on every host
    LoadView(load, retry, Icons.AutoMirrored.Filled.QueueMusic, stringResource(R.string.tracklist_empty), modifier, isEmpty = { it.isEmpty() }) { tracks ->
        val all = tracks
        val shown = rememberArranged(listKey, all, query, sort)
        val keys = remember(shown) { idKeys(shown) { it.id } }
        // A page opened by the id alone takes the title and cover it was not given from the reply.
        val head = Engine.header(kind, id)
        val title = title.ifBlank { head?.title.orEmpty() }
        // The owner read with the tracks makes a playlist opened by id one's own too.
        val ownedId = ownId ?: id.takeIf { kind == "playlist" && head != null && head.ownerId.isNotEmpty() && head.ownerId == Engine.userId() }
        val cover = playlist?.artworkUrl ?: head?.picture?.takeIf { it.isNotEmpty() } ?: all.first().artworkUrl
        val wash = rememberWash(cover)
        SideEffect { onWash(wash) }
        val header = @Composable {
            WashedHeader(wash) {
                CollectionHeader(kind, id, title, cover, subtitle(kind, playlist?.owner ?: head?.owner.orEmpty(), all), all, player, context, own = ownedId != null)
            }
            ListControls(query, { query = it }, sort, { sort = it })
            // A filter that kept nothing: what was typed, and a way back to the whole list.
            if (shown.isEmpty() && query.isNotBlank()) EmptyLine(stringResource(R.string.list_no_match_format, query.trim()), stringResource(R.string.action_clear)) { query = "" }
        }
        // A wide window: the header holds still on the left while the tracks scroll on the right.
        Box(modifier) {
            if (LocalWindowLayout.current.twoPane) {
                // Left from any track goes to the header's controls (Play, Shuffle, ...), not past them to
                // the TV's rail, which only the header's own Left reaches.
                val headerFocus = remember { FocusRequester() }
                Row(Modifier.fillMaxSize()) {
                    Column(Modifier.weight(0.4f).fillMaxHeight().focusRequester(headerFocus).focusGroup().verticalScroll(rememberScrollState())) { header() }
                    LazyColumn(
                        Modifier.weight(0.6f).fillMaxHeight().padding(top = Space.l)
                            .focusProperties { onExit = { if (requestedFocusDirection == FocusDirection.Left) headerFocus.requestFocus() } }
                            .focusGroup(),
                        contentPadding = listEnd(),
                    ) {
                        itemsIndexed(shown, key = { i, _ -> keys[i] }) { i, t ->
                            TrackRow(t, player, context, onClick = { player.playQueue(shown, i, context) }, playlistId = ownedId)
                        }
                        if (kind == "album" && !offlineMode) item(key = "versions") { AlbumVersions(id) }
                    }
                }
            } else {
                LazyColumn(Modifier.fillMaxSize(), state = list, contentPadding = listEnd()) {
                    item { header() }
                    itemsIndexed(shown, key = { i, _ -> keys[i] }) { i, t ->
                        TrackRow(t, player, context, onClick = { player.playQueue(shown, i, context) }, playlistId = ownedId)
                    }
                    if (kind == "album" && !offlineMode) item(key = "versions") { AlbumVersions(id) }
                }
            }
        }
    }
}

@Composable
private fun subtitle(kind: String, owner: String, tracks: List<Track>): String {
    val by = when (kind) {
        "album" -> tracks.first().artistLine
        "playlist" -> owner
        else -> ""
    }
    val count = pluralStringResource(R.plurals.n_tracks, tracks.size, tracks.size)
    return listOf(by, count, formatTotal(tracks.sumOf { it.durationMs } / 1000)).filter { it.isNotBlank() }.joinToString(" · ")
}

@Composable
private fun CollectionHeader(
    kind: String,
    id: String,
    title: String,
    cover: String,
    subtitle: String,
    tracks: List<Track>,
    player: PlayerController,
    context: ListenContext,
    own: Boolean,
) {
    val offlineMode = LocalOfflineMode.current
    val scope = rememberCoroutineScope()
    val pinnable = kind == "album" || kind == "playlist"
    var more by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    var reordering by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(Space.l), horizontalAlignment = Alignment.CenterHorizontally) {
        Artwork(cover, Modifier.size(Size.cover).shadow(Size.coverShadow, MaterialTheme.shapes.large), shape = MaterialTheme.shapes.large, shown = Size.cover)
        Spacer(Modifier.height(Space.l))
        Text(title.ifBlank { stringResource(R.string.unknown_title) }, style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
        Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
        Spacer(Modifier.height(Space.l))
        // Play and Shuffle as one pair (the same height, labels on one line), then More.
        Row(Modifier.fillMaxWidth().height(androidx.compose.foundation.layout.IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(Space.s), verticalAlignment = Alignment.CenterVertically) {
            AppButton(onClick = { player.playQueue(tracks, 0, context, shuffle = false) }, modifier = Modifier.weight(1f).fillMaxHeight()) {
                ButtonIcon(Icons.Filled.PlayArrow)
                ButtonLabel(stringResource(R.string.action_play))
            }
            AppButton(tonal = true, onClick = { player.playQueue(tracks, tracks.indices.random(), context, shuffle = true) }, modifier = Modifier.weight(1f).fillMaxHeight()) {
                ButtonIcon(Icons.Filled.Shuffle)
                ButtonLabel(stringResource(R.string.btn_shuffle))
            }
            MoreButton { more = true }
        }
        // The favorite and Keep offline are in the ⋮ sheet: no row of their own under the buttons.
    }
    val ctx = LocalContext.current
    if (more) CollectionSheet(CollectionSheetRequest(kind, id, title, tracks, context), player, scope,
        onMessage = { Toast.makeText(ctx, it, Toast.LENGTH_SHORT).show() }, onDismiss = { more = false },
        onEdit = if (own && kind == "playlist") ({ editing = true }) else null,
        onReorder = if (own && kind == "playlist" && tracks.size > 1) ({ reordering = true }) else null)
    if (editing) PlaylistEditDialog(id, scope, onDismiss = { editing = false })
    if (reordering) ReorderDialog(id, tracks, scope, onDismiss = { reordering = false })
}

/** An own playlist's order: each row moves up or down, then Save sends the whole order to Deezer. */
@Composable
private fun ReorderDialog(id: String, tracks: List<Track>, scope: kotlinx.coroutines.CoroutineScope, onDismiss: () -> Unit) {
    val order = remember { androidx.compose.runtime.mutableStateListOf<Track>().apply { addAll(tracks) } }
    val ctx = LocalContext.current
    var saving by remember { mutableStateOf(false) }
    androidx.compose.material3.AlertDialog(
        onDismissRequest = { if (!saving) onDismiss() },
        title = { Text(stringResource(R.string.playlist_reorder)) },
        text = {
            androidx.compose.foundation.lazy.LazyColumn {
                items(order.size, key = { order[it].id + "#" + it }) { i ->
                    val t = order[i]
                    androidx.compose.foundation.layout.Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(t.name, Modifier.weight(1f), maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                        androidx.compose.material3.IconButton(enabled = i > 0, onClick = { order.add(i - 1, order.removeAt(i)) }) {
                            Icon(Icons.Filled.KeyboardArrowUp, contentDescription = stringResource(R.string.move_up, t.name))
                        }
                        androidx.compose.material3.IconButton(enabled = i < order.size - 1, onClick = { order.add(i + 1, order.removeAt(i)) }) {
                            Icon(Icons.Filled.KeyboardArrowDown, contentDescription = stringResource(R.string.move_down, t.name))
                        }
                    }
                }
            }
        },
        confirmButton = {
            androidx.compose.material3.TextButton(enabled = !saving, onClick = {
                saving = true
                scope.launch {
                    val ok = Engine.reorderPlaylist(id, order.map { it.id })
                    saving = false
                    if (ok) {
                        dev.scharkenberg.purpledisc.data.Library.drop("playlist:$id")
                        onDismiss()
                    } else Toast.makeText(ctx, ctx.getString(R.string.load_failed), Toast.LENGTH_SHORT).show()
                }
            }) { Text(stringResource(R.string.action_save)) }
        },
        dismissButton = { androidx.compose.material3.TextButton(enabled = !saving, onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) } },
    )
}

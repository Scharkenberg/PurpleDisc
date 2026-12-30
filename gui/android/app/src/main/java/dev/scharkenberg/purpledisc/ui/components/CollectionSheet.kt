package dev.scharkenberg.purpledisc.ui.components

import android.widget.Toast
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.automirrored.filled.PlaylistPlay
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.Quiz
import androidx.compose.material.icons.filled.Share
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.ui.theme.Space
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.player.PlayerController
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import androidx.compose.material.icons.filled.SwapVert

/**
 * An album's, playlist's or podcast's sheet ([kind] "album", "playlist", "podcast"). [tracks]:
 * its tracks when the page has them; else they are read when queued.
 */
data class CollectionSheetRequest(
    val kind: String,
    val id: String,
    val title: String,
    val tracks: List<Track>? = null,
    val context: ListenContext = ListenContext("${kind}_page", id),
)

/** The sheet of a search item or pin by its type as Deezer names it ("Album", "Playlist"), or none. */
fun menuOf(type: String, id: String, title: String): CollectionSheetRequest? = when (type) {
    "Album" -> CollectionSheetRequest("album", id, title)
    "Playlist" -> CollectionSheetRequest("playlist", id, title)
    else -> null
}

/** Opens a collection's sheet; provided by the app shell, which hosts the one sheet. */
val LocalCollectionSheet = staticCompositionLocalOf<(CollectionSheetRequest) -> Unit> { {} }

/**
 * Play next, Add to queue, Add to playlist, Share, Edit, Pin to Home and the premium download of
 * an album or playlist, the same from its card, its row and its page. [onEdit] is given for the
 * account's own playlist.
 */
@Composable
fun CollectionSheet(
    request: CollectionSheetRequest,
    player: PlayerController,
    scope: CoroutineScope,
    onMessage: (String) -> Unit,
    onDismiss: () -> Unit,
    onEdit: (() -> Unit)? = null,
    onReorder: (() -> Unit)? = null,
) {
    val (kind, id, title) = request
    val ctx = LocalContext.current
    val offlineMode = LocalOfflineMode.current
    val list = kind == "album" || kind == "playlist"
    var pickPlaylist by remember { mutableStateOf(false) }
    if (pickPlaylist) {
        PlaylistPicker({ SheetTitle(title) }, scope, onDismiss, onMessage, exclude = id) { playlistId ->
            Engine.addCollectionToPlaylist(kind, id, playlistId) >= 0
        }
        return
    }
    fun queue(next: Boolean) = scope.launch {
        // The engine queues it in one request, and plays it when nothing is queued.
        if (player.followsEngineQueue || player.queueEmpty) {
            val result = Engine.queueCollection(kind, id, next)
            when (result) {
                -1 -> onMessage(ctx.getString(R.string.load_failed))
                0 -> onMessage(ctx.getString(R.string.no_playable_tracks))
            }
            if (result != -2) return@launch
        }
        // An episode's queue, which the engine does not hold (-2: an episode plays): the tracks
        // join it here.
        val tracks = request.tracks ?: when (kind) {
            "album" -> Engine.albumTracksOrNull(id)
            "playlist" -> Engine.playlistTracksOrNull(id)
            else -> null
        }
        val playable = tracks?.filter { !it.unavailable }.orEmpty()
        when {
            tracks == null -> onMessage(ctx.getString(R.string.load_failed))
            playable.isEmpty() -> onMessage(ctx.getString(R.string.no_playable_tracks))
            next -> player.playNext(playable, request.context)
            else -> player.addToQueue(playable, request.context)
        }
    }
    ActionSheet(onDismiss) { close ->
        if (kind == "livestream") {
            // A station: play it (its row as the queue), its favorite, share.
            val rows = request.tracks.orEmpty()
            val favs by Favorites.ids.collectAsState()
            val on = "livestream:$id" in favs
            SheetItem(Icons.Filled.PlayArrow, stringResource(R.string.radio_play)) {
                close {
                    val i = rows.indexOfFirst { it.id == id }
                    if (i >= 0) player.playQueue(rows, i, request.context)
                }
            }
            if (!offlineMode) {
                SheetItem(if (on) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder, stringResource(if (on) R.string.radio_remove_fav else R.string.radio_add_fav)) {
                    close { scope.launch { Favorites.toggle("livestream", id) } }
                }
            }
            SheetItem(Icons.Filled.Share, stringResource(R.string.menu_share)) { close { shareLink(ctx, "livestream", id) } }
            return@ActionSheet
        }
        SheetItem(Icons.AutoMirrored.Filled.PlaylistPlay, stringResource(R.string.action_play_next)) { close { queue(next = true) } }
        SheetItem(Icons.AutoMirrored.Filled.QueueMusic, stringResource(R.string.action_add_to_queue)) { close { queue(next = false) } }
        if (list && !offlineMode) SheetItem(Icons.AutoMirrored.Filled.PlaylistAdd, stringResource(R.string.menu_add_to_playlist)) { pickPlaylist = true }
        SheetItem(Icons.Filled.Share, stringResource(R.string.menu_share)) { close { shareLink(ctx, kind, id) } }
        if (!list) return@ActionSheet
        if (onEdit != null && !offlineMode) SheetItem(Icons.Filled.Edit, stringResource(R.string.playlist_edit)) { close(onEdit) }
        if (onReorder != null && !offlineMode) SheetItem(Icons.Filled.SwapVert, stringResource(R.string.playlist_reorder)) { close(onReorder) }
        // The favorite (not of one's own playlist, nor of what the engine says can't be one) and
        // Keep offline, from the page's ⋮ too.
        if (onEdit == null && !offlineMode && remember(kind, id) { Engine.canFavorite(kind, id) }) {
            val favs by Favorites.ids.collectAsState()
            val fav = Favorites.key(kind, id) in favs
            SheetItem(if (fav) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder, stringResource(if (fav) R.string.menu_remove_favorite else R.string.menu_add_favorite)) {
                close { scope.launch { Favorites.toggle(kind, id) } }
            }
        }
        if (player.premium) {
            val kept by produceState<Boolean?>(null, kind, id) { value = Engine.offlineCollections()?.any { it.kind == kind && it.id == id } == true }
            kept?.takeIf { it || !offlineMode }?.let { on ->
                SheetItem(if (on) Icons.Filled.DownloadDone else Icons.Filled.DownloadForOffline, stringResource(if (on) R.string.offline_remove else R.string.offline_keep)) {
                    close { scope.launch { player.pinCollection(kind, id, title, !on) } }
                }
            }
        }
        // Deezer's music quiz on the playlist's tracks.
        if (kind == "playlist" && !offlineMode) {
            val navigate = dev.scharkenberg.purpledisc.ui.screens.LocalNavigate.current
            SheetItem(Icons.Filled.Quiz, stringResource(R.string.quiz_playlist)) { close { navigate(dev.scharkenberg.purpledisc.Routes.web("quiz", id)) } }
        }
        // Pin to Home, or unpin when it is pinned; the caller's scope outlives the sheet.
        val type = if (kind == "album") "Album" else "Playlist"
        val onHome by produceState<Boolean?>(null) { if (!offlineMode) value = Engine.pinned()?.any { it.type == type && it.id == id } }
        onHome?.let { on ->
            SheetItem(Icons.Filled.PushPin, stringResource(if (on) R.string.unpin_home else R.string.pin_home)) {
                close {
                    scope.launch {
                        when (Engine.setPinned(type, id, !on)) {
                            1 -> Unit
                            2 -> Toast.makeText(ctx, ctx.getString(R.string.pin_home_full), Toast.LENGTH_SHORT).show()
                            else -> Toast.makeText(ctx, ctx.getString(R.string.load_failed), Toast.LENGTH_SHORT).show()
                        }
                    }
                }
            }
        }
        if (player.premium && !offlineMode) {
            val label = stringResource(if (kind == "album") R.string.action_download_album else R.string.action_download_playlist)
            SheetItem(Icons.Filled.Download, label) {
                close { if (kind == "album") player.downloadAlbum(id, title) else player.downloadPlaylist(id, title) }
            }
        }
    }
}

@Composable
private fun SheetTitle(title: String) {
    Text(title, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis,
        modifier = Modifier.padding(horizontal = Space.l, vertical = Space.m))
    HorizontalDivider()
}

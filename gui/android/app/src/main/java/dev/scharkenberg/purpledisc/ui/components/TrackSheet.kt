package dev.scharkenberg.purpledisc.ui.components

import android.content.Context
import android.content.Intent
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.automirrored.filled.PlaylistPlay
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Block
import androidx.compose.material.icons.filled.Flag
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.DownloadForOffline
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.Radio
import androidx.compose.material.icons.filled.RemoveCircleOutline
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Playlist
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Image

/** What a track sheet is opened for: [playlistId] is the own playlist the row is in, [queueUid] its queue row. */
data class TrackSheetRequest(
    val track: Track,
    val context: ListenContext,
    val playlistId: String? = null,
    val queueUid: Long? = null,
)

/** Copies an item's deezer.com link and says so. */
fun copyLink(context: Context, kind: String, id: String) {
    val clip = context.getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
    clip.setPrimaryClip(android.content.ClipData.newPlainText("Deezer", Engine.itemShareURL(kind, id)))
    // Android 13 and later show their own confirmation.
    if (android.os.Build.VERSION.SDK_INT < 33) android.widget.Toast.makeText(context, Engine.text("recapLinkCopied"), android.widget.Toast.LENGTH_SHORT).show()
}

/** A track's details, as the other apps' Track page lists them. */
@Composable
fun TrackDetailsDialog(id: String, onDismiss: () -> Unit) {
    val info by androidx.compose.runtime.produceState<org.json.JSONObject?>(null, id) { value = Engine.trackInfo(id) }
    androidx.compose.material3.AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(info?.optString("title")?.ifEmpty { null } ?: stringResource(R.string.track_details)) },
        text = {
            val i = info
            if (i == null) {
                androidx.compose.material3.CircularProgressIndicator()
                return@AlertDialog
            }
            androidx.compose.foundation.layout.Column(Modifier.verticalScroll(androidx.compose.foundation.rememberScrollState())) {
                @Composable fun line(label: String, value: String) {
                    if (value.isBlank() || value == "0") return
                    Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(value, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(bottom = dev.scharkenberg.purpledisc.ui.theme.Space.s))
                }
                val artists = i.optJSONArray("artists")
                line(stringResource(R.string.td_artists), (0 until (artists?.length() ?: 0)).joinToString(", ") { artists!!.getJSONObject(it).optString("name") })
                line(stringResource(R.string.td_album), i.optJSONObject("album")?.optString("title").orEmpty())
                line(stringResource(R.string.td_released), i.optString("releaseDate"))
                line(stringResource(R.string.td_number), i.optInt("trackNumber").toString())
                val ms = i.optLong("durationMs")
                line(stringResource(R.string.td_length), if (ms > 0) "%d:%02d".format(ms / 60000, ms / 1000 % 60) else "")
                if (i.optDouble("bpm", 0.0) > 0) line("BPM", "%.0f".format(i.optDouble("bpm")))
                line("ISRC", i.optString("isrc"))
                line(stringResource(R.string.td_copyright), i.optString("copyright"))
                // The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
                for (key in listOf("loudnessLine", "volumeLine")) {
                    val text = i.optString(key)
                    if (text.isNotBlank()) Text(text, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(bottom = dev.scharkenberg.purpledisc.ui.theme.Space.s))
                }
                val credits = i.optJSONArray("contributors")
                if (credits != null && credits.length() > 0) {
                    Text(stringResource(R.string.td_credits), style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(vertical = dev.scharkenberg.purpledisc.ui.theme.Space.s))
                    for (k in 0 until credits.length()) {
                        val c = credits.getJSONObject(k)
                        val names = c.optJSONArray("names")
                        val role = when (c.optString("roleKey")) { "author" -> R.string.credit_author; "composer" -> R.string.credit_composer; else -> R.string.credit_other }
                        line(stringResource(role), (0 until (names?.length() ?: 0)).joinToString(", ") { names!!.getString(it) })
                    }
                }
            }
        },
        confirmButton = { androidx.compose.material3.TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_close)) } },
    )
}

/** Shares a deezer.com link (kind: track, live, album, playlist, artist, show, episode, livestream). */
fun shareLink(context: Context, kind: String, id: String) {
    val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, Engine.itemShareURL(kind, id))
    context.startActivity(Intent.createChooser(send, null))
}

/** One action of a sheet. */
@Composable
fun SheetItem(icon: ImageVector, label: String, onClick: () -> Unit) {
    ListItem(
        onClick = onClick,
        leadingContent = { Icon(icon, contentDescription = null) },
        colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
        modifier = Modifier.fillMaxWidth(),
    ) { Text(label) }
}

/** A sheet with [header] and its actions; each action closes it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ActionSheet(onDismiss: () -> Unit, header: @Composable () -> Unit = {}, content: @Composable (close: (() -> Unit) -> Unit) -> Unit) {
    GlassSheet(onDismiss) {
        Column(Modifier.verticalScroll(rememberScrollState()).navigationBarsPadding()) {
            header()
            content { action ->
                onDismiss()
                action()
            }
        }
    }
}

/**
 * The actions on a track, in the Windows app's order; an action a free account or offline
 * mode cannot use is left out. [onMessage] shows a result line. [scope] outlives the sheet,
 * which closes before an action's engine call returns.
 */
@Composable
fun TrackSheet(
    request: TrackSheetRequest,
    player: PlayerController,
    offlineMode: Boolean,
    onDismiss: () -> Unit,
    onArtist: (id: String, name: String) -> Unit,
    onAlbum: (id: String, name: String) -> Unit,
    onMessage: (String) -> Unit,
    scope: CoroutineScope,
) {
    val t = request.track
    val context = LocalContext.current
    val favKeys by Favorites.ids.collectAsStateWithLifecycle()
    val offlineIds by player.offlineIds.collectAsStateWithLifecycle()
    var pickPlaylist by remember { mutableStateOf(false) }
    val net = !offlineMode
    // What this row can do is the engine's: a station is no track.
    val can = remember(t.kind) { Engine.capabilities(t.kind) }
    val heard by produceState<Boolean?>(null, t.id) { if (t.isEpisode) value = Engine.bookmarks()[t.id]?.heard ?: false }
    var reporting by remember { mutableStateOf(false) }
    var details by remember { mutableStateOf(false) }
    if (pickPlaylist) {
        PlaylistPicker({ SheetHeader(t) }, scope, onDismiss = onDismiss, onMessage = onMessage) { Engine.addToPlaylist(it, t.id) }
        return
    }
    if (reporting) {
        dev.scharkenberg.purpledisc.ui.screens.ReportDialog(t.id, scope, onMessage, onDismiss)
        return
    }
    if (details) {
        TrackDetailsDialog(t.id, onDismiss)
        return
    }
    // When a liked track was liked: in the sheet, never on the row.
    val likedOn = if (request.context.type == "profile_loved" && t.addedAt > 0)
        stringResource(R.string.liked_on, java.text.DateFormat.getDateInstance(java.text.DateFormat.LONG).format(java.util.Date(t.addedAt * 1000))) else null
    ActionSheet(onDismiss, header = { SheetHeader(t, likedOn) }) { close ->
        if (request.queueUid == null && "queue" in can) {
            SheetItem(Icons.AutoMirrored.Filled.PlaylistPlay, stringResource(R.string.action_play_next)) { close { player.playNext(listOf(t), request.context) } }
            SheetItem(Icons.AutoMirrored.Filled.QueueMusic, stringResource(R.string.action_add_to_queue)) { close { player.addToQueue(listOf(t), request.context) } }
        }
        if (t.isEpisode) {
            heard?.let { h ->
                SheetItem(Icons.Filled.CheckCircle, stringResource(if (h) R.string.episode_mark_unplayed else R.string.episode_mark_played)) {
                    close { scope.launch { if (Engine.markEpisodePlayed(t.id, !h)) dev.scharkenberg.purpledisc.data.Library.drop("bookmarks") } }
                }
            }
        } else if (net) {
            // The order every app uses: queue, playlist and like, download and offline, share, open.
            if ("playlist" in can) {
                SheetItem(Icons.AutoMirrored.Filled.PlaylistAdd, stringResource(R.string.menu_add_to_playlist)) { pickPlaylist = true }
            }
            // A track's heart is its like; an item the engine refuses a like (a station) has a favorite.
            val fav = Engine.itemKey(t.kind, t.id) in favKeys
            if ("like" in can) {
                SheetItem(if (fav) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder, stringResource(if (fav) R.string.menu_unlike else R.string.menu_like)) {
                    close { player.toggleFavorite(t) }
                }
            } else {
                SheetItem(if (fav) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder, stringResource(if (fav) R.string.menu_remove_favorite else R.string.menu_add_favorite)) {
                    close { player.toggleFavorite(t) }
                }
            }
            request.playlistId?.let { pl ->
                SheetItem(Icons.Filled.RemoveCircleOutline, stringResource(R.string.menu_remove_from_playlist)) {
                    close {
                        scope.launch {
                            if (Engine.removeFromPlaylist(pl, t.id)) Library.drop("playlist:$pl") else onMessage(context.getString(R.string.load_failed))
                        }
                    }
                }
            }
        }
        request.queueUid?.let { uid -> SheetItem(Icons.Filled.Delete, stringResource(R.string.queue_remove)) { close { player.removeFromQueue(uid) } } }
        if ("download" in can && net && player.premium) {
            SheetItem(Icons.Filled.Download, stringResource(R.string.action_download)) { close { player.download(t) } }
        }
        if ("offline" in can && player.premium) {
            if (t.id in offlineIds) {
                SheetItem(Icons.Filled.DownloadDone, stringResource(R.string.offline_remove)) {
                    close {
                        scope.launch {
                            if (Engine.unpinOffline("track", t.id).isEmpty()) player.refreshOfflineIds() else onMessage(context.getString(R.string.load_failed))
                        }
                    }
                }
            } else if (net) {
                SheetItem(Icons.Filled.DownloadForOffline, stringResource(R.string.offline_keep)) { close { player.downloadForOffline(t) } }
            }
        }
        SheetItem(Icons.Filled.Share, stringResource(R.string.menu_share)) {
            close { shareLink(context, t.kind, t.id) }
        }
        if (t.kind == "track" && net) {
            SheetItem(Icons.Filled.Image, stringResource(R.string.share_card)) { close { scope.launch { shareCard(context, t) } } }
        }
        // The link itself, as the other apps copy it (the engine's words).
        SheetItem(Icons.Filled.Link, remember { Engine.text("recapCopyLink") }) {
            close { copyLink(context, t.kind, t.id) }
        }
        if (t.kind == "track" && net) {
            SheetItem(Icons.Filled.Info, stringResource(R.string.track_details)) { details = true }
            t.artists.firstOrNull()?.let { a -> SheetItem(Icons.Filled.Person, stringResource(R.string.menu_go_to_artist)) { close { onArtist(a.id, a.name) } } }
            // Not on that album's own page.
            val onAlbumPage = request.queueUid == null && request.context == ListenContext("album_page", t.albumId)
            if (t.albumId.isNotEmpty() && !onAlbumPage) {
                SheetItem(Icons.Filled.Album, stringResource(R.string.menu_go_to_album)) { close { onAlbum(t.albumId, t.albumName) } }
            }
            if ("radio" in can) {
                SheetItem(Icons.Filled.Radio, stringResource(R.string.action_start_radio)) { close { player.startTrackRadio(t) } }
            }
            SheetItem(Icons.Filled.Block, stringResource(R.string.ban_track)) {
                close {
                    scope.launch {
                        onMessage(context.getString(if (Engine.setRecommendationBan("track", t.id, true)) R.string.ban_done else R.string.load_failed))
                    }
                }
            }
            SheetItem(Icons.Filled.Flag, stringResource(R.string.report_title)) { reporting = true }
        }
    }
}

@Composable
private fun SheetHeader(t: Track, note: String? = null) {
    Row(Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s), verticalAlignment = Alignment.CenterVertically) {
        Artwork(t.artworkUrl, Modifier.size(Size.rowArt), shown = Size.rowArt)
        Spacer(Modifier.width(Space.m))
        Column(Modifier.weight(1f)) {
            MarqueeText(t.name, style = MaterialTheme.typography.titleMedium)
            MarqueeText(t.artistLine, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (note != null) Text(note, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
    HorizontalDivider()
}

/**
 * The account's playlists, and a new one, to add something to: [add] adds it to a playlist id and
 * says whether Deezer took it. [exclude]: a playlist not offered (the one being added).
 */
@Composable
fun PlaylistPicker(
    header: @Composable () -> Unit,
    scope: CoroutineScope,
    onDismiss: () -> Unit,
    onMessage: (String) -> Unit,
    exclude: String? = null,
    add: suspend (String) -> Boolean,
) {
    val context = LocalContext.current
    var naming by remember { mutableStateOf(false) }
    // The account's own: Deezer refuses adding to another's playlist.
    val (load, retry) = rememberLoad("ownPlaylists") { Engine.ownPlaylistsOrNull() }
    fun addTo(p: Playlist) = scope.launch {
        val ok = add(p.id)
        if (ok) Library.drop("playlist:${p.id}")
        onMessage(if (ok) p.name else context.getString(R.string.load_failed))
    }
    if (naming) {
        NameDialog(stringResource(R.string.dialog_new_playlist), "", onDismiss) { title ->
            scope.launch {
                val id = Engine.createPlaylist(title)
                if (id != null && add(id)) {
                    Library.drop("playlists")
                    Library.drop("ownPlaylists")
                    onMessage(title)
                } else {
                    onMessage(context.getString(R.string.load_failed))
                }
            }
        }
        return
    }
    ActionSheet(onDismiss, header = header) { close ->
        SheetItem(Icons.Filled.Add, stringResource(R.string.menu_new_playlist)) { naming = true }
        LoadView(load, retry, Icons.AutoMirrored.Filled.QueueMusic, stringResource(R.string.playlists_empty)) { list ->
            Column { list.filter { it.id != exclude }.forEach { p -> SheetItem(Icons.AutoMirrored.Filled.QueueMusic, p.name) { close { addTo(p) } } } }
        }
    }
}

/** A dialog asking for a name (a new or renamed playlist). */
@Composable
fun NameDialog(title: String, initial: String, onDismiss: () -> Unit, onDone: (String) -> Unit) {
    var name by remember { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { OutlinedTextField(name, { name = it }, label = { Text(stringResource(R.string.playlist_title_label)) }, singleLine = true) },
        confirmButton = {
            TextButton(onClick = { onDismiss(); onDone(name.trim()) }, enabled = name.isNotBlank()) {
                Text(stringResource(if (initial.isEmpty()) R.string.action_create else R.string.action_save))
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) } },
    )
}

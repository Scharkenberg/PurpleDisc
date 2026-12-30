package dev.scharkenberg.purpledisc.player

import android.content.Context
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.ui.components.historyTrack
import java.util.concurrent.ConcurrentHashMap

/**
 * What a car (Android Auto) or another media browser can browse: Flow, the liked songs, the
 * playlists and the recent plays, and search. A list's tracks are kept as they were listed, so
 * playing one plays its list from that row, with the list's listen context.
 *
 * Media ids: a list is its name ("flow", "liked", "playlists", "recent", "radio": the favorite
 * stations and the first rows of the Radio page) or "playlist:<id>"; a track or station is
 * "<list>|<row>|<id>".
 */
class AutoLibrary(private val context: Context, private val c: PlayerController) {
    // The tracks of each list as last listed, by list id.
    private val lists = ConcurrentHashMap<String, List<Track>>()
    // The searches kept in lists, oldest first: the newest SEARCHES_KEPT stay.
    private val searches = ArrayDeque<String>()

    fun root(): MediaItem = folder(ROOT, context.getString(R.string.app_name))

    /**
     * The children of [parentId]; null when it is not a list of this tree. A list is fetched for
     * its first page; later pages slice the list kept then (a new Flow each fetch would repeat
     * or skip songs).
     */
    suspend fun children(parentId: String, page: Int = 0): List<MediaItem>? = when {
        parentId == ROOT -> listOf(
            folder(FLOW, "Flow"),
            folder(LIKED, context.getString(R.string.home_liked)),
            folder(PLAYLISTS, context.getString(R.string.playlists_title)),
            folder(RECENT, context.getString(R.string.section_recently_played)),
            folder(RADIO, context.getString(R.string.radio_title)),
        )
        parentId == PLAYLISTS -> Engine.playlistsOrNull()?.map { p ->
            folder("$PLAYLIST_PREFIX${p.id}", p.name, p.owner, p.artworkUrl)
        }
        else -> (lists[parentId].takeIf { page > 0 } ?: tracksOf(parentId))?.let { tracks(parentId, it) }
    }

    /** The items of the search for [query] as last kept, null when it was not searched. */
    fun searched(query: String): List<MediaItem>? = "$SEARCH_PREFIX$query".let { id -> lists[id]?.let { tracks(id, it) } }

    /** The tracks a search for [query] finds, kept as the list "search:<query>". */
    suspend fun search(query: String): List<MediaItem> {
        val id = "$SEARCH_PREFIX$query"
        val found = Engine.searchOrNull(query)?.tracks.orEmpty()
        lists[id] = found
        synchronized(searches) {
            searches.remove(id)
            searches.addLast(id)
            while (searches.size > SEARCHES_KEPT) lists.remove(searches.removeFirst())
        }
        return tracks(id, found)
    }

    /**
     * Plays the first of [items] (a track of a list, or a voice request's query) and returns
     * the items as the session shows them; empty when there was nothing to play.
     */
    suspend fun play(items: List<MediaItem>): List<MediaItem> {
        val item = items.firstOrNull() ?: return emptyList()
        val parts = item.mediaId.split('|')
        if (parts.size == 3) {
            val list = parts[0]
            val tracks = lists[list] ?: tracksOf(list).orEmpty()
            // The row with the listed id: the list may have been fetched again since.
            val row = tracks.indexOfFirst { it.id == parts[2] }.takeIf { it >= 0 } ?: (parts[1].toIntOrNull() ?: 0)
            if (row in tracks.indices) {
                c.playQueue(tracks, row, listenOf(list))
                return listOf(trackItem(list, row, tracks[row]))
            }
        }
        // "Play <something> on Purple Disc": the request names it, the search finds it.
        val query = item.requestMetadata.searchQuery.orEmpty().trim()
        if (query.isNotEmpty()) {
            val found = search(query)
            val tracks = lists["$SEARCH_PREFIX$query"].orEmpty()
            if (tracks.isNotEmpty()) {
                c.playQueue(tracks, 0, listenOf("$SEARCH_PREFIX$query"))
                return listOf(found.first())
            }
        }
        if (item.mediaId == FLOW || query.isEmpty() && item.mediaId.isEmpty()) {
            c.playFlow()
            return listOf(folder(FLOW, "Flow"))
        }
        return emptyList()
    }

    // The tracks of a list of this tree, fetched now; null when it is none or failed.
    private suspend fun tracksOf(list: String): List<Track>? {
        val tracks = when {
            list == FLOW -> Engine.flow("").takeIf { it.isNotEmpty() }
            // Live radio: the favorite stations, then the Radio page's rows, playable ones only.
            list == RADIO -> Engine.radioOrNull()?.let { page ->
                (page.favorites + page.sections.flatMap { it.stations }).filter { it.playable }.distinctBy { it.id }.map { it.asTrack() }
            }
            list == LIKED -> Engine.favoritesOrNull()
            // A station played stays a station (it replays from the live edge).
            list == RECENT -> Engine.historyRecent(RECENT_COUNT).filter { it.kind != "episode" }.map {
                historyTrack(it.trackId, it.title, it.artist, it.album, it.artworkUrl, 0L, it.kind)
            }
            list.startsWith(PLAYLIST_PREFIX) -> Engine.playlistTracksOrNull(list.removePrefix(PLAYLIST_PREFIX))
            list.startsWith(SEARCH_PREFIX) -> lists[list]
            else -> null
        } ?: return null
        lists[list] = tracks
        return tracks
    }

    private fun listenOf(list: String): ListenContext = when {
        list == FLOW -> c.flowContext()
        list == LIKED -> ListenContext("profile_loved", Engine.userId())
        list == RECENT -> ListenContext("history_song", "")
        list == RADIO -> ListenContext("livestream", lists[RADIO]?.firstOrNull()?.id.orEmpty())
        list.startsWith(PLAYLIST_PREFIX) -> ListenContext("playlist_page", list.removePrefix(PLAYLIST_PREFIX))
        list.startsWith(SEARCH_PREFIX) -> ListenContext("search_track", list.removePrefix(SEARCH_PREFIX))
        else -> ListenContext.NONE
    }

    private fun tracks(list: String, tracks: List<Track>) = tracks.mapIndexed { i, t -> trackItem(list, i, t) }

    private fun trackItem(list: String, row: Int, t: Track): MediaItem {
        val base = mediaItemOf(t)
        return base.buildUpon()
            .setMediaId("$list|$row|${t.id}")
            .setMediaMetadata(base.mediaMetadata.buildUpon().setIsPlayable(true).setIsBrowsable(false).build())
            .build()
    }

    private fun folder(id: String, title: String, subtitle: String = "", art: String = ""): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(title)
            .setSubtitle(subtitle.ifBlank { null })
            .setIsBrowsable(true)
            .setIsPlayable(false)
            .setMediaType(if (id == ROOT) MediaMetadata.MEDIA_TYPE_FOLDER_MIXED else MediaMetadata.MEDIA_TYPE_PLAYLIST)
            .apply { if (art.isNotBlank()) setArtworkUri(android.net.Uri.parse(art)) }
            .build()
        return MediaItem.Builder().setMediaId(id).setMediaMetadata(meta).build()
    }

    companion object {
        const val ROOT = "root"
        private const val FLOW = "flow"
        private const val LIKED = "liked"
        private const val PLAYLISTS = "playlists"
        private const val RECENT = "recent"
        private const val RADIO = "radio"
        private const val PLAYLIST_PREFIX = "playlist:"
        private const val SEARCH_PREFIX = "search:"
        private const val RECENT_COUNT = 50
        private const val SEARCHES_KEPT = 8
    }
}

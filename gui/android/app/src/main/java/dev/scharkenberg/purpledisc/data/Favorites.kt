package dev.scharkenberg.purpledisc.data

import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Track
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * The engine's favorites set as the screens see it: "track:<id>", "album:<id>", "artist:<id>",
 * "playlist:<id>", "podcast:<id>" (and "own:<id>" for the account's own playlists), with the
 * toggles under way laid over it. [follow] reads it again when its version moved (the player's
 * poll). A toggle shows at once and is put back, with a failure event, when Deezer refuses it.
 * Used from the main thread.
 */
object Favorites {
    private var read: Set<String> = emptySet()
    private val toggling = HashMap<String, Boolean>()
    private var version = -1L

    private val _ids = MutableStateFlow<Set<String>>(emptySet())
    val ids: StateFlow<Set<String>> = _ids.asStateFlow()

    /** The liked tracks' ids alone. */
    private val _liked = MutableStateFlow<Set<String>>(emptySet())
    val liked: StateFlow<Set<String>> = _liked.asStateFlow()

    private val _failures = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val failures: SharedFlow<Unit> = _failures.asSharedFlow()

    fun key(kind: String, id: String) = "$kind:$id"

    /** The account's own playlists have no heart. */
    fun isOwn(ownerId: String) = ownerId.isNotEmpty() && ownerId == Engine.userId()

    private fun publish() {
        val all = read.toMutableSet()
        for ((k, on) in toggling) if (on) all.add(k) else all.remove(k)
        _ids.value = all
        _liked.value = all.mapNotNullTo(HashSet()) { it.removePrefix("track:").takeIf { s -> s.length < it.length } }
    }

    // A toggle changes the shown sets by its one key, not by rebuilding them from every key.
    private fun show(k: String, on: Boolean) {
        _ids.value = if (on) _ids.value + k else _ids.value - k
        if (k.startsWith("track:")) {
            val id = k.removePrefix("track:")
            _liked.value = if (on) _liked.value + id else _liked.value - id
        }
    }

    /** Reads the engine's set when its version moved. */
    suspend fun follow() {
        val v = Engine.favoritesVersion()
        if (v == version) return
        version = v
        val keys = Engine.favoriteKeys()
        if (v != version) return
        read = keys.orEmpty()
        publish()
    }

    /** Toggles the item an engine key (Engine.itemKey, "kind:id") names. */
    suspend fun toggleKey(key: String) = toggle(key.substringBefore(':'), key.substringAfter(':'))

    /** Likes or unlikes a track, or adds or removes an album, artist, playlist or podcast. */
    suspend fun toggle(kind: String, id: String) {
        val k = key(kind, id)
        val on = k !in _ids.value
        toggling[k] = on
        show(k, on)
        val ok = if (kind == "track") {
            if (on) Engine.addFavorite(id) else Engine.removeFavorite(id)
        } else {
            Engine.setFavorite(kind, id, on)
        }
        toggling.remove(k)
        if (ok) {
            read = if (on) read + k else read - k
            // The library's kept list of this kind: an unliked track leaves it at once; otherwise it
            // stays shown and is read again behind (no spinner, no list fetched before it shows).
            if (kind == "track" && !on) Library.edit<Track>("liked:") { l -> l.filter { it.id != id } }
            else Library.stale(if (kind == "track") "liked:" else if (kind == "playlist") "playlists" else "library:$kind")
        } else {
            show(k, !on)
            _failures.tryEmit(Unit)
        }
    }
}

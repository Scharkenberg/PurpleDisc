package dev.scharkenberg.purpledisc.data

import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.setValue

/**
 * The replies the screens loaded, by key ("album:<id>", "playlist:<id>", "lyrics:<id>", ...):
 * a screen opened again paints at once, and loads again behind when the reply is older than
 * [MAX_AGE_MS]. The most recently used [COLLECTIONS] replies are kept, and lyrics apart.
 * Used from the main thread only.
 */
object Library {
    private const val MAX_AGE_MS = 5 * 60_000L
    private const val COLLECTIONS = 20
    private const val LYRICS = 20

    private class Entry(val value: Any, val at: Long)

    private fun lru(max: Int) = object : LinkedHashMap<String, Entry>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, Entry>) = size > max
    }

    private val collections = lru(COLLECTIONS)
    private val lyrics = lru(LYRICS)

    private fun map(key: String) = if (key.startsWith("lyrics:")) lyrics else collections

    /**
     * Counts the drops of each key, and every forgetting of all of them: a screen showing a kept
     * reply reads it again after its own key's drop (a like no longer restarts every load).
     */
    private val keyDrops = mutableStateMapOf<String, Int>()
    var cleared by mutableIntStateOf(0)
        private set

    fun dropsOf(key: String): Int = keyDrops[key] ?: 0

    private fun dropped(key: String) {
        keyDrops[key] = dropsOf(key) + 1
    }

    fun peek(key: String): Any? = map(key)[key]?.value

    fun isFresh(key: String): Boolean = map(key)[key]?.let { SystemClock.elapsedRealtime() - it.at < MAX_AGE_MS } ?: false

    fun store(key: String, value: Any) {
        map(key)[key] = Entry(value, SystemClock.elapsedRealtime())
    }

    /** Edits a kept list in place (an unlike takes its row out), keeping its age; nothing kept, nothing done. */
    fun <T> edit(key: String, change: (List<T>) -> List<T>) {
        val e = map(key)[key] ?: return
        @Suppress("UNCHECKED_CAST")
        val list = e.value as? List<T> ?: return
        map(key)[key] = Entry(change(list), e.at)
        dropped(key)
    }

    /** Marks a kept reply an edit changed (a like): it still shows, and is read again behind it. */
    fun stale(key: String) {
        map(key)[key]?.let { map(key)[key] = Entry(it.value, 0L) }
        dropped(key)
    }

    private var owner = ""

    /** Keeps the replies for [userId]'s account: another account's are forgotten first. */
    fun forAccount(userId: String) {
        if (userId != owner) clear()
        owner = userId
    }

    /** Forgets every reply (sign-out, an ended session): the next account sees only its own. */
    fun clear() {
        collections.clear()
        lyrics.clear()
        owner = ""
        cleared++
    }

    /** Forgets a reply an edit made wrong (a renamed or changed playlist). */
    fun drop(key: String) {
        map(key).remove(key)
        dropped(key)
    }
}

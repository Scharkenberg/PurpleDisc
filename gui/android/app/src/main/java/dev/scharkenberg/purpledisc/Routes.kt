package dev.scharkenberg.purpledisc

import android.net.Uri

/** Navigation routes. Display names are URL-encoded into path arguments. */
object Routes {
    const val HOME = "home"
    const val SEARCH = "search"
    const val LIBRARY = "library"
    const val LIKED = "liked"
    const val PLAYLISTS = "playlists"
    const val ALBUMS = "albums"
    const val ARTISTS = "artists"
    const val PODCASTS = "podcasts"
    const val RADIO = "radio"
    const val DOWNLOADED = "downloaded"
    const val HISTORY = "history"
    const val STATS = "stats"
    // Smart downloads' newest liked tracks kept offline.
    const val SMART = "smart"
    const val CHARTS = "charts"
    const val NOW_PLAYING = "now_playing"
    const val LYRICS = "lyrics"
    const val QUEUE = "queue"
    const val SETTINGS = "settings"
    const val EQUALIZER = "equalizer"
    // Deezer's web pages: the music quizzes ("quiz", a playlist id or none) and the AI playlist
    // ("aiplaylist").
    const val WEB = "web/{kind}/{id}"
    // My Deezer Year's deck and a month of My Deezer Month, drawn natively.
    const val RECAP = "recap_year"
    const val MONTH = "recap_month/{year}/{month}"
    fun month(year: Int, month: Int) = "recap_month/$year/$month"
    // One of Deezer's channels, its page ("channels/mydeezeryear") as a query argument.
    const val CHANNEL = "channel?page={page}"
    fun channel(page: String) = "channel?page=" + android.net.Uri.encode(page)
    const val MONTHS = "months"
    const val INBOX = "inbox"
    // Music Together's groups.
    const val GROUPS = "groups"

    const val PLAYLIST = "playlist/{id}/{name}"
    const val ALBUM = "album/{id}/{name}"
    const val ARTIST = "artist/{id}/{name}"
    const val PODCAST = "podcast/{id}/{name}"

    /** The tabs of the navigation bar. */
    val TABS = listOf(HOME, SEARCH, LIBRARY)

    /** Full-screen pages: no mini player, no navigation bar. */
    val FULL = setOf(NOW_PLAYING, LYRICS, QUEUE, WEB, RECAP)

    private fun enc(s: String) = Uri.encode(s.ifBlank { " " })

    fun playlist(id: String, name: String) = "playlist/$id/${enc(name)}"
    fun album(id: String, name: String) = "album/$id/${enc(name)}"
    fun artist(id: String, name: String) = "artist/$id/${enc(name)}"
    fun podcast(id: String, name: String) = "podcast/$id/${enc(name)}"
    fun web(kind: String, id: String) = "web/$kind/${enc(id)}"
}

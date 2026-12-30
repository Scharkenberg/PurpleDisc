package dev.scharkenberg.purpledisc.tv

import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.media.tv.TvContract
import android.net.Uri
import android.os.Build
import androidx.annotation.RequiresApi
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.player.Resumption
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Purple Disc's row on the Android TV home screen: Flow, the account's playlists and the
 * tracks played last, each playing at once from there. It is written again when the app
 * starts and when it goes to the background; nothing runs in between.
 */
object TvChannel {
    private const val PREFS = "tv_channel"
    private const val PLAYLISTS = 4
    private const val RECENT = 6
    private const val SCHEME = "purpledisc"

    /** Writes the row again (Android 8 and later). */
    fun refresh(context: Context) {
        if (Build.VERSION.SDK_INT < 26 || Engine.userId().isEmpty()) return
        val app = context.applicationContext as PurpleDiscApplication
        app.appScope.launch {
            val playlists = Engine.playlistsOrNull().orEmpty().take(PLAYLISTS)
            val recent = Engine.historyRecent(RECENT).filter { it.kind != "episode" }
            val programs = buildList {
                add(Program("flow", "", "Flow", null, TvContract.PreviewPrograms.TYPE_PLAYLIST))
                playlists.forEach { add(Program("playlist", it.id, it.name, it.artworkUrl, TvContract.PreviewPrograms.TYPE_PLAYLIST)) }
                recent.forEach { add(Program("track", it.trackId, it.title, it.artworkUrl, TvContract.PreviewPrograms.TYPE_TRACK, it.artist)) }
            }
            withContext(Dispatchers.IO) { runCatching { write(app, programs) } }
        }
    }

    private class Program(val kind: String, val id: String, val title: String, val art: String?, val type: Int, val line: String? = null)

    @RequiresApi(26)
    private fun write(context: Context, programs: List<Program>) {
        val resolver = context.contentResolver
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        var channel = prefs.getLong("id", -1L)
        // The same row again is not written: the launcher would fetch every poster anew.
        val sig = programs.joinToString("\n") { "${it.kind}|${it.id}|${it.title}|${it.art}|${it.line}" }.hashCode()
        val exists = channel >= 0 && resolver.query(TvContract.buildChannelUri(channel), null, null, null, null)?.use { it.count } == 1
        if (exists && prefs.getInt("sig", 0) == sig) return
        if (!exists) {
            val values = ContentValues().apply {
                put(TvContract.Channels.COLUMN_TYPE, TvContract.Channels.TYPE_PREVIEW)
                put(TvContract.Channels.COLUMN_DISPLAY_NAME, context.getString(R.string.app_name))
                put(TvContract.Channels.COLUMN_APP_LINK_INTENT_URI, context.packageManager.getLeanbackLaunchIntentForPackage(context.packageName)?.toUri(Intent.URI_INTENT_SCHEME))
            }
            channel = resolver.insert(TvContract.Channels.CONTENT_URI, values)?.let(ContentUris::parseId) ?: return
            prefs.edit().putLong("id", channel).apply()
            TvContract.requestChannelBrowsable(context, channel)
        }
        // The row's programs, all replaced.
        resolver.delete(TvContract.PreviewPrograms.CONTENT_URI, "${TvContract.PreviewPrograms.COLUMN_CHANNEL_ID}=?", arrayOf(channel.toString()))
        programs.forEachIndexed { i, p ->
            val values = ContentValues().apply {
                put(TvContract.PreviewPrograms.COLUMN_CHANNEL_ID, channel)
                put(TvContract.PreviewPrograms.COLUMN_TYPE, p.type)
                put(TvContract.PreviewPrograms.COLUMN_TITLE, p.title)
                p.line?.let { put(TvContract.PreviewPrograms.COLUMN_SHORT_DESCRIPTION, it) }
                put(TvContract.PreviewPrograms.COLUMN_POSTER_ART_ASPECT_RATIO, TvContract.PreviewPrograms.ASPECT_RATIO_1_1)
                p.art?.takeIf { it.startsWith("http") }?.let { put(TvContract.PreviewPrograms.COLUMN_POSTER_ART_URI, it) }
                put(TvContract.PreviewPrograms.COLUMN_INTENT_URI, link(p.kind, p.id).toString())
                put(TvContract.PreviewPrograms.COLUMN_WEIGHT, programs.size - i)
            }
            resolver.insert(TvContract.PreviewPrograms.CONTENT_URI, values)
        }
        prefs.edit().putInt("sig", sig).apply()
    }

    private fun link(kind: String, id: String): Uri = Uri.Builder().scheme(SCHEME).authority("play").appendQueryParameter("kind", kind).appendQueryParameter("id", id).build()

    /** Plays what a program of the row links to; true when [intent] is such a link. */
    fun handle(context: Context, intent: Intent?): Boolean {
        val uri = intent?.data ?: return false
        if (uri.scheme != SCHEME || uri.host != "play") return false
        val kind = uri.getQueryParameter("kind").orEmpty()
        val id = uri.getQueryParameter("id").orEmpty()
        val app = context.applicationContext as PurpleDiscApplication
        app.appScope.launch {
            if (!Resumption.signIn(app, app.player)) return@launch
            if (kind == "flow") app.player.playFlow() else Engine.playItem(kind, id, 0)
        }
        return true
    }
}

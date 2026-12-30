package dev.scharkenberg.purpledisc.player

import android.app.ActivityManager
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Build
import android.os.Bundle
import android.util.SizeF
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.heartKey
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File

/**
 * The home-screen widget, one provider for every size (WidgetViews). It runs in a process of
 * its own (":widget", AndroidManifest), whose application does nothing (PurpleDiscApplication):
 * the system's own draws (placed, resized, a reboot, the launcher started again, day or night)
 * read the kept file (WidgetStore) and load no engine and no player. The playback service, in
 * the app's process, draws it when the track, playing or paused, the heart or a mode changes;
 * nothing else does: no update period, no alarm, no job, no service of its own. Its buttons go
 * to WidgetTaps, in the app's process.
 */
class PlayerWidget : AppWidgetProvider() {

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) = redraw(context)

    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) = redraw(context)

    override fun onDeleted(context: Context, ids: IntArray) = WidgetStyles.remove(context, ids)

    // From the kept file; when the app's process runs (it may be playing), it draws what plays
    // now over it (WidgetTaps.REDRAW). A process that is not running plays nothing.
    private fun redraw(context: Context) {
        drawKept(context)
        if (appRunning(context)) {
            context.sendBroadcast(Intent(context, WidgetTaps::class.java).setAction(WidgetTaps.REDRAW))
        }
    }

    // Whether the app's own process is alive (a process lists only its own app's processes).
    private fun appRunning(context: Context): Boolean =
        context.getSystemService(ActivityManager::class.java)?.runningAppProcesses.orEmpty().any { it.processName == context.packageName }

    companion object {
        // The cover's edge is the largest placed widget's need, between these (px).
        private const val COVER_MIN_PX = 96
        private const val COVER_MAX_PX = 512

        private val lock = Mutex()
        // The last state drawn, and the cover drawn with it (kept for redraws of the same track).
        @Volatile private var drawn: WidgetShown? = null
        @Volatile private var drawnCover: Bitmap? = null

        private fun ids(context: Context): IntArray =
            AppWidgetManager.getInstance(context).getAppWidgetIds(ComponentName(context, PlayerWidget::class.java))

        /**
         * Draws [state] with the heart from [favorites] on every widget placed. A new track sends
         * the whole widget with its cover, decoded once at the size the largest widget needs;
         * play/pause, the heart and the modes go as a partial update without the cover. [force]
         * draws it whole even when nothing changed (a widget just placed). Nothing is read,
         * decoded or written while no widget is placed.
         */
        suspend fun update(context: Context, state: PlayerState, favorites: Set<String>, force: Boolean = false) = lock.withLock {
            val ids = ids(context)
            if (ids.isEmpty()) return@withLock
            val t = state.current
            val before = drawn ?: withContext(Dispatchers.IO) { WidgetStore.read(context) }
            val signedIn = Engine.userId().isNotEmpty() || withContext(Dispatchers.IO) { Prefs.hasArl(context) }
            val liked = t?.takeUnless { it.isEpisode }?.heartKey?.let { it in favorites }
            // Stopped with nothing loaded: the last track stays, paused.
            if (t == null) {
                val kept = (before ?: WidgetShown(signedIn)).copy(signedIn = signedIn, playing = false)
                if (force || kept != before) draw(context, ids, kept, before, force)
                return@withLock
            }
            val key = t.artworkUrl.ifBlank { "track:${t.id}" }
            val isTrack = !t.isEpisode && !t.isLive
            val same = before != null && before.coverKey == key && before.title == t.name && before.artist == t.artistLine
            if (same) {
                val now = before.copy(
                    signedIn = signedIn, playing = state.isPlaying, liked = liked,
                    shuffle = state.shuffle, repeat = state.repeatMode, canBan = isTrack, canRadio = isTrack,
                )
                if (force || now != before) draw(context, ids, now, before, force)
                return@withLock
            }
            val edge = coverEdge(context, ids)
            val bytes = t.artworkUrl.takeIf { it.isNotBlank() }?.let { Engine.fetch(it) }
            val cover = bytes?.let { withContext(Dispatchers.Default) { decode(it, edge) } }
            val (washDark, washLight) = if (cover == null) 0 to 0 else WidgetColors.surface(context).let { s -> WidgetColors.text(context).let { x -> wash(t.artworkUrl, s.dark, x.dark) to wash(t.artworkUrl, s.light, x.light) } }
            val shown = WidgetShown(
                signedIn, t.name, t.artistLine, key, washDark, washLight, state.isPlaying, liked,
                state.shuffle, state.repeatMode, isTrack, isTrack,
            )
            withContext(Dispatchers.IO) {
                WidgetStore.writeCover(context, cover)
                WidgetStore.write(context, shown)
            }
            send(context, ids, shown, cover)
        }

        /** Signed out: the kept track goes with the account; the widget asks for a sign-in. */
        fun signedOut(context: Context) {
            WidgetStore.clear(context)
            drawn = null
            drawnCover = null
            drawKept(context)
        }

        // The same track. Play/pause, the heart and the modes change glyphs only: they go as a
        // partial update (WidgetViews.partial: no text, no cover, a few hundred bytes), which the
        // system merges into the widget it keeps for each size. Anything else, or [force], sends
        // it whole with the cover already decoded. The file is written when what it keeps
        // changes, not on play/pause: a process just started plays nothing, so the file's
        // "playing" is never read.
        private suspend fun draw(context: Context, ids: IntArray, now: WidgetShown, before: WidgetShown?, force: Boolean) {
            val glyphsOnly = !force && before != null &&
                now.copy(playing = before.playing, liked = before.liked, shuffle = before.shuffle, repeat = before.repeat) == before &&
                (now.liked == null) == (before.liked == null)
            if (before == null || now.copy(playing = before.playing) != before) {
                withContext(Dispatchers.IO) { WidgetStore.write(context, now) }
            }
            if (glyphsOnly) {
                drawn = now
                AppWidgetManager.getInstance(context).partiallyUpdateAppWidget(ids, WidgetViews.partial(context, now, night(context)))
            } else {
                send(context, ids, now, drawnCover ?: withContext(Dispatchers.IO) { WidgetStore.cover(context) })
            }
        }

        // Each widget gets the layouts for the sizes its own launcher reported.
        private fun send(context: Context, ids: IntArray, shown: WidgetShown, cover: Bitmap?) {
            drawn = shown
            drawnCover = cover
            val m = AppWidgetManager.getInstance(context)
            val night = night(context)
            for (id in ids) m.updateAppWidget(id, WidgetViews.full(context, shown, cover, night, sizes(m.getAppWidgetOptions(id)), WidgetStyles.get(context, id)))
        }

        /** What a widget shows now and its cover, for the settings page's preview. */
        internal fun current(context: Context): Pair<WidgetShown, Bitmap?> {
            val shown = drawn ?: WidgetStore.read(context) ?: WidgetShown(Prefs.hasArl(context))
            return shown to (drawnCover ?: WidgetStore.cover(context))
        }

        /** The size (dp) widget [id] is shown at upright, for the settings page's preview. */
        internal fun portraitSize(context: Context, id: Int): SizeF =
            sizes(AppWidgetManager.getInstance(context).getAppWidgetOptions(id)).firstOrNull { it.width > 0f && it.height > 0f } ?: SizeF(250f, 72f)

        /** Draws widget [id] again in its style (the settings page changed it). */
        internal fun restyle(context: Context, id: Int) {
            val (shown, cover) = current(context)
            val m = AppWidgetManager.getInstance(context)
            m.updateAppWidget(id, WidgetViews.full(context, shown, cover, night(context), sizes(m.getAppWidgetOptions(id)), WidgetStyles.get(context, id)))
        }

        // The sizes (dp) the widget is shown at: the launcher's list from Android 12, else (and
        // where a launcher gives no list) portrait's narrowest width by its tallest height and
        // landscape's widest by its shortest.
        @Suppress("DEPRECATION")
        private fun sizes(o: Bundle): List<SizeF> {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                o.getParcelableArrayList<SizeF>(AppWidgetManager.OPTION_APPWIDGET_SIZES)?.takeIf { it.isNotEmpty() }?.let { return it }
            }
            val minW = o.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH).toFloat()
            val maxW = o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH).toFloat()
            val minH = o.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT).toFloat()
            val maxH = o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT).toFloat()
            return listOf(SizeF(minW, maxH), SizeF(maxW, minH))
        }

        /** The system's own draw (placed, resized, after a reboot): from the kept file alone, with
         *  nothing of the engine. */
        internal fun drawKept(context: Context) {
            val ids = ids(context)
            if (ids.isEmpty()) return
            val signedIn = Prefs.hasArl(context)
            // Paused: a process the system just started plays nothing (the app's process, when it
            // runs, draws what plays over it).
            val kept = (WidgetStore.read(context) ?: WidgetShown(signedIn)).copy(signedIn = signedIn, playing = false)
            send(context, ids, kept, WidgetStore.cover(context))
        }

        private fun night(context: Context) =
            context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES

        // The cover's color at the strength the engine allows over [surface] with [text] on it,
        // as one ARGB value (alpha = strength); 0 when it could not be read.
        private suspend fun wash(url: String, surface: Int, text: Int): Int =
            Engine.coverWash(url, surface, text)?.let { (c, a) -> (c and 0xFFFFFF) or ((a.coerceIn(0f, 1f) * 255).toInt() shl 24) } ?: 0

        // The largest edge a placed widget shows the cover at: the shorter side of its largest
        // size (the square shows it whole; the bar and the wide one at their height).
        private fun coverEdge(context: Context, ids: IntArray): Int {
            val m = AppWidgetManager.getInstance(context)
            val dp = ids.maxOf { id ->
                val o = m.getAppWidgetOptions(id)
                minOf(o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH), o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT))
            }.takeIf { it > 0 } ?: 160
            return (dp * context.resources.displayMetrics.density).toInt().coerceIn(COVER_MIN_PX, COVER_MAX_PX)
        }

        // Decoded at about [edge] (inSampleSize), then scaled to it: never above what is shown.
        internal fun decode(bytes: ByteArray, edge: Int): Bitmap? {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
            if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
            var sample = 1
            while (bounds.outWidth / (sample * 2) >= edge && bounds.outHeight / (sample * 2) >= edge) sample *= 2
            val b = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample }) ?: return null
            return if (b.width <= edge && b.height <= edge) b else Bitmap.createScaledBitmap(b, edge, edge, true).also { if (it !== b) b.recycle() }
        }
    }
}

/**
 * What the widget shows, on disk: widget/shown.json and the cover at widget size,
 * widget/cover.jpg. Read with the process dead, written on each change.
 */
internal object WidgetStore {
    private const val COVER = "cover.jpg"
    private fun dir(context: Context) = File(context.noBackupFilesDir, "widget")

    fun read(context: Context): WidgetShown? = runCatching {
        val o = JSONObject(File(dir(context), "shown.json").readText())
        WidgetShown(
            o.getBoolean("signedIn"), o.optString("title"), o.optString("artist"), o.optString("coverKey"),
            o.optInt("washDark"), o.optInt("washLight"), o.optBoolean("playing"),
            if (o.has("liked")) o.getBoolean("liked") else null,
            o.optBoolean("shuffle"), o.optInt("repeat"), o.optBoolean("canBan"), o.optBoolean("canRadio"),
        )
    }.getOrNull()

    fun write(context: Context, shown: WidgetShown) {
        val d = dir(context).apply { mkdirs() }
        val o = JSONObject().put("signedIn", shown.signedIn).put("title", shown.title).put("artist", shown.artist)
            .put("coverKey", shown.coverKey).put("washDark", shown.washDark).put("washLight", shown.washLight).put("playing", shown.playing)
            .put("shuffle", shown.shuffle).put("repeat", shown.repeat).put("canBan", shown.canBan).put("canRadio", shown.canRadio)
        shown.liked?.let { o.put("liked", it) }
        File(d, "shown.json.tmp").apply { writeText(o.toString()) }.renameTo(File(d, "shown.json"))
    }

    /** A new track's cover at widget size; null (a track without one) removes the old one. */
    fun writeCover(context: Context, cover: Bitmap?) {
        val d = dir(context).apply { mkdirs() }
        if (cover == null) {
            File(d, COVER).delete()
            return
        }
        val tmp = File(d, "$COVER.tmp")
        tmp.outputStream().use { cover.compress(Bitmap.CompressFormat.JPEG, 90, it) }
        tmp.renameTo(File(d, COVER))
    }

    fun cover(context: Context): Bitmap? = File(dir(context), COVER).takeIf { it.exists() }?.let { BitmapFactory.decodeFile(it.path) }

    /** Signed out: the kept track goes with the account. */
    fun clear(context: Context) {
        dir(context).deleteRecursively()
    }
}

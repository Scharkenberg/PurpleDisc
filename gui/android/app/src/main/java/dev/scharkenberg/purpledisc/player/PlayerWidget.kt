package dev.scharkenberg.purpledisc.player

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.widget.RemoteViews
import dev.scharkenberg.purpledisc.MainActivity
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine

/**
 * The home-screen widget: the playing track's cover, title and artist with Previous,
 * Play/Pause and Next. The playback service draws it on every change; its buttons reach the
 * player through this receiver.
 */
class PlayerWidget : AppWidgetProvider() {

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        draw(context, last)
    }

    override fun onReceive(context: Context, intent: Intent) {
        val player = (context.applicationContext as PurpleDiscApplication).player
        when (intent.action) {
            ACTION_PREV -> player.prev()
            ACTION_TOGGLE -> player.togglePause()
            ACTION_NEXT -> player.next()
            else -> super.onReceive(context, intent)
        }
    }

    /** What the widget shows; [cover] is the decoded picture, null for the placeholder. */
    data class Shown(val title: String, val artist: String, val playing: Boolean, val coverUrl: String, val cover: Bitmap?)

    companion object {
        private const val ACTION_PREV = "dev.scharkenberg.purpledisc.widget.PREV"
        private const val ACTION_TOGGLE = "dev.scharkenberg.purpledisc.widget.TOGGLE"
        private const val ACTION_NEXT = "dev.scharkenberg.purpledisc.widget.NEXT"
        // The cover's edge in pixels: a bitmap sent to the launcher must stay small.
        private const val COVER_PX = 240

        @Volatile private var last: Shown? = null

        /** Draws [state] on every widget placed; the cover is read through the engine's cache. */
        suspend fun update(context: Context, state: PlayerState) {
            val t = state.current
            val url = t?.artworkUrl.orEmpty()
            val cover = if (url == last?.coverUrl) last?.cover else url.takeIf { it.isNotBlank() }?.let { decode(it) }
            val shown = Shown(t?.name.orEmpty(), t?.artistLine.orEmpty(), state.isPlaying, url, cover)
            last = shown
            draw(context, shown)
        }

        private suspend fun decode(url: String): Bitmap? {
            val bytes = Engine.fetch(url) ?: return null
            val b = BitmapFactory.decodeByteArray(bytes, 0, bytes.size) ?: return null
            return Bitmap.createScaledBitmap(b, COVER_PX, COVER_PX, true)
        }

        private fun draw(context: Context, shown: Shown?) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, PlayerWidget::class.java))
            if (ids.isEmpty()) return
            val v = RemoteViews(context.packageName, R.layout.widget_player)
            v.setTextViewText(R.id.widget_title, shown?.title?.ifBlank { null } ?: context.getString(R.string.app_name))
            v.setTextViewText(R.id.widget_artist, shown?.artist.orEmpty())
            if (shown?.cover != null) v.setImageViewBitmap(R.id.widget_cover, shown.cover) else v.setImageViewResource(R.id.widget_cover, R.mipmap.ic_launcher)
            v.setImageViewResource(R.id.widget_toggle, if (shown?.playing == true) R.drawable.ic_widget_pause else R.drawable.ic_widget_play)
            v.setOnClickPendingIntent(R.id.widget_prev, action(context, ACTION_PREV))
            v.setOnClickPendingIntent(R.id.widget_toggle, action(context, ACTION_TOGGLE))
            v.setOnClickPendingIntent(R.id.widget_next, action(context, ACTION_NEXT))
            val open = Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            v.setOnClickPendingIntent(R.id.widget_root, PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE))
            manager.updateAppWidget(ids, v)
        }

        private fun action(context: Context, action: String): PendingIntent =
            PendingIntent.getBroadcast(context, action.hashCode(), Intent(context, PlayerWidget::class.java).setAction(action), PendingIntent.FLAG_IMMUTABLE)
    }
}

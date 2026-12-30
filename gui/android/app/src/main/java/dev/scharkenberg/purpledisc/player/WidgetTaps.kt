package dev.scharkenberg.purpledisc.player

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.data.Favorites
import kotlinx.coroutines.launch

/**
 * The widget's buttons, and its redraw with what plays now, in the app's process (the widget's
 * provider runs in a process of its own that loads no engine: PlayerWidget). A tap may come to a
 * dead process: the receiver stays alive while the saved sign-in and queue are read, so the tap
 * plays instead of being dropped. A widget tap lets the app start its playback service from the
 * background (Android's exemption for a user's action on a widget), which PurpleDiscApplication
 * does once playing starts.
 */
class WidgetTaps : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action != REDRAW && action !in TAPS) return
        val app = context.applicationContext as PurpleDiscApplication
        val pending = goAsync()
        app.appScope.launch {
            try {
                if (action == REDRAW) {
                    val st = app.player.state.value
                    if (st.current != null) PlayerWidget.update(app, st, Favorites.ids.value, force = true)
                } else {
                    tap(app, action)
                }
            } catch (e: Exception) {
                Log.w(TAG, "widget $action", e)
            } finally {
                pending.finish()
            }
        }
    }

    private suspend fun tap(app: PurpleDiscApplication, action: String) {
        val player = app.player
        // Cold: the saved sign-in, then the saved queue where it stopped.
        val resumed = player.state.value.current != null || Resumption.prepare(app, player) != null
        when (action) {
            WidgetViews.ACTION_TOGGLE -> when {
                resumed -> player.togglePause()
                // Nothing saved: Flow, as the widget says.
                Resumption.signIn(app, player) -> player.playFlow()
            }
            WidgetViews.ACTION_PREV -> if (resumed) player.prev()
            WidgetViews.ACTION_NEXT -> if (resumed) player.next()
            WidgetViews.ACTION_HEART -> player.state.value.current?.let(player::toggleFavorite)
            WidgetViews.ACTION_SHUFFLE -> if (resumed) player.setShuffle(!player.state.value.shuffle)
            WidgetViews.ACTION_REPEAT -> if (resumed) player.setRepeat((player.state.value.repeatMode + 1) % 3)
            WidgetViews.ACTION_BAN -> player.state.value.current?.let(player::dontRecommend)
            WidgetViews.ACTION_RADIO -> player.state.value.current?.let(player::startTrackRadio)
        }
    }

    companion object {
        private const val TAG = "PurpleDisc"
        /** The widget's process asks for what plays now (a widget placed, resized or reloaded). */
        const val REDRAW = "dev.scharkenberg.purpledisc.widget.REDRAW"
        private val TAPS = setOf(
            WidgetViews.ACTION_PREV, WidgetViews.ACTION_TOGGLE, WidgetViews.ACTION_NEXT, WidgetViews.ACTION_HEART,
            WidgetViews.ACTION_SHUFFLE, WidgetViews.ACTION_REPEAT, WidgetViews.ACTION_BAN, WidgetViews.ACTION_RADIO,
        )
    }
}

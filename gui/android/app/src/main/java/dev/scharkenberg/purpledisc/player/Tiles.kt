package dev.scharkenberg.purpledisc.player

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine

/**
 * The Quick Settings play/pause tile: the playing track, and play or pause it; with nothing
 * loaded it opens the app. It is drawn when the shade shows it and when playback changes.
 */
class PlayTile : TileService() {
    override fun onStartListening() = draw()

    override fun onClick() {
        val player = (application as PurpleDiscApplication).player
        if (player.state.value.current == null) {
            val launch = packageManager.getLaunchIntentForPackage(packageName) ?: return
            val pending = PendingIntent.getActivity(this, 0, launch, PendingIntent.FLAG_IMMUTABLE)
            if (Build.VERSION.SDK_INT >= 34) startActivityAndCollapse(pending) else @Suppress("DEPRECATION") startActivityAndCollapse(launch)
            return
        }
        player.togglePause()
    }

    private fun draw() {
        val tile = qsTile ?: return
        val s = (application as PurpleDiscApplication).player.state.value
        tile.label = s.current?.name ?: getString(R.string.app_name)
        if (Build.VERSION.SDK_INT >= 29) tile.subtitle = s.current?.artistLine
        tile.state = if (s.isPlaying) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.updateTile()
    }

    companion object {
        /** Asks the shade to draw the tile again (a play, a pause, another track). */
        fun refresh(context: Context) {
            runCatching { requestListeningState(context, ComponentName(context, PlayTile::class.java)) }
        }
    }
}

/** The Quick Settings private session tile: nothing played is recorded while it is on. */
class PrivateTile : TileService() {
    override fun onStartListening() = draw()

    override fun onClick() {
        Engine.setPrivate(!Engine.privateSession.value)
        draw()
    }

    private fun draw() {
        val tile = qsTile ?: return
        Engine.readPrivate()
        tile.state = if (Engine.privateSession.value) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.updateTile()
    }
}

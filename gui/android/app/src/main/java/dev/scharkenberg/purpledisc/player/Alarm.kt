package dev.scharkenberg.purpledisc.player

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.util.Calendar

/**
 * The alarm: at a time on chosen weekdays, Flow or a playlist starts and fades in. It is an
 * alarm clock to the system (the status bar shows it), set again after each ring and a restart.
 */
object Alarm {
    /** [days] is a set of Calendar weekdays (Calendar.SUNDAY..SATURDAY); [playlistId] "" plays Flow. */
    data class Setting(val on: Boolean, val hour: Int, val minute: Int, val days: Set<Int>, val playlistId: String, val playlistName: String)

    const val RING = "dev.scharkenberg.purpledisc.ALARM_RING"
    private const val PREFS = "alarm"
    private const val FADE_STEPS = 30
    private const val FADE_STEP_MS = 1000L
    private const val FADE_FROM = 0.05

    fun read(context: Context): Setting {
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        return Setting(
            p.getBoolean("on", false), p.getInt("hour", 7), p.getInt("minute", 0),
            p.getStringSet("days", null)?.mapNotNull { it.toIntOrNull() }?.toSet() ?: (Calendar.SUNDAY..Calendar.SATURDAY).toSet(),
            p.getString("playlist", "").orEmpty(), p.getString("playlistName", "").orEmpty(),
        )
    }

    fun save(context: Context, s: Setting) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putBoolean("on", s.on).putInt("hour", s.hour).putInt("minute", s.minute)
            .putStringSet("days", s.days.map(Int::toString).toSet())
            .putString("playlist", s.playlistId).putString("playlistName", s.playlistName)
            .apply()
        schedule(context)
    }

    /** Sets the next ring with the system, or clears it when the alarm is off. */
    fun schedule(context: Context) {
        val am = context.getSystemService(AlarmManager::class.java)
        val ring = PendingIntent.getBroadcast(context, 0, Intent(context, AlarmReceiver::class.java).setAction(RING), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val s = read(context)
        val at = if (s.on) next(s, Calendar.getInstance()) else null
        if (at == null) {
            am.cancel(ring)
            return
        }
        val show = context.packageManager.getLaunchIntentForPackage(context.packageName)
            ?.let { PendingIntent.getActivity(context, 1, it, PendingIntent.FLAG_IMMUTABLE) }
        am.setAlarmClock(AlarmManager.AlarmClockInfo(at, show), ring)
    }

    /** The next ring after [now], in ms; null with no weekday chosen. */
    fun next(s: Setting, now: Calendar): Long? {
        if (s.days.isEmpty()) return null
        val c = (now.clone() as Calendar).apply {
            set(Calendar.HOUR_OF_DAY, s.hour); set(Calendar.MINUTE, s.minute); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0)
        }
        repeat(8) {
            if (c.timeInMillis > now.timeInMillis && c.get(Calendar.DAY_OF_WEEK) in s.days) return c.timeInMillis
            c.add(Calendar.DAY_OF_MONTH, 1)
        }
        return null
    }

    /** Rings: signs in, plays the chosen music quietly and turns it up, then sets the next ring. */
    fun ring(context: Context) {
        val app = context.applicationContext as PurpleDiscApplication
        val s = read(app)
        schedule(app)
        app.appScope.launch {
            val player = app.player
            if (!Resumption.signIn(app, player)) return@launch
            val volume = Engine.volume().takeIf { it > 0 } ?: 1.0
            player.setVolume(FADE_FROM)
            val tracks = if (s.playlistId.isEmpty()) null else Engine.playlistTracksOrNull(s.playlistId)
            if (tracks.isNullOrEmpty()) player.playFlow() else player.playQueue(tracks, 0, ListenContext("playlist_page", s.playlistId))
            for (i in 1..FADE_STEPS) {
                delay(FADE_STEP_MS)
                player.setVolume(FADE_FROM + (volume - FADE_FROM) * i / FADE_STEPS)
            }
        }
    }
}

/** The alarm's ring, and its next ring set again after a restart or an update. */
class AlarmReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED -> Alarm.schedule(context)
            Alarm.RING -> Alarm.ring(context)
        }
    }
}

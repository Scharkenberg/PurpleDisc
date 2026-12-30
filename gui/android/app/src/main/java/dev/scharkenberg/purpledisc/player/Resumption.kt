package dev.scharkenberg.purpledisc.player

import android.content.Context
import android.content.Intent
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.MediaButtonReceiver
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Track
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/**
 * A play key (headset, Bluetooth, the system's media controls) while the app is not running
 * picks up the last queue where it stopped: the saved sign-in first, without the app's
 * screens, then the saved queue.
 */
internal object Resumption {
    private val lock = Mutex()
    private const val RESTORE_WAIT_MS = 5000L

    /** The row to play and where in it, or null when there is nothing to resume. */
    suspend fun prepare(context: Context, c: PlayerController): Pair<Track, Long>? = lock.withLock {
        val loaded = c.state.value.current
        if (loaded != null && Engine.userId().isNotEmpty()) return loaded to c.progress.value.positionMs
        run {
            // The sign-in restores the account's queue in the engine, where it stopped.
            if (!signInLocked(context, c)) return@run null
            if (withContext(Dispatchers.IO) { Engine.queueIndex() } < 0) return@run null // an empty queue
            c.restore(Engine.userId())
            val cur = withTimeoutOrNull(RESTORE_WAIT_MS) { c.state.first { it.current != null } }?.current ?: return@run null
            cur to Engine.queueResumeMs()
        }
    }

    /**
     * Signs in with the saved sign-in when the engine has none, without the app's screens (a
     * voice request, the alarm, a tile), and starts the poll; false without a sign-in.
     */
    suspend fun signIn(context: Context, c: PlayerController): Boolean = lock.withLock { signInLocked(context, c) }

    private suspend fun signInLocked(context: Context, c: PlayerController): Boolean {
        if (Engine.userId().isEmpty()) {
            val prefs = withContext(Dispatchers.IO) { Prefs(context) }
            val arl = withContext(Dispatchers.IO) { prefs.loadArl() }
            if (arl.isNullOrBlank() || !Engine.init(arl)) return false
            Engine.account()?.let { c.premium = it.premium }
            prefs.applyToEngine()
        } else if (!c.premium) {
            Engine.account()?.let { c.premium = it.premium }
        }
        // Signed in already (a background sign-in, a first try that outlived its wait): the
        // poll may not run yet.
        c.start()
        return true
    }
}

/**
 * Media3's media button receiver, waking the service only when there is a queue and a
 * sign-in to pick up: a foreground service with nothing to show is ended by the system.
 */
@OptIn(UnstableApi::class)
class ResumeButtonReceiver : MediaButtonReceiver() {
    override fun shouldStartForegroundService(context: Context, intent: Intent): Boolean = Prefs.hasArl(context)
}

package dev.scharkenberg.purpledisc.player

import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import dev.scharkenberg.purpledisc.BuildConfig
import dev.scharkenberg.purpledisc.MainActivity
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.SHORTCUT_INBOX
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Inbox
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * New releases of the artists the account follows, as Deezer's app pushes them: a few times a
 * day, on a network, the notification center is read and its unread entries since the last
 * check are posted as one notification, which opens the center.
 */
class NewReleaseJob : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)

    override fun onStartJob(params: JobParameters): Boolean {
        scope.launch {
            check(this@NewReleaseJob)
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        scope.coroutineContext.cancelChildren()
        return true
    }

    companion object {
        private const val JOB_ID = 4201
        private const val NOTIFICATION_ID = 4202
        private const val CHANNEL = "new_releases"
        private const val KEY = "newReleasesNotified"
        private const val PERIOD_MS = 6 * 60 * 60 * 1000L

        // The last 3 hours of each period: the system runs the check whenever in them it already
        // wakes the device and the network for another app's job, instead of at a time of its own.
        private const val FLEX_MS = 3 * 60 * 60 * 1000L
        // What one check moves (the notification center's JSON), so the scheduler can weigh it.
        private const val DOWNLOAD_BYTES = 32 * 1024L
        private const val UPLOAD_BYTES = 2 * 1024L

        /** Schedules the check once; later calls leave the running schedule alone unless it is
         *  an older one without the flex window. Not on TV, which shows no notifications and has
         *  no activity for their tap. */
        fun schedule(context: Context) {
            if (BuildConfig.FLAVOR == "tv") return
            val js = context.getSystemService(JobScheduler::class.java) ?: return
            if (js.getPendingJob(JOB_ID)?.flexMillis == FLEX_MS) return
            js.schedule(
                JobInfo.Builder(JOB_ID, ComponentName(context, NewReleaseJob::class.java))
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .setPeriodic(PERIOD_MS, FLEX_MS)
                    // A low battery waits for the charger (Android 8 on).
                    .apply { if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) setRequiresBatteryNotLow(true) }
                    .apply { if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) setEstimatedNetworkBytes(DOWNLOAD_BYTES, UPLOAD_BYTES) }
                    .setPersisted(false)
                    .build(),
            )
        }

        private suspend fun check(context: Context) {
            if (!NotificationManagerCompat.from(context).areNotificationsEnabled()) return
            val user = Engine.userId()
            if (user.isNotEmpty()) {
                announce(context, user, Engine.inbox() ?: return)
                return
            }
            // No session in this process: the inbox alone, with a login of its own, starts none of
            // what signing in starts (the live socket, Connect, downloads).
            val arl = withContext(Dispatchers.IO) { Prefs(context).loadArl() } ?: return // Keystore and disk: off the main thread
            val (peekUser, inbox) = Engine.peekInbox(arl) ?: return
            announce(context, peekUser, inbox)
        }

        private fun announce(context: Context, user: String, inbox: Inbox) {
            val prefs = context.getSharedPreferences("jobs", Context.MODE_PRIVATE)
            val key = "$KEY:$user" // each account's own
            val last = prefs.getString(key, null)
            val newest = inbox.items.maxOfOrNull { it.date } ?: return
            prefs.edit().putString(key, newest).apply()
            // The first check only notes where the center stands: nothing older is announced.
            if (last == null) return
            val fresh = inbox.items.filter { !it.read && it.date > last }
            if (fresh.isEmpty()) return
            val nm = NotificationManagerCompat.from(context)
            nm.createNotificationChannel(
                NotificationChannelCompat.Builder(CHANNEL, NotificationManagerCompat.IMPORTANCE_DEFAULT)
                    .setName(context.getString(R.string.new_releases)).build(),
            )
            val open = PendingIntent.getActivity(
                context, 0,
                Intent(context, MainActivity::class.java).setAction(SHORTCUT_INBOX).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            val first = fresh.first()
            val n = NotificationCompat.Builder(context, CHANNEL)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(first.title)
                .setContentText(listOf(first.subtitle, first.footer).filter { it.isNotEmpty() }.joinToString(" · "))
                .setStyle(NotificationCompat.InboxStyle().also { s -> fresh.take(5).forEach { s.addLine("${it.title} · ${it.subtitle}") } })
                .setNumber(fresh.size)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build()
            @Suppress("MissingPermission") // areNotificationsEnabled checked above
            nm.notify(NOTIFICATION_ID, n)
        }
    }
}

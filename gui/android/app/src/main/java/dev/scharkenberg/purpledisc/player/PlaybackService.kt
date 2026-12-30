package dev.scharkenberg.purpledisc.player

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.media.AudioManager
import android.os.Bundle
import android.util.Log
import androidx.annotation.OptIn
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.CacheBitmapLoader
import androidx.media3.session.CommandButton
import androidx.media3.session.DefaultMediaNotificationProvider
import androidx.media3.common.MediaItem
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.session.SessionCommand
import androidx.media3.session.SessionError
import androidx.media3.session.SessionResult
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.heartKey
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.engine.Track
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay

/**
 * The media session service (Media3): notification, lock screen, media buttons, Bluetooth
 * and the system's media controls, over [EnginePlayer]. The notification carries a heart for
 * the playing track, as Deezer's and Spotify's do. It keeps the in-process engine out of the
 * cached-app freezer while playing, and while Purple Disc Connect is on so a peer can start a
 * play; headphones unplugged pause playback. Cars and other media browsers browse it through
 * [AutoLibrary].
 */
@OptIn(UnstableApi::class)
class PlaybackService : MediaLibraryService() {

    private var session: MediaLibrarySession? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var noisyRegistered = false

    // An output connected or gone: once the route has settled the engine opens its output afresh.
    // Android moves a running stream to the new route itself, and a stream moved before a
    // Bluetooth link is ready can play silent with nothing to retry on. The callback reports the
    // outputs present when it is registered: those are skipped.
    private var routesKnown = false
    private var reopen: Job? = null
    private val routes = object : AudioDeviceCallback() {
        override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) {
            if (routesKnown && added.any { it.isSink }) reopenOutput()
            routesKnown = true
        }

        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) {
            if (removed.any { it.isSink }) reopenOutput()
        }
    }

    private fun reopenOutput() {
        reopen?.cancel()
        reopen = scope.launch {
            delay(ROUTE_SETTLE_MS)
            Engine.reopenOutput()
        }
    }

    // Headphones unplugged (or a Bluetooth output gone): pause rather than play aloud.
    private val noisy = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            controller?.pause()
        }
    }

    override fun onCreate() {
        super.onCreate()
        running = true
        val c = checkNotNull(controller)
        setMediaNotificationProvider(
            DefaultMediaNotificationProvider.Builder(this).build().apply { setSmallIcon(R.drawable.ic_notification) },
        )
        val launch = packageManager.getLaunchIntentForPackage(packageName) ?: packageManager.getLeanbackLaunchIntentForPackage(packageName)
        val s = MediaLibrarySession.Builder(this, EnginePlayer(c), Callback(c, AutoLibrary(this, c)))
            // Covers through the engine, once per track (CacheBitmapLoader keeps the last).
            .setBitmapLoader(CacheBitmapLoader(EngineBitmapLoader(scope)))
            .apply {
                launch?.let { setSessionActivity(PendingIntent.getActivity(this@PlaybackService, 0, it, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)) }
            }
            .build()
        session = s
        getSystemService(AudioManager::class.java).registerAudioDeviceCallback(routes, null)
        // No controller of the app's own connects, so the service is told of the session
        // itself: that is what brings up the notification.
        addSession(s)
        // The heart follows the playing track and the account's likes; episodes have none.
        scope.launch {
            c.state.combine(Favorites.ids) { st, ids -> st.current to ids }
                .map { (t, ids) -> marks(t, ids) }
                .distinctUntilChanged()
                .collect { m ->
                    val buttons = heart(m)
                    s.connectedControllers.filter(::trusted).forEach { s.setMediaButtonPreferences(it, buttons) }
                }
        }
        scope.launch {
            c.state.combine(Engine.connectActive) { st, _ -> st.isPlaying && st.connectedDevice.isBlank() }
                .distinctUntilChanged()
                .collect(::setNoisy)
        }
        // The Quick Settings tile follows the track and play/pause; the home-screen widget also
        // the heart. Nothing else draws either: no timer.
        scope.launch {
            c.state.distinctUntilChanged { a, b -> a.current == b.current && a.isPlaying == b.isPlaying }
                .collect { PlayTile.refresh(this@PlaybackService) }
        }
        scope.launch {
            c.state.distinctUntilChanged { a, b -> a.current == b.current && a.isPlaying == b.isPlaying && a.shuffle == b.shuffle && a.repeatMode == b.repeatMode }
                .combine(Favorites.ids) { st, ids -> st to ids }
                .collect { (st, ids) -> PlayerWidget.update(this@PlaybackService, st, ids) }
        }
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session

    // Media3 answers START_STICKY: a killed process would come back as an empty service.
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        super.onStartCommand(intent, flags, startId)
        return START_NOT_STICKY
    }

    // Connect on keeps the service in the foreground while nothing plays, so a peer's play
    // reaches a process that is not frozen.
    override fun onUpdateNotification(session: MediaSession, startInForegroundRequired: Boolean) {
        super.onUpdateNotification(session, startInForegroundRequired || Engine.connectActive.value)
    }

    // Swiped from recents: Media3's rule (the service ends unless it plays), except while
    // Connect is on. The queue stays, for the next start.
    override fun onTaskRemoved(rootIntent: Intent?) {
        if (!Engine.connectActive.value) super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        running = false
        setNoisy(false)
        getSystemService(AudioManager::class.java).unregisterAudioDeviceCallback(routes)
        scope.cancel()
        session?.run {
            player.release()
            release()
        }
        session = null
        super.onDestroy()
    }

    // The notification and the system's media controls; Bluetooth and other apps get no heart.
    private fun trusted(controller: MediaSession.ControllerInfo) =
        controller.isTrusted || controller.packageName == packageName

    // Who may browse and search the library and history: trusted controllers, the car and the
    // Assistant. Any other app that binds the service gets playback commands only.
    private fun mayBrowse(controller: MediaSession.ControllerInfo) =
        trusted(controller) || controller.packageName in BROWSERS

    // What the buttons show for the playing item: liked or not, and whether it is a station;
    // null for an episode or nothing.
    private fun marks(t: Track?, ids: Set<String>): Pair<Boolean, Boolean>? = t?.takeUnless { it.isEpisode }?.let {
        it.heartKey?.let { key -> (key in ids) to it.isLive }
    }

    // Don't recommend to the left of the transport, the heart to its right, as in Deezer's own
    // notification; episodes have neither, and a station has only its heart.
    private fun heart(m: Pair<Boolean, Boolean>?): List<CommandButton> {
        if (m == null) return emptyList()
        val (liked, live) = m
        val like = CommandButton.Builder(if (liked) CommandButton.ICON_HEART_FILLED else CommandButton.ICON_HEART_UNFILLED)
            .setDisplayName(getString(if (liked) R.string.menu_unlike else R.string.menu_like))
            .setSessionCommand(LIKE)
            .setSlots(CommandButton.SLOT_FORWARD_SECONDARY, CommandButton.SLOT_OVERFLOW)
            .build()
        if (live) return listOf(like)
        return listOf(
            CommandButton.Builder(CommandButton.ICON_BLOCK)
                .setDisplayName(getString(R.string.ban_track))
                .setSessionCommand(BAN)
                .setSlots(CommandButton.SLOT_BACK_SECONDARY, CommandButton.SLOT_OVERFLOW)
                .build(),
            like,
        )
    }

    // A play key that found nothing to resume: the service, started in the foreground for it,
    // ends as Media3 ends one it cannot start (a silent notification, removed at once).
    private fun endUnstarted() {
        val channel = DefaultMediaNotificationProvider.DEFAULT_CHANNEL_ID
        NotificationManagerCompat.from(this).createNotificationChannel(
            NotificationChannelCompat.Builder(channel, NotificationManagerCompat.IMPORTANCE_LOW)
                .setName(getString(androidx.media3.session.R.string.default_notification_channel_name))
                .build(),
        )
        val n = NotificationCompat.Builder(this, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setVisibility(NotificationCompat.VISIBILITY_SECRET)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_DEFERRED)
            .build()
        try {
            ServiceCompat.startForeground(this, UNSTARTED_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
        } catch (e: IllegalStateException) {
            Log.w(TAG, "foreground start refused", e)
        }
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    private inner class Callback(private val c: PlayerController, private val library: AutoLibrary) : MediaLibrarySession.Callback {
        override fun onConnect(session: MediaSession, controller: MediaSession.ControllerInfo): MediaSession.ConnectionResult {
            if (!trusted(controller)) return MediaSession.ConnectionResult.AcceptedResultBuilder(session).build()
            val m = marks(c.state.value.current, Favorites.ids.value)
            return MediaSession.ConnectionResult.AcceptedResultBuilder(session)
                .setAvailableSessionCommands(MediaSession.ConnectionResult.DEFAULT_SESSION_COMMANDS.buildUpon().add(LIKE).add(BAN).build())
                .setMediaButtonPreferences(heart(m))
                .build()
        }

        // A play key while nothing is loaded (the app was not running): the last queue,
        // where it stopped. Only for playback: the system's resumption card is not offered.
        override fun onPlaybackResumption(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            isForPlayback: Boolean,
        ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> {
            if (!isForPlayback) return Futures.immediateFailedFuture(UnsupportedOperationException())
            val result = SettableFuture.create<MediaSession.MediaItemsWithStartPosition>()
            scope.launch {
                // The sign-in blocks and cannot be interrupted: the wait for it can. Media3 posts
                // nothing until the queue is back, and the service must show one soon.
                val prepare = async { Resumption.prepare(applicationContext, c) }
                val r = withTimeoutOrNull(RESUME_LIMIT_MS) { prepare.await() }
                if (r == null) {
                    prepare.cancel()
                    result.setException(IllegalStateException("nothing to resume"))
                    if (!Engine.connectActive.value) endUnstarted()
                } else {
                    result.set(MediaSession.MediaItemsWithStartPosition(listOf(mediaItemOf(r.first)), 0, r.second))
                }
            }
            return result
        }

        override fun onGetLibraryRoot(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<MediaItem>> = Futures.immediateFuture(
            if (mayBrowse(browser)) LibraryResult.ofItem(library.root(), params) else LibraryResult.ofError(SessionError.ERROR_PERMISSION_DENIED),
        )

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> = future {
            if (!mayBrowse(browser)) return@future LibraryResult.ofError(SessionError.ERROR_PERMISSION_DENIED)
            val all = library.children(parentId, page) ?: return@future LibraryResult.ofError(SessionError.ERROR_BAD_VALUE)
            val from = (page * pageSize).coerceAtMost(all.size)
            LibraryResult.ofItemList(all.subList(from, (from + pageSize).coerceAtMost(all.size)), params)
        }

        override fun onSearch(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            query: String,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<Void>> = future {
            if (!mayBrowse(browser)) return@future LibraryResult.ofError(SessionError.ERROR_PERMISSION_DENIED)
            session.notifySearchResultChanged(browser, query, library.search(query).size, params)
            LibraryResult.ofVoid()
        }

        override fun onGetSearchResult(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            query: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> = future {
            if (!mayBrowse(browser)) return@future LibraryResult.ofError(SessionError.ERROR_PERMISSION_DENIED)
            val all = library.searched(query) ?: library.search(query) // onSearch just ran it
            val from = (page * pageSize).coerceAtMost(all.size)
            LibraryResult.ofItemList(all.subList(from, (from + pageSize).coerceAtMost(all.size)), params)
        }

        // A browser's play of a listed track or a voice request: the controller plays it, and
        // the session's player (which keeps no list of its own) is handed the item to show.
        override fun onSetMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
            startIndex: Int,
            startPositionMs: Long,
        ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> = future {
            if (!mayBrowse(controller)) throw SecurityException("not a media browser of this app")
            val played = library.play(mediaItems)
            if (played.isEmpty()) throw IllegalArgumentException("nothing to play")
            MediaSession.MediaItemsWithStartPosition(played, 0, 0L)
        }

        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
        ): ListenableFuture<MutableList<MediaItem>> = future {
            if (!mayBrowse(controller)) throw SecurityException("not a media browser of this app")
            library.play(mediaItems).toMutableList()
        }

        override fun onCustomCommand(
            session: MediaSession,
            controller: MediaSession.ControllerInfo,
            customCommand: SessionCommand,
            args: Bundle,
        ): ListenableFuture<SessionResult> {
            if (customCommand.customAction == LIKE_ACTION && trusted(controller)) c.state.value.current?.let(c::toggleFavorite)
            if (customCommand.customAction == BAN_ACTION && trusted(controller)) c.state.value.current?.let(c::dontRecommend)
            return Futures.immediateFuture(SessionResult(SessionResult.RESULT_SUCCESS))
        }
    }

    // A suspending answer as the future Media3 takes; a failure fails the future.
    private fun <T> future(block: suspend () -> T): ListenableFuture<T> {
        val f = SettableFuture.create<T>()
        scope.launch {
            try {
                f.set(block())
            } catch (e: Exception) {
                f.setException(e)
            }
        }
        return f
    }

    private fun setNoisy(on: Boolean) {
        if (on == noisyRegistered) return
        noisyRegistered = on
        if (on) {
            ContextCompat.registerReceiver(this, noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY), ContextCompat.RECEIVER_NOT_EXPORTED)
        } else {
            unregisterReceiver(noisy)
        }
    }

    companion object {
        /** Wired by the Application before the service is started. */
        var controller: PlayerController? = null

        /** Whether the service exists (Android may end an idle one). */
        @Volatile var running = false
            private set

        // Android Auto (and its desktop head unit), the car's Assistant and the phone's.
        private val BROWSERS = setOf(
            "com.google.android.projection.gearhead",
            "com.google.android.carassistant",
            "com.google.android.googlequicksearchbox",
        )
        private const val LIKE_ACTION = "dev.scharkenberg.purpledisc.LIKE"
        private val LIKE = SessionCommand(LIKE_ACTION, Bundle.EMPTY)
        private const val BAN_ACTION = "dev.scharkenberg.purpledisc.BAN"
        private val BAN = SessionCommand(BAN_ACTION, Bundle.EMPTY)
        // How long a new route takes to settle (a Bluetooth link's first second) before the
        // output is opened on it.
        private const val ROUTE_SETTLE_MS = 1_500L
        private const val UNSTARTED_ID = 1002
        private const val RESUME_LIMIT_MS = 4000L
        private const val TAG = "PurpleDisc"

        // Playing: in the foreground at once (it may be asked from the background); Connect
        // alone: a plain start, Media3 moves it to the foreground.
        fun start(context: Context, playing: Boolean) {
            val i = Intent(context, PlaybackService::class.java)
            // Refused when the app may not start a service from the background (the subclass for a
            // foreground one included).
            try {
                if (playing) ContextCompat.startForegroundService(context, i) else context.startService(i)
            } catch (e: IllegalStateException) {
                Log.w(TAG, "service start refused", e)
            }
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, PlaybackService::class.java))
        }
    }
}

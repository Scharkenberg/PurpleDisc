package dev.scharkenberg.purpledisc

import android.app.Application
import android.content.Context
import android.os.Build
import android.util.Log
import coil3.ImageLoader
import coil3.SingletonImageLoader
import coil3.network.NetworkClient
import coil3.network.NetworkFetcher
import coil3.network.NetworkRequest
import coil3.network.NetworkResponse
import coil3.network.NetworkResponseBody
import coil3.request.crossfade
import coil3.serviceLoaderEnabled
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.ProcessLifecycleOwner
import java.io.File
import java.io.IOException
import okio.Buffer
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.SystemTransliterator
import dev.scharkenberg.purpledisc.player.NetworkWatch
import dev.scharkenberg.purpledisc.player.AudioFocus
import dev.scharkenberg.purpledisc.player.NewReleaseJob
import dev.scharkenberg.purpledisc.player.PlaybackService
import dev.scharkenberg.purpledisc.player.PlayerController
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import pdmobile.Pdmobile

/**
 * Owns the one [PlayerController] for the life of the process, so playback, its poll and
 * the playback service outlive the Activity (a swipe from recents included).
 */
class PurpleDiscApplication : Application(), SingletonImageLoader.Factory {
    companion object {
        @Volatile private var language = ""

        /**
         * Deezer's texts and the engine's own sentences follow the app's language: at start, after
         * a system or per-app language change (an Activity's new configuration).
         */
        fun followLanguage(tag: String) {
            if (tag.isEmpty() || tag == language) return
            language = tag
            Pdmobile.setLanguage(tag)
        }
    }


    // Main.immediate: the controller drives Compose state and moves engine calls to IO itself.
    val appScope: CoroutineScope = CoroutineScope(
        SupervisorJob() + Dispatchers.Main.immediate +
            CoroutineExceptionHandler { _, e -> Log.e("PurpleDisc", "uncaught in the app scope", e) },
    )

    val player: PlayerController by lazy { PlayerController(appScope) }

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        followLanguage(newConfig.locales[0].toLanguageTag())
    }

    override fun onCreate() {
        super.onCreate()
        // The widget's own process draws from its kept file (PlayerWidget): no engine, no player,
        // nothing of what follows.
        if (processName().endsWith(":widget")) return
        // The engine library (packed with UPX in a release, docs/UPX.md) loads and unpacks with
        // the first Pdmobile call, here under the splash screen: the rest of onCreate needs the
        // engine at once, so a thread of its own would only be waited for. These settings go in
        // before any other engine call.
        // The engine's config and stream cache live in the app's private directories.
        Pdmobile.setDataDir(filesDir.absolutePath)
        Pdmobile.setCacheDir(cacheDir.absolutePath)
        // The system's ICU spells lyrics in the scripts the engine does not (Android 10 on).
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            Pdmobile.setTransliterator(SystemTransliterator())
        }
        Pdmobile.setShuffleHostOwned(true)
        // Advertise this client to Purple Disc Connect peers, with or without the screens.
        Pdmobile.setClientInfo("android", getString(R.string.device_self_phone))
        // Deezer's texts and the engine's own sentences in the app's language.
        followLanguage(resources.configuration.locales[0].toLanguageTag())
        // The ListenBrainz session from the secure store, before any sign-in.
        Pdmobile.setScrobbleSession(Prefs(this).scrobbleSession)
        // The network as the platform reports it while Smart downloads is on.
        NetworkWatch.follow(this)
        appScope.launch { Engine.connectActive.collect { NetworkWatch.followAddresses(this@PurpleDiscApplication, it) } }
        player.focus = AudioFocus(this) { player }
        // The engine keeps the queue with the position it stopped at; back in front, the poll wakes.
        ProcessLifecycleOwner.get().lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onStart(owner: LifecycleOwner) = player.wakeUp()
        })
        PlaybackService.controller = player
        NewReleaseJob.schedule(this)
        checkDownloadFolder()
        // The playback service is started each time playing starts (Android may have ended it
        // while paused) and while Connect is on (host or a selected device), so it runs when a
        // peer starts a play in the background. It is stopped when nothing is queued, only if
        // this started it: one a play key woke is resuming the last queue.
        appScope.launch {
            var started = false
            player.state.combine(Engine.connectActive) { st, connect ->
                val playing = st.state == Engine.PLAYING || st.state == Engine.LOADING
                val idle = st.queue.isEmpty() && (st.state == Engine.STOPPED || st.state == Engine.ERROR)
                when {
                    playing && st.connectedDevice.isBlank() -> Want.PLAYING
                    connect || playing -> Want.CONNECT
                    idle -> Want.NONE
                    else -> Want.KEEP
                }
            }.distinctUntilChanged().collect { want ->
                when (want) {
                    Want.PLAYING, Want.CONNECT -> {
                        started = true
                        PlaybackService.start(this@PurpleDiscApplication, playing = want == Want.PLAYING)
                    }
                    Want.NONE -> if (started && PlaybackService.running) PlaybackService.stop(this@PurpleDiscApplication)
                    Want.KEEP -> {}
                }
            }
        }
    }

    // Downloads go to the engine's folder, Music/PurpleDisc in shared storage unless one was
    // picked. Android lets an app write there only on some versions and setups (from Android 11 by
    // its media rules; before that with a storage permission this app does not ask for), so the
    // first start tries it once: where it is refused, the app's own Music folder is used, which
    // needs no permission (Settings shows it, and every download says where it saved).
    private fun checkDownloadFolder() {
        val prefs = getSharedPreferences("downloads", MODE_PRIVATE)
        if (prefs.getBoolean("folderChecked", false)) return
        appScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            val dir = java.io.File(Pdmobile.downloadDir())
            val ok = runCatching {
                dir.mkdirs()
                val probe = java.io.File(dir, "purpledisc-probe.part-0.mp3") // named as a download's temp file (deezer/download.go)
                probe.writeBytes(ByteArray(0))
                probe.delete()
                dir.isDirectory && dir.canWrite()
            }.getOrDefault(false)
            if (!ok) {
                getExternalFilesDirs(android.os.Environment.DIRECTORY_MUSIC).firstOrNull()?.let {
                    Pdmobile.setDownloadDir(it.absolutePath)
                }
            }
            Log.i("PurpleDisc", "download folder ${dir.path}: ${if (ok) "writable" else "refused, the app's own Music folder is used"}")
            prefs.edit().putBoolean("folderChecked", true).putBoolean("defaultRefused", !ok).apply()
        }
    }

    // This process's name (Application.getProcessName from Android 9; /proc before).
    private fun processName(): String =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) getProcessName()
        else runCatching { java.io.File("/proc/self/cmdline").readText().trimEnd(Char(0)) }.getOrDefault("")

    // Coil's one image loader. Its network fetcher, added here instead of found through
    // ServiceLoader, downloads through the engine, so the app carries one HTTP client.
    override fun newImageLoader(context: Context): ImageLoader =
        ImageLoader.Builder(context)
            .serviceLoaderEnabled(false)
            .components { add(NetworkFetcher.Factory({ EngineNetworkClient })) }
            // Covers fade in rather than pop.
            .crossfade(true)
            .build()
}

private enum class Want { PLAYING, CONNECT, KEEP, NONE }

// Coil's requests are plain GETs of covers: the engine fetches the bytes, a failure (offline
// mode included) is the request's error and Coil's disk cache still answers for covers it has.
private object EngineNetworkClient : NetworkClient {
    override suspend fun <T> executeRequest(request: NetworkRequest, block: suspend (NetworkResponse) -> T): T {
        val sent = System.currentTimeMillis()
        val bytes = Engine.fetch(request.url) ?: throw IOException("fetch failed: ${request.url}")
        val body = NetworkResponseBody(Buffer().write(bytes))
        return block(NetworkResponse(code = 200, requestMillis = sent, responseMillis = System.currentTimeMillis(), body = body))
    }
}

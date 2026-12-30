package dev.scharkenberg.purpledisc

import android.app.Application
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.Network
import android.webkit.CookieManager
import android.webkit.WebStorage
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Account
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.UpdateInfo
import dev.scharkenberg.purpledisc.player.PlayerWidget
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlin.coroutines.resume

enum class AuthStage { LOADING, NEEDS_LOGIN, NO_INTERNET, READY }

class AppViewModel(app: Application) : AndroidViewModel(app) {

    private val prefs = Prefs(app)

    // The controller is owned by the Application (an app-lifetime scope), not the
    // Activity's viewModelScope: playback + its poll loop must outlive Activity/
    // ViewModel teardown (swipe-from-recents) so the foreground service can never
    // strand zombie audio nothing drives. See PurpleDiscApplication.
    val player = (app as PurpleDiscApplication).player

    var stage by mutableStateOf(AuthStage.LOADING)
        private set
    var account by mutableStateOf<Account?>(null)
        private set
    var loginError by mutableStateOf<String?>(null)
        private set
    /** The last sign-in found no audio output (the stage then shows Retry with that text). */
    var noAudio by mutableStateOf(false)
        private set
    var busy by mutableStateOf(false)
        private set

    /** A launcher shortcut's action (FLOW, LIKED, SEARCH) waiting for the signed-in pages. */
    var shortcut by mutableStateOf<String?>(null)
    var updateInfo by mutableStateOf<UpdateInfo?>(null)
        private set

    // Signed in on the music kept offline alone, for want of a network.
    var offline by mutableStateOf(false)
        private set

    // Offline mode: forced by a sign-in without network, or switched on in Settings.
    var offlineMode by mutableStateOf(false)
        private set

    fun switchOfflineMode(on: Boolean) {
        Engine.setOfflineMode(on)
        offlineMode = on
    }

    private val connectivity = app.getSystemService(ConnectivityManager::class.java)
    private val networkCallback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            viewModelScope.launch(Dispatchers.Main) {
                when {
                    stage == AuthStage.NO_INTERNET -> retry()
                    offline && stage == AuthStage.READY -> reconnect()
                }
            }
        }
    }

    // The last ARL that failed Engine.init — the WebView auto-capture must not
    // retry it in a loop (the login page would reset every few seconds).
    private var lastFailedArl: String? = null

    init {
        viewModelScope.launch {
            val saved = withContext(Dispatchers.IO) { prefs.loadArl() }
            if (saved.isNullOrBlank()) {
                stage = AuthStage.NEEDS_LOGIN
            } else {
                login(saved, persist = false)
            }
        }
        // F-Droid builds disable every upstream update path and rely on the
        // repository client. GitHub builds keep one non-blocking launch check.
        if (BuildConfig.ENABLE_UPSTREAM_UPDATES) checkForUpdate()

        // Deezer ended the session: sign in again.
        viewModelScope.launch {
            player.sessionExpired.collect { if (it && stage == AuthStage.READY) expire() }
        }
        // A network that comes back retries a sign-in that failed for want of one.
        connectivity.registerDefaultNetworkCallback(networkCallback)
    }

    override fun onCleared() {
        connectivity.unregisterNetworkCallback(networkCallback)
    }

    private suspend fun expire() {
        player.stop()
        player.forgetQueue()
        clearStoredArl()
        Engine.logout()
        Library.clear()
        account = null
        loginError = getApplication<Application>().getString(R.string.session_expired)
        stage = AuthStage.NEEDS_LOGIN
    }

    /** Silently checks GitHub for a newer release; surfaces it via [updateInfo] if found. */
    fun checkForUpdate() {
        viewModelScope.launch {
            val info = Engine.checkUpdate()
            if (info?.hasUpdate == true) updateInfo = info
        }
    }

    fun dismissUpdate() {
        updateInfo = null
    }

    /** [auto] marks a WebView-captured ARL: a token that already failed is ignored. */
    fun login(arl: String, persist: Boolean = true, auto: Boolean = false) {
        if (auto && arl == lastFailedArl) return
        if (auto) webLoginUsed = true
        if (arl.isBlank()) {
            loginError = getApplication<Application>().getString(R.string.login_error_empty_arl)
            stage = AuthStage.NEEDS_LOGIN
            return
        }
        loginError = null
        busy = true
        stage = AuthStage.LOADING
        viewModelScope.launch {
            // A play key may have signed the saved token in already, with music playing: keep that.
            noAudio = false
            val ok = (!persist && Engine.userId().isNotEmpty()) || Engine.init(arl)
            if (!ok) {
                val failureKind = Engine.loginErrorKind()
                // Tell "offline" apart from "bad/expired ARL": when the engine
                // reports no internet (kind 2), keep the saved credentials and
                // show the No-Internet screen (with Retry) instead of wiping
                // prefs and bouncing the user back to sign-in.
                // No audio output (kind 4): the sign-in is fine, the device is not; its own text and Retry.
                if (failureKind == 4) {
                    busy = false
                    noAudio = true
                    stage = AuthStage.NO_INTERNET
                    return@launch
                }
                if (failureKind == 2) {
                    busy = false
                    noAudio = false
                    // Music kept offline plays without a network; the engine is in offline mode.
                    if (Engine.offlineCollections()?.isNotEmpty() == true) {
                        offline = true
                        offlineMode = true
                        stage = AuthStage.READY
                        player.start()
                        player.restore(Engine.userId())
                    } else {
                        stage = AuthStage.NO_INTERNET
                    }
                    return@launch
                }
                lastFailedArl = arl
                loginError = getApplication<Application>().getString(R.string.login_error_failed)
                // Kind 1 is the engine's definitive expired/invalid signal.
                // persist=false is used only for the saved-token launch/retry
                // path: clear that rejected saved value, but never let a bad
                // manually entered token erase a different retained credential.
                if (failureKind == 1 && !persist && !clearStoredArl()) {
                    loginError = getApplication<Application>().getString(R.string.login_error_secure_clear)
                }
                clearWebLoginData()
                busy = false
                stage = AuthStage.NEEDS_LOGIN
                return@launch
            }
            val acct = Engine.account()
            if (acct == null || !acct.loggedIn) {
                // Engine.init succeeded, so explicitly drop its in-memory client
                // before returning to sign-in even though the saved credential is
                // retained for a later retry.
                Engine.logout()
                account = null
                lastFailedArl = arl
                loginError = getApplication<Application>().getString(R.string.login_error_account)
                // Engine.init succeeded, so account parsing failure is not proof
                // that the stored credential is invalid. Preserve it for retry.
                clearWebLoginData()
                busy = false
                stage = AuthStage.NEEDS_LOGIN
                return@launch
            }
            if (persist && !withContext(Dispatchers.IO) { prefs.saveArl(arl) }) {
                Engine.logout()
                account = null
                lastFailedArl = null
                loginError = getApplication<Application>().getString(R.string.login_error_secure_storage)
                clearWebLoginData()
                busy = false
                stage = AuthStage.NEEDS_LOGIN
                return@launch
            }
            Library.forAccount(acct.userId)
            account = acct
            offline = false
            offlineMode = Engine.offlineMode()
            lastFailedArl = null
            clearWebLoginData()
            busy = false
            // Free and premium accounts both reach the app — a Free account
            // streams full tracks at 128 kbps (not 30s previews). Only the
            // per-track Download action is premium-only, so record premium
            // before READY so every screen's TrackRow reads a stable value.
            player.premium = acct.premium
            stage = AuthStage.READY
            player.start()
            player.restore(Engine.userId())
            prefs.applyToEngine()
        }
    }

    /**
     * Re-attempts sign-in with the saved ARL. Backs the No-Internet screen's
     * Retry button — reuses the exact launch path, so a recovered connection
     * proceeds to READY, a still-offline engine stays on NO_INTERNET, and an
     * expired ARL falls through to NEEDS_LOGIN.
     */
    fun retry() {
        busy = true
        stage = AuthStage.LOADING
        viewModelScope.launch {
            val saved = withContext(Dispatchers.IO) { prefs.loadArl() }
            if (saved.isNullOrBlank()) {
                busy = false
                stage = AuthStage.NEEDS_LOGIN
            } else {
                login(saved, persist = false)
            }
        }
    }

    // The network came back in a session started offline: sign in again in place, the app as it is
    // (the page shown, what plays); a failed sign-in leaves it offline.
    private var reconnecting = false
    private fun reconnect() {
        if (reconnecting) return
        reconnecting = true
        viewModelScope.launch {
            try {
                val arl = withContext(Dispatchers.IO) { prefs.loadArl() } ?: return@launch
                if (!Engine.init(arl)) return@launch
                val acct = Engine.account()?.takeIf { it.loggedIn } ?: return@launch
                Library.forAccount(acct.userId)
                account = acct
                player.premium = acct.premium
                offline = false
                offlineMode = Engine.offlineMode()
                prefs.applyToEngine() // the Connect host and phone remote, off since the offline start
            } finally {
                reconnecting = false
            }
        }
    }

    /**
     * Signs another account in with its ARL. When Deezer refuses it, the account before signs in
     * again and the app stays as it was; true when the switch happened.
     */
    suspend fun switchAccount(arl: String): Boolean {
        val old = withContext(Dispatchers.IO) { prefs.loadArl() }
        val ok = Engine.init(arl.trim()) && Engine.account()?.loggedIn == true
        if (!ok) {
            if (!old.isNullOrBlank()) Engine.init(old)
            return false
        }
        val acct = Engine.account() ?: return false
        withContext(Dispatchers.IO) { prefs.saveArl(arl.trim()) }
        player.stop()
        player.forgetQueue()
        Library.forAccount(acct.userId)
        account = acct
        player.premium = acct.premium
        offline = false
        offlineMode = Engine.offlineMode()
        player.start()
        player.restore(Engine.userId())
        prefs.applyToEngine()
        return true
    }

    /**
     * Signs in again as another member of the account's Family plan (Engine.switchProfile); the
     * app then follows the new member as it follows another account. True when it switched.
     */
    suspend fun switchProfile(userId: String): Boolean {
        val ok = Engine.switchProfile(userId)
        val acct = Engine.account() ?: return false
        player.stop()
        player.forgetQueue()
        Library.forAccount(acct.userId)
        account = acct
        player.premium = acct.premium
        player.start()
        player.restore(Engine.userId())
        prefs.applyToEngine()
        return ok
    }

    fun logout() {
        player.stop()
        player.forgetQueue()
        Library.clear()
        busy = true
        stage = AuthStage.LOADING
        viewModelScope.launch {
            var credentialCleared = false
            try {
                // Logout is a security boundary: cancellation or a storage
                // failure must not skip the remaining cleanup steps.
                withContext(NonCancellable) {
                    // Stop serving the signed-out account: the Connect host and web remote
                    // would otherwise keep accepting commands with its ARL.
                    Engine.setConnectHostEnabled(false)
                    Engine.setWebRemoteEnabled(false)
                    // Keep durable credential deletion off Compose's main thread.
                    credentialCleared = clearStoredArl()
                    Engine.disconnectDevice()
                    // Tear the engine session down too — without this the Go core
                    // keeps the old account's client (and its ARL) alive in memory.
                    Engine.logout()
                    // CookieManager clears asynchronously. Await its callback
                    // before exposing the WebView or it can re-capture the
                    // signed-out ARL.
                    clearWebLoginData(force = true)
                    // The widget forgets the account's last track and asks for a sign-in.
                    withContext(Dispatchers.IO) { PlayerWidget.signedOut(getApplication()) }
                }
            } finally {
                // Never strand the UI even if an unexpected cleanup error escapes.
                loginError = if (credentialCleared) {
                    null
                } else {
                    getApplication<Application>().getString(R.string.login_error_secure_clear)
                }
                busy = false
                stage = AuthStage.NEEDS_LOGIN
            }
        }
        account = null
    }

    /** Removes both current and legacy persisted credentials off the main thread. */
    private suspend fun clearStoredArl(): Boolean = withContext(Dispatchers.IO) {
        prefs.clear()
    }

    // The web login ran in this process; until then there is nothing of it to clear, and
    // touching CookieManager would start a WebView process (~90 MB) for nothing.
    private var webLoginUsed = false

    private suspend fun clearWebLoginData(force: Boolean = false) {
        if (!webLoginUsed && !force) return
        // A non-null CookieManager callback is delivered through the calling
        // thread's Looper. Pin the bridge to Main so future call-site changes
        // cannot accidentally suspend forever on a dispatcher without one.
        // A device without a WebView (some TVs) has no web sign-in data, and CookieManager
        // throws there.
        if (!getApplication<Application>().packageManager.hasSystemFeature(PackageManager.FEATURE_WEBVIEW)) return
        withContext(Dispatchers.Main.immediate) {
            val cookies = CookieManager.getInstance()
            suspendCancellableCoroutine { continuation ->
                cookies.removeAllCookies {
                    cookies.flush()
                    if (continuation.isActive) continuation.resume(Unit)
                }
            }
            WebStorage.getInstance().deleteAllData()
        }
    }
}

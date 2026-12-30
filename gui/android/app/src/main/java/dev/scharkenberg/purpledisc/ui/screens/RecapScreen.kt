package dev.scharkenberg.purpledisc.ui.screens

import android.annotation.SuppressLint
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.os.Handler
import android.os.Looper
import android.util.Base64
import android.view.HapticFeedbackConstants
import android.view.ViewGroup
import android.util.Log
import android.webkit.ConsoleMessage
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.webkit.WebChromeClient
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.Text
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.FileProvider
import androidx.core.view.doOnLayout
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.File
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Deezer's own web pages, full screen, with the bridge Deezer's app gives them (window.Android):
 * the music quizzes ([kind] "quiz", [id] a playlist or "") and the AI playlist ("aiplaylist"). The
 * bridge closes, opens a link in the app, likes, shares a link or a picture, plays the page's
 * sounds, gives a tap's feel and shows its loading state. The session reaches the page as
 * Deezer's arl cookie; playback pauses while a quiz shows and resumes after.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun RecapScreen(kind: String, id: String, onClose: () -> Unit, onNavigate: (String) -> Unit) {
    val context = LocalContext.current
    val lang = LocalConfiguration.current.locales[0].toLanguageTag()
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    val scope = rememberCoroutineScope()
    var reload by remember { mutableIntStateOf(0) }
    val page by produceState<Load<String>>(Load.Loading, reload) {
        value = Load.Ready(Engine.webPage(kind, id, lang, dark))
    }
    var loading by remember { mutableStateOf(true) }
    var failed by remember { mutableStateOf(false) }
    var web by remember { mutableStateOf<WebView?>(null) }
    val audio = remember { mutableStateOf<MediaPlayer?>(null) }
    fun releaseAudio() = audio.value?.let { it.release(); audio.value = null }
    // Playback pauses once there is a story to show, and resumes when the screen goes.
    var paused by remember { mutableStateOf(false) }
    LaunchedEffect(page) {
        if (!paused && kind != "aiplaylist" && (page as? Load.Ready)?.value?.isNotEmpty() == true) {
            paused = true
            Engine.recapOpenedAsync() // may ask a Connect device: off the main thread
        }
    }
    DisposableEffect(Unit) {
        onDispose {
            releaseAudio()
            if (paused) Engine.recapClosedAsync()
        }
    }
    // Home or a call: the story's sound and the page's timers stop, and go on when it is back.
    androidx.lifecycle.compose.LifecycleEventEffect(androidx.lifecycle.Lifecycle.Event.ON_STOP) {
        runCatching { audio.value?.takeIf { it.isPlaying }?.pause() }
        web?.onPause()
    }
    androidx.lifecycle.compose.LifecycleEventEffect(androidx.lifecycle.Lifecycle.Event.ON_START) {
        web?.onResume()
    }
    BackHandler { web?.takeIf { it.canGoBack() }?.goBack() ?: onClose() }

    // The page's calls arrive on a binder thread; each runs on the main one.
    val main = remember { Handler(Looper.getMainLooper()) }
    // The bridge answers the story's own page only: the main frame's host as its last load started.
    val onStory = remember { AtomicBoolean(false) }
    val bridge = remember {
        object {
            var soundGen = 0 // the latest playAudio or stopAudio, on the main thread
            @JavascriptInterface fun closeScreen() { if (onStory.get()) main.post(onClose) }
            @JavascriptInterface fun openDeepLink(link: String) {
                if (!onStory.get()) return
                val (kind, id) = Engine.parseLink(link) ?: return
                main.post {
                    when (kind) {
                        "album" -> onNavigate(Routes.album(id, ""))
                        "artist" -> onNavigate(Routes.artist(id, ""))
                        "playlist" -> onNavigate(Routes.playlist(id, ""))
                        "podcast" -> onNavigate(Routes.podcast(id, ""))
                        else -> scope.launch { Engine.playItem(kind, id, 0) }
                    }
                }
            }
            @JavascriptInterface fun setContentAsFavorite(link: String) { if (onStory.get()) scope.launch { Engine.favoriteLink(link) } }
            @JavascriptInterface fun share(link: String) { if (onStory.get()) main.post { shareText(context, link) } }
            @JavascriptInterface fun shareImage(json: String) {
                if (!onStory.get()) return
                val o = runCatching { JSONObject(json) }.getOrNull() ?: return
                val png = o.optString("image").substringAfter("base64,", "").takeIf { it.isNotEmpty() } ?: return
                val dir = File(context.cacheDir, "shared").apply { mkdirs() }
                val file = File(dir, "my-deezer-$kind.png").apply { writeBytes(Base64.decode(png, Base64.DEFAULT)) }
                val uri = FileProvider.getUriForFile(context, context.packageName + ".files", file)
                val send = Intent(Intent.ACTION_SEND).setType("image/png").putExtra(Intent.EXTRA_STREAM, uri)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                o.optString("link").takeIf { it.isNotEmpty() }?.let { send.putExtra(Intent.EXTRA_TEXT, it) }
                main.post { context.startActivity(Intent.createChooser(send, null)) }
            }
            // The story's sounds while the music is paused: a URL, or a track id ("internal"),
            // which plays as its preview (Engine.recapSound). A sound that does not load is silence.
            @JavascriptInterface fun playAudio(json: String) {
                if (!onStory.get()) return
                val content = runCatching { JSONObject(json).optString("content") }.getOrNull()?.takeIf { it.isNotEmpty() } ?: return
                main.post {
                    val gen = ++soundGen
                    scope.launch {
                        val url = Engine.recapSound(content).takeIf { it.isNotEmpty() } ?: return@launch
                        if (gen != soundGen) return@launch // stopped or replaced meanwhile
                        releaseAudio()
                        audio.value = runCatching {
                            MediaPlayer().apply {
                                setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build())
                                setOnErrorListener { _, _, _ -> true }
                                setDataSource(url)
                                setOnPreparedListener { it.start() }
                                prepareAsync()
                            }
                        }.getOrNull()
                    }
                }
            }
            @JavascriptInterface fun stopAudio() { main.post { soundGen++; releaseAudio() } }
            @JavascriptInterface fun muteAudio(json: String) {
                val muted = runCatching { JSONObject(json).optBoolean("isMuted") }.getOrDefault(false)
                main.post { audio.value?.setVolume(if (muted) 0f else 1f, if (muted) 0f else 1f) }
            }
            @JavascriptInterface fun launchHapticFeedback(json: String) {
                main.post { web?.performHapticFeedback(HapticFeedbackConstants.CONTEXT_CLICK) }
            }
            @JavascriptInterface fun stopHapticFeedback() {}
            @JavascriptInterface fun updateViewState(json: String) {
                val state = runCatching { JSONObject(json).optString("state") }.getOrDefault("")
                main.post { // the page says "loading", "success" or "error"
                    loading = state.equals("loading", ignoreCase = true)
                    failed = state.equals("error", ignoreCase = true)
                }
            }
            @JavascriptInterface fun onMostVisibleSectionChanged(json: String) {}
            // Calls of Deezer's other stories (a reveal, shared stats): answered, as a missing one
            // makes the page's bridge throw.
            @JavascriptInterface fun onRevealCompleted() {}
            @JavascriptInterface fun shareStats(json: String) {}
            @JavascriptInterface fun onPageChanged() {}
            // Deezer's casting of the story to a TV: not offered, as in the app's other pages.
            @JavascriptInterface fun showCastIcon() {}
            @JavascriptInterface fun hideCastIcon() {}
            @JavascriptInterface fun openCastDialog() {}
            @JavascriptInterface fun sendCastMessage(json: String) {}
        }
    }

    // The page's own error (or a failed load) shows as the app's, with Retry.
    val shown = if (failed) Load.Failed else page
    Box(Modifier.fillMaxSize().background(if (dark) Color.Black else Color.White).safeDrawingPadding()) {
        LoadView(shown, { failed = false; loading = true; reload++ }, Icons.Filled.AutoAwesome,
            stringResource(R.string.web_none), isEmpty = { it.isEmpty() }) { url ->
          Box(Modifier.fillMaxSize()) {
            AndroidView(
                modifier = Modifier.fillMaxSize(),
                factory = { ctx ->
                    Prefs(ctx).loadArl()?.let { arl ->
                        CookieManager.getInstance().setCookie("https://www.deezer.com", "arl=$arl; Domain=.deezer.com; Path=/; Secure; HttpOnly")
                    }
                    WebView(ctx).apply {
                        // Match parent, not Compose's default wrap content: a WebView whose height wraps
                        // its content gives the page a viewport 0 high (100vh is 0), and the story, sized
                        // in vh, has no height to draw in.
                        layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                        settings.javaScriptEnabled = true
                        settings.domStorageEnabled = true
                        settings.mediaPlaybackRequiresUserGesture = false
                        settings.textZoom = 100
                        // Not fully transparent, as Deezer's app has it: a WebView with a fully
                        // transparent background can leave the story's canvas undrawn.
                        setBackgroundColor(android.graphics.Color.argb(1, 0, 0, 0))
                        // The page's errors in the log (adb logcat -s PurpleDiscRecap), for a story that stays blank.
                        webChromeClient = object : WebChromeClient() {
                            override fun onConsoleMessage(m: ConsoleMessage): Boolean {
                                if (m.messageLevel() == ConsoleMessage.MessageLevel.ERROR)
                                    Log.w("PurpleDiscRecap", "${m.message()} (${m.sourceId().substringAfterLast('/')}:${m.lineNumber()})")
                                return true
                            }
                        }
                        addJavascriptInterface(bridge, "Android")
                        val storyHost = Uri.parse(url).host
                        webViewClient = object : WebViewClient() {
                            // The story stays on its own host; a link elsewhere opens outside the app.
                            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                                val u = request.url
                                if (u.host == storyHost || u.scheme == "about") return false
                                if (!request.isForMainFrame) return true // a frame of another host gets no bridge
                                if (u.scheme == "http" || u.scheme == "https")
                                    runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, u)) }
                                return true
                            }
                            // The bridge reaches every frame: a frame's document from another host is refused.
                            override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
                                val dest = request.requestHeaders.entries.firstOrNull { it.key.equals("Sec-Fetch-Dest", true) }?.value
                                if ((dest == "iframe" || dest == "frame") && request.url.host != storyHost)
                                    return WebResourceResponse("text/plain", "utf-8", 403, "Forbidden", emptyMap(), null)
                                // The page's trackers get nothing (PageTrackers).
                                return dev.scharkenberg.purpledisc.ui.PageTrackers.intercept(context.filesDir, request)
                            }
                            override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
                                onStory.set(Uri.parse(url).host == storyHost)
                            }
                            override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                                if (request.isForMainFrame) failed = true
                            }
                            override fun onPageFinished(view: WebView, url: String) { loading = false }
                        }
                        // Loaded once laid out: the page sizes its animation to the window it starts in.
                        doOnLayout { loadUrl(url) }
                        web = this
                    }
                },
                onRelease = { it.destroy(); if (web === it) web = null },
            )
            if (loading) CircularProgressIndicator(Modifier.align(Alignment.Center))
          }
        }
    }
}

/** The Library's My Deezer Year banner, while Deezer has a story and it was not closed this year. */
@Composable
fun RecapBanner(onOpen: () -> Unit) {
    var shown by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { shown = Engine.recapBanner() }
    if (!shown) return
    ElevatedCard(onClick = onOpen, modifier = Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s)) {
        Row(Modifier.padding(start = Space.l, top = Space.m, bottom = Space.m), verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Filled.AutoAwesome, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
            Column(Modifier.weight(1f).padding(start = Space.m)) {
                Text(stringResource(R.string.recap_title), style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.recap_banner), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            IconButton(onClick = { Engine.dismissRecapBanner(); shown = false }) {
                Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.action_close))
            }
        }
    }
}

/** The Stats page's row, "My Deezer Year <year>", always there: it opens the story while Deezer
 * has one, else says it is not available. */
@Composable
fun RecapEntry(onOpen: () -> Unit) {
    val available by produceState(false) { value = Engine.recapAvailable() }
    ListItem(
        modifier = if (available) Modifier.clickable(onClick = onOpen) else Modifier,
        leadingContent = { Icon(Icons.Filled.AutoAwesome, contentDescription = null, tint = MaterialTheme.colorScheme.primary) },
        supportingContent = { Text(stringResource(if (available) R.string.recap_entry_text else R.string.recap_unavailable)) },
    ) { Text(stringResource(R.string.recap_entry_title, Engine.recapYear().toString())) }
}

private fun shareText(context: android.content.Context, text: String) {
    if (text.isBlank()) return
    context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null))
}


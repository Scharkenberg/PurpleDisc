package dev.scharkenberg.purpledisc.ui

import android.net.Uri
import android.util.Log
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import dev.scharkenberg.purpledisc.BuildConfig
import java.io.ByteArrayInputStream
import java.io.File

/**
 * Keeps Deezer's own pages in the app (the sign-in page, the recap and the other embedded pages)
 * from reaching advertising, analytics, A/B testing and survey services. Decided by what a request
 * is, not only by its host, so that no sign-in breaks: a page the user goes to (a main-frame
 * navigation) is never stopped, and of Facebook only the pixel (`fbevents.js`, its signals
 * config) and its measurement endpoint (`/tr`) are, not the login SDK or the sign-in pages. The
 * hosts listed are ones no provider's sign-in (email, Google, Apple, Facebook) uses. A request
 * that cannot be told apart from a sign-in is let through.
 */
object PageTrackers {
    private val hosts = listOf(
        // Google advertising and analytics (Google's sign-in is accounts.google.com and gstatic)
        "googlesyndication.com", "googletagmanager.com", "googletagservices.com",
        "google-analytics.com", "analytics.google.com", "googleadservices.com", "doubleclick.net",
        // analytics pipelines and in-page surveys
        "segment.com", "segment.io", "segmentapis.com", "survicate.com", "survicate-cdn.com",
        // A/B testing, ad and measurement networks
        "kameleoon.io", "kameleoon.eu", "bat.bing.com", "analytics.tiktok.com", "criteo.com", "criteo.net",
        "adnxs.com", "amazon-adsystem.com", "scorecardresearch.com", "hotjar.com",
    )

    /** Whether [url], asked by a page (not navigated to: [mainFrame] false), is a tracker. */
    fun blocked(url: Uri, mainFrame: Boolean): Boolean {
        if (mainFrame) return false
        val h = url.host?.lowercase()?.trimEnd('.') ?: return false
        val path = url.encodedPath.orEmpty()
        if (h == "connect.facebook.net") return path.endsWith("/fbevents.js") || path.contains("/signals/")
        if (h == "facebook.com" || h.endsWith(".facebook.com")) return path == "/tr" || path.startsWith("/tr/")
        return hosts.any { h == it || h.endsWith(".$it") }
    }

    /**
     * The answer for [request]: an empty response for a tracker, null to let it load. Debug builds
     * log each host a page asks for ("PurpleDiscHosts"), for measuring what a page reaches; a file
     * `no-tracker-block` in the app's files folder turns the blocking off there for a run.
     */
    fun intercept(filesDir: File, request: WebResourceRequest): WebResourceResponse? {
        val block = blocked(request.url, request.isForMainFrame) &&
            !(BuildConfig.DEBUG && File(filesDir, "no-tracker-block").exists())
        if (BuildConfig.DEBUG) Log.d("PurpleDiscHosts", (if (block) "blocked " else "asked ") + request.url.host + request.url.encodedPath)
        return if (block) WebResourceResponse("text/plain", "utf-8", 204, "No Content", emptyMap(), ByteArrayInputStream(ByteArray(0))) else null
    }
}

package dev.scharkenberg.purpledisc.tv

import android.annotation.SuppressLint
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.ui.components.LogoMark
import dev.scharkenberg.purpledisc.ui.screens.readArl
import dev.scharkenberg.purpledisc.ui.theme.DeezerPurple

private const val LOGIN_URL = "https://www.deezer.com/login"

/**
 * Android TV sign-in. Primary path is an embedded Deezer login page — you log in
 * with your real account and the `arl` session cookie is captured automatically,
 * no token to type on a remote. A "paste ARL" fallback stays for headless setups.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
// onArl's auto = true when the ARL was captured from the WebView cookie jar
// rather than typed, so a token that already failed isn't retried in a loop.
fun TvLoginScreen(busy: Boolean, error: String?, onArl: (arl: String, auto: Boolean) -> Unit) {
    var manual by rememberSaveable { mutableStateOf(false) }
    // Back leaves the ARL page for the web sign-in, and on the web sign-in goes back a step
    // there, so another way to sign in can be chosen; only at its start does it leave the app.
    androidx.activity.compose.BackHandler(enabled = manual) { manual = false }
    var web by remember { mutableStateOf<WebView?>(null) }
    var webBack by remember { mutableStateOf(false) }
    androidx.activity.compose.BackHandler(enabled = !manual && webBack) { web?.goBack() }

    Column(Modifier.fillMaxSize().background(TvPalette.Ink).padding(horizontal = TvSpace.safeH, vertical = TvSpace.safeV), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            LogoMark(null, Modifier.size(32.dp))
            Text(stringResource(R.string.app_name), style = MaterialTheme.typography.headlineSmall, color = TvPalette.Text)
            Text(
                if (manual) stringResource(R.string.tv_login_manual_prompt) else stringResource(R.string.tv_login_web_prompt),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.weight(1f))
            if (busy) CircularProgressIndicator(color = DeezerPurple)
        }
        if (error != null) {
            Text(error, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
        }

        if (manual) {
            TvManualArl(busy = busy, onArl = { onArl(it, false) }, onBack = { manual = false })
        } else {
            Box(Modifier.fillMaxWidth().weight(1f)) {
                AndroidView(
                    modifier = Modifier.fillMaxSize(),
                    factory = { ctx ->
                        CookieManager.getInstance().setAcceptCookie(true)
                        WebView(ctx).apply {
                            web = this
                            // The full size, not wrap_content: a web view sized to its content gives the page 0 for
                            // 100vh, and the cookie notice (max-height: calc(100vh - 32px)) showed only its title.
                            layoutParams = android.view.ViewGroup.LayoutParams(android.view.ViewGroup.LayoutParams.MATCH_PARENT, android.view.ViewGroup.LayoutParams.MATCH_PARENT)
                            CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
                            settings.javaScriptEnabled = true
                            settings.domStorageEnabled = true
                            isFocusable = true
                            isFocusableInTouchMode = true
                            webViewClient = object : WebViewClient() {
                                // Back goes back through the sign-in page's own steps first.
                                override fun doUpdateVisitedHistory(view: WebView?, url: String?, isReload: Boolean) {
                                    super.doUpdateVisitedHistory(view, url, isReload)
                                    webBack = view?.canGoBack() == true
                                }
                                // The page's trackers get nothing; sign-in works as before (PageTrackers).
                                override fun shouldInterceptRequest(view: WebView?, request: android.webkit.WebResourceRequest?): android.webkit.WebResourceResponse? =
                                    request?.let { r -> view?.context?.let { dev.scharkenberg.purpledisc.ui.PageTrackers.intercept(it.filesDir, r) } }
                                // Redirect chains fire onPageFinished repeatedly;
                                // submit each captured token at most once.
                                private var sent: String? = null
                                override fun onPageFinished(view: WebView?, url: String?) {
                                    super.onPageFinished(view, url)
                                    CookieManager.getInstance().flush()
                                    readArl()?.let {
                                        if (it != sent) {
                                            sent = it
                                            onArl(it, true)
                                        }
                                    }
                                }
                            }
                            loadUrl(LOGIN_URL)
                            requestFocus()
                        }
                    },
                    onRelease = {
                        it.stopLoading()
                        it.loadUrl("about:blank")
                        (it.parent as? android.view.ViewGroup)?.removeView(it)
                        it.removeAllViews()
                        it.destroy()
                    },
                )
            }
            TvButton(
                label = stringResource(R.string.tv_login_paste_instead),
                onClick = { manual = true },
            )
        }
    }
}

@Composable
private fun TvManualArl(busy: Boolean, onArl: (String) -> Unit, onBack: () -> Unit) {
    // Never put a bearer credential into Compose's saved-state Bundle.
    var arl by remember { mutableStateOf("") }
    Column(
        Modifier.fillMaxWidth().fillMaxHeight(),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        OutlinedTextField(
            value = arl,
            onValueChange = { arl = it },
            label = { Text("ARL") },
            singleLine = true,
            enabled = !busy,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false),
            visualTransformation = PasswordVisualTransformation(),
            modifier = Modifier.width(720.dp),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            TvButton(
                label = if (busy) stringResource(R.string.tv_login_signing_in) else stringResource(R.string.action_login),
                onClick = { if (arl.isNotBlank()) onArl(arl.trim()) },
            )
            TvButton(
                label = stringResource(R.string.tv_login_use_web),
                onClick = onBack,
            )
        }
        Text(
            stringResource(R.string.tv_login_manual_help),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Start,
        )
    }
}

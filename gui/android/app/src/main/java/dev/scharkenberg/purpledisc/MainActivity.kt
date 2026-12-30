package dev.scharkenberg.purpledisc

import android.Manifest
import android.content.pm.PackageManager
import android.graphics.drawable.ColorDrawable
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.viewmodel.compose.viewModel
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.ui.LocalFoldState
import dev.scharkenberg.purpledisc.ui.rememberFoldState
import dev.scharkenberg.purpledisc.ui.theme.LocalMaterialYou
import dev.scharkenberg.purpledisc.ui.theme.MaterialYouState
import dev.scharkenberg.purpledisc.ui.theme.PurpleDiscTheme
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.player.VoicePlay
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.first
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.ViewModelProvider
import android.content.Intent

class MainActivity : ComponentActivity() {
    private val permission = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    /**
     * Asks for [name] when it first matters: the media notification's at the first play
     * (Android 13+), the local network's when Connect or the Connect host is used (Android 17+).
     */
    fun ask(name: String) {
        val since = if (name == Manifest.permission.POST_NOTIFICATIONS) 33 else 37
        if (Build.VERSION.SDK_INT >= since && checkSelfPermission(name) != PackageManager.PERMISSION_GRANTED) permission.launch(name)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (VoicePlay.handle(this, intent)) return
        ViewModelProvider(this)[AppViewModel::class.java].shortcut = intent.action
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        // The system bars follow the theme (set again below when the Settings choose one).
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        // A per-app language picked in the system settings recreates this Activity with it.
        PurpleDiscApplication.followLanguage(resources.configuration.locales[0].toLanguageTag())
        // The theme's circle is for the starting window only, never behind a page.
        window.setBackgroundDrawable(ColorDrawable(getColor(R.color.window_background)))
        val prefs = Prefs(this)
        val launchMark = prefs.launchMark
        // Kept by the system for the next cold start.
        if (Build.VERSION.SDK_INT >= 33) {
            splashScreen.setSplashScreenTheme(if (launchMark) R.style.Theme_PurpleDisc else R.style.Theme_PurpleDisc_NoSplash)
        }
        val player = (application as PurpleDiscApplication).player
        if (savedInstanceState == null && !VoicePlay.handle(this, intent)) ViewModelProvider(this)[AppViewModel::class.java].shortcut = intent?.action
        lifecycleScope.launch {
            player.state.first { it.isPlaying }
            ask(Manifest.permission.POST_NOTIFICATIONS)
        }
        lifecycleScope.launch {
            Engine.connectActive.first { it }
            ask(Manifest.permission.ACCESS_LOCAL_NETWORK)
        }
        setContent {
            // Opt-in Material You: read the saved choice, and let the Settings
            // switch flip it live (updates the pref + this state → theme recomposes).
            var dynamicColor by remember { mutableStateOf(prefs.materialYou) }
            var theme by remember { mutableStateOf(prefs.theme) }
            val systemDark = isSystemInDarkTheme()
            val dark = when (theme) { 1 -> false; 2 -> true; else -> systemDark }
            // The bars' icons follow the app's theme, which may differ from the system's: dark
            // icons on a light app under a dark system, and the other way round.
            androidx.compose.runtime.LaunchedEffect(dark) {
                enableEdgeToEdge(
                    statusBarStyle = androidx.activity.SystemBarStyle.auto(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT) { dark },
                    navigationBarStyle = androidx.activity.SystemBarStyle.auto(
                        android.graphics.Color.argb(0xe6, 0xFF, 0xFF, 0xFF), android.graphics.Color.argb(0x80, 0x1b, 0x1b, 0x1b)) { dark },
                )
            }
            PurpleDiscTheme(dynamicColor = dynamicColor, dark = dark) {
                Surface(
                    modifier = Modifier.fillMaxSize(),
                    color = MaterialTheme.colorScheme.background,
                ) {
                    val vm: AppViewModel = viewModel()
                    // Kept across recompositions: the window-layout flow emits again each time the
                    // app returns to the foreground, and a new value of a static local would redraw
                    // the whole app.
                    val materialYou = remember(dynamicColor, theme) {
                        MaterialYouState(
                            enabled = dynamicColor,
                            set = { v ->
                                prefs.materialYou = v
                                dynamicColor = v
                            },
                            theme = theme,
                            setTheme = { t ->
                                prefs.theme = t
                                theme = t
                            },
                        )
                    }
                    // Foldable posture (tabletop/book) drives the optional split
                    // layouts; flat devices keep the classic single-pane UI.
                    CompositionLocalProvider(
                        LocalFoldState provides rememberFoldState(this),
                        LocalMaterialYou provides materialYou,
                    ) {
                        PurpleDiscApp(vm, launchMark)
                    }
                }
            }
        }
    }
}

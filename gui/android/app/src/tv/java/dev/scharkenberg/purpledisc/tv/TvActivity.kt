package dev.scharkenberg.purpledisc.tv

import android.Manifest
import android.content.pm.PackageManager
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.lifecycle.viewmodel.compose.viewModel
import android.content.Intent
import android.view.KeyEvent
import dev.scharkenberg.purpledisc.AppViewModel
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.player.VoicePlay
import dev.scharkenberg.purpledisc.ui.theme.PurpleDiscTheme

/**
 * Android TV entry point. Reuses the shared [AppViewModel] / engine / player and
 * renders a D-pad-driven, 10-foot Compose UI ([TvApp]) instead of the touch app.
 */
class TvActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        // The TV app is always dark.
        enableEdgeToEdge(SystemBarStyle.dark(Color.TRANSPARENT), SystemBarStyle.dark(Color.TRANSPARENT))
        super.onCreate(savedInstanceState)
        // Android 17+: Purple Disc Connect discovery and the Connect host need it.
        if (Build.VERSION.SDK_INT >= 37 &&
            checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK) != PackageManager.PERMISSION_GRANTED
        ) {
            registerForActivityResult(ActivityResultContracts.RequestPermission()) {}
                .launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
        }
        if (savedInstanceState == null && !VoicePlay.handle(this, intent)) TvChannel.handle(this, intent)
        setContent {
            PurpleDiscTheme(dynamicColor = false, dark = true, tv = true) {
                val vm: AppViewModel = viewModel()
                TvApp(vm)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (!VoicePlay.handle(this, intent)) TvChannel.handle(this, intent)
    }

    // The home screen's row follows what was played here.
    override fun onStop() {
        super.onStop()
        TvChannel.refresh(this)
    }

    // The remote's channel keys step through the queue and its fast-forward and rewind keys seek,
    // on every page.
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        val player = (application as PurpleDiscApplication).player
        val action: (() -> Unit)? = when (event.keyCode) {
            KeyEvent.KEYCODE_CHANNEL_UP -> player::next
            KeyEvent.KEYCODE_CHANNEL_DOWN -> player::prev
            KeyEvent.KEYCODE_MEDIA_FAST_FORWARD -> { { player.seek(player.progress.value.positionMs + SEEK_STEP_MS) } }
            KeyEvent.KEYCODE_MEDIA_REWIND -> { { player.seek((player.progress.value.positionMs - SEEK_STEP_MS).coerceAtLeast(0)) } }
            else -> null
        }
        if (action == null) return super.dispatchKeyEvent(event)
        if (event.action == KeyEvent.ACTION_DOWN) action()
        return true
    }

    private companion object {
        const val SEEK_STEP_MS = 10_000L
    }
}

package dev.scharkenberg.purpledisc.player

import android.os.SystemClock
import android.service.dreams.DreamService
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ComposeView
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.setViewTreeLifecycleOwner
import androidx.savedstate.SavedStateRegistry
import androidx.savedstate.SavedStateRegistryController
import androidx.savedstate.SavedStateRegistryOwner
import androidx.savedstate.setViewTreeSavedStateRegistryOwner
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.LyricLine
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.CoverTheme
import dev.scharkenberg.purpledisc.ui.screens.activeLine
import dev.scharkenberg.purpledisc.ui.theme.PurpleDiscTheme
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.delay
import kotlin.random.Random

/**
 * The screensaver (TV, and a phone on its charger): the playing track's cover on its colour,
 * its title and the synced lyric line of the moment. The block moves to another spot once a
 * minute so nothing burns in, and it draws only when the line, the track or the spot changes.
 */
class LyricsDream : DreamService(), LifecycleOwner, SavedStateRegistryOwner {
    private val registry = LifecycleRegistry(this)
    private val saved = SavedStateRegistryController.create(this)
    override val lifecycle: Lifecycle get() = registry
    override val savedStateRegistry: SavedStateRegistry get() = saved.savedStateRegistry

    override fun onCreate() {
        super.onCreate()
        saved.performRestore(null)
        registry.currentState = Lifecycle.State.CREATED
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        isInteractive = false
        isFullscreen = true
        val player = (application as PurpleDiscApplication).player
        setContentView(ComposeView(this).apply {
            setViewTreeLifecycleOwner(this@LyricsDream)
            setViewTreeSavedStateRegistryOwner(this@LyricsDream)
            setContent { PurpleDiscTheme(dynamicColor = false, dark = true) { DreamContent(player) } }
        })
    }

    override fun onDreamingStarted() {
        super.onDreamingStarted()
        registry.currentState = Lifecycle.State.RESUMED
    }

    override fun onDreamingStopped() {
        registry.currentState = Lifecycle.State.CREATED
        super.onDreamingStopped()
    }

    override fun onDetachedFromWindow() {
        registry.currentState = Lifecycle.State.DESTROYED
        super.onDetachedFromWindow()
    }
}

private const val MOVE_EVERY_MS = 60_000L
private const val MOVE_MS = 2_000
private val COVER = 240.dp

@Composable
private fun DreamContent(player: PlayerController) {
    val state by player.state.collectAsStateWithLifecycle()
    val progress by player.progress.collectAsStateWithLifecycle()
    val track = state.current
    val lines by produceState(emptyList<LyricLine>(), track?.id) {
        value = track?.takeIf { !it.isEpisode }?.let { Engine.lyricsOrNull(it.id)?.lines }.orEmpty()
    }
    // The line of the moment, from the last position read and the time since: it wakes for the
    // next line only, not on a timer.
    var line by remember { mutableIntStateOf(-1) }
    LaunchedEffect(lines, state.isPlaying, progress.positionMs) {
        val base = progress.positionMs
        val at = SystemClock.elapsedRealtime()
        while (true) {
            val pos = base + if (state.isPlaying) SystemClock.elapsedRealtime() - at else 0L
            line = activeLine(lines, pos)
            val next = lines.getOrNull(line + 1)
            if (!state.isPlaying || next == null) break
            delay((next.timeMs - pos).coerceAtLeast(50))
        }
    }
    var spot by remember { mutableStateOf(0.5f to 0.5f) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(MOVE_EVERY_MS)
            spot = Random.nextFloat() to Random.nextFloat()
        }
    }
    if (track == null) {
        Box(Modifier.fillMaxSize()) // nothing playing: a dark screen
        return
    }
    CoverTheme(track.artworkUrl) {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val blockW = 560.dp
            val blockH = 520.dp
            val x by animateDpAsState((maxWidth - blockW).coerceAtLeast(0.dp) * spot.first, tween(MOVE_MS), label = "x")
            val y by animateDpAsState((maxHeight - blockH).coerceAtLeast(0.dp) * spot.second, tween(MOVE_MS), label = "y")
            Column(Modifier.offset { IntOffset(x.roundToPx(), y.roundToPx()) }.widthIn(max = blockW), verticalArrangement = Arrangement.spacedBy(Space.m)) {
                Artwork(track.artworkUrl, Modifier.size(COVER), MaterialTheme.shapes.medium, shown = COVER)
                Text(track.name, style = MaterialTheme.typography.headlineSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(track.artistLine, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                lines.getOrNull(line)?.let { l ->
                    Text(l.text.ifBlank { "♪" }, style = MaterialTheme.typography.headlineMedium, maxLines = 3)
                    if (l.latin.isNotBlank()) Text(l.latin, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2)
                }
            }
        }
    }
}

package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material3.Icon
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size as GeoSize
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.util.lerp
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.heartKey
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.theme.Motion
import dev.scharkenberg.purpledisc.ui.theme.Move
import kotlinx.coroutines.launch
import android.provider.Settings
import androidx.compose.ui.platform.LocalContext
import androidx.compose.runtime.compositionLocalOf
import kotlinx.coroutines.CoroutineScope
import androidx.compose.animation.core.AnimationVector1D

/** A like's pop: [play] runs it; [t] goes 0 to 1 over it (1 at rest), [scale] is the glyph's. */
class HeartPop(private val burst: Animatable<Float, AnimationVector1D>, private val scope: CoroutineScope) {
    val t: Float get() = burst.value
    val scale: Float get() = t.let { if (it < 0.5f) lerp(0.6f, 1.25f, it / 0.5f) else lerp(1.25f, 1f, (it - 0.5f) / 0.5f) }
    fun play() {
        scope.launch { burst.snapTo(0f); burst.animateTo(1f, tween(Motion.LIKE, easing = LinearEasing)) }
    }
}

@Composable
fun rememberHeartPop(): HeartPop {
    val scope = rememberCoroutineScope()
    return remember { HeartPop(Animatable(1f), scope) }
}

/**
 * The one heart glyph: filled in [onTint] while [on], an outline in [tint]; [pop] scales it (read
 * in the draw phase). Every heart in the app draws it.
 */
@Composable
fun HeartIcon(
    on: Boolean,
    modifier: Modifier = Modifier,
    tint: Color = MaterialTheme.colorScheme.onSurfaceVariant,
    onTint: Color = MaterialTheme.colorScheme.primary,
    pop: HeartPop? = null,
    contentDescription: String? = stringResource(if (on) R.string.menu_unlike else R.string.cd_like),
) {
    Icon(
        if (on) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
        contentDescription = contentDescription,
        tint = if (on) onTint else tint,
        modifier = if (pop == null) modifier else modifier.graphicsLayer {
            scaleX = pop.scale
            scaleY = pop.scale
        },
    )
}

/**
 * A heart: filled in the accent color while [on]. A like (not an unlike) pops it, sends one ring
 * out of it and ticks the haptics; an unlike ticks them only. [tint] colors the empty heart.
 */
@Composable
fun HeartButton(on: Boolean, onToggle: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, tint: Color? = null) {
    val pop = rememberHeartPop()
    val ring = MaterialTheme.colorScheme.primary
    val interaction = remember { MutableInteractionSource() }
    val haptic = LocalHapticFeedback.current
    IconToggleButton(
        checked = on,
        enabled = enabled,
        onCheckedChange = {
            haptic.performHapticFeedback(if (it) HapticFeedbackType.ToggleOn else HapticFeedbackType.ToggleOff)
            if (it) pop.play()
            onToggle()
        },
        modifier = modifier.pressScale(interaction).drawBehind {
            val t = pop.t
            if (t < 1f) drawCircle(ring, size.minDimension / 2 * lerp(0.5f, 1.5f, t), alpha = 1f - t, style = Stroke(Move.ring.toPx()))
        },
        interactionSource = interaction,
    ) {
        HeartIcon(on, tint = tint ?: MaterialTheme.colorScheme.onSurfaceVariant, pop = pop)
    }
}

/**
 * The favorites set ([Favorites.ids]), collected once by each shell: every heart reads it here,
 * so a row reads one composition local, not a flow of its own.
 */
val LocalFavoriteKeys = compositionLocalOf { emptySet<String>() }

/** A track's heart; none for an episode. */
@Composable
fun TrackHeart(track: Track, player: PlayerController, modifier: Modifier = Modifier, tint: Color? = null) {
    if (track.isEpisode || track.id.isBlank()) return
    // A playing station's heart likes its song; none while the engine knows no track for it.
    val key = track.heartKey ?: return
    HeartButton(key in LocalFavoriteKeys.current, { player.toggleFavorite(track) }, modifier, enabled = !LocalOfflineMode.current, tint = tint)
}

/** An album's, artist's, playlist's or podcast's heart ([kind] "album", ...). */
@Composable
fun FavoriteHeart(kind: String, id: String, modifier: Modifier = Modifier, tint: Color? = null) {
    if (id.isBlank()) return
    val scope = rememberCoroutineScope()
    HeartButton(Favorites.key(kind, id) in LocalFavoriteKeys.current, { scope.launch { Favorites.toggle(kind, id) } }, modifier, enabled = !LocalOfflineMode.current, tint = tint)
}

/**
 * The playing row's mark: three bars that bounce while [playing] and rest while paused or with
 * the system's animations off. The heights are read in the draw phase only: a frame redraws the
 * bars, it does not recompose them; paused, no animation runs at all.
 */
@Composable
fun PlayingBars(playing: Boolean, modifier: Modifier = Modifier, color: Color = MaterialTheme.colorScheme.primary) {
    val resolver = LocalContext.current.contentResolver
    val animate = remember { Settings.Global.getFloat(resolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) != 0f }
    if (playing && animate) BouncingBars(modifier, color) else RestingBars(modifier, color)
}

private val restHeights = floatArrayOf(0.45f, 0.7f, 0.45f)

@Composable
private fun RestingBars(modifier: Modifier, color: Color) {
    Canvas(modifier.size(14.dp)) { drawBars(color) { restHeights[it] } }
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawBars(color: Color, height: (Int) -> Float) {
    val w = size.width / 5
    for (i in 0 until 3) {
        val h = size.height * height(i)
        drawRoundRect(color, Offset(i * 2 * w, size.height - h), GeoSize(w, h), CornerRadius(w / 2))
    }
}

// A few beats when a track starts or resumes, then at rest: bouncing on would redraw the screen at
// its full rate for the whole track.
@Composable
private fun BouncingBars(modifier: Modifier, color: Color) {
    val heights = remember { List(3) { Animatable(restHeights[it]) } }
    LaunchedEffect(Unit) {
        heights.forEachIndexed { i, height ->
            val period = Motion.BARS + i * Motion.BARS_STEP
            launch {
                repeat(BEATS) {
                    height.animateTo(
                        0.3f,
                        keyframes {
                            durationMillis = period
                            1f at period * 35 / 100
                            0.5f at period * 60 / 100
                            0.85f at period * 80 / 100
                        },
                    )
                }
                height.animateTo(restHeights[i], tween(Motion.SMALL))
            }
        }
    }
    Canvas(modifier.size(14.dp)) { drawBars(color) { heights[it].value } }
}

private const val BEATS = 4

package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.animation.SharedTransitionScope
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.derivedStateOf
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import dev.scharkenberg.purpledisc.R
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.ui.graphics.toArgb
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.ui.theme.Motion
import dev.scharkenberg.purpledisc.ui.theme.CoverFallback

/** A cover's color fading into the next track's, behind Now Playing and in the mini player. */
internal const val COVER_FADE_MS = Motion.COVER

// The cover's dominant color (the engine's), null until it is read; a new cover keeps the
// last one until its own is read, and an item with no cover has none.
@Composable
fun rememberCoverTint(url: String?): Color? {
    val tint by produceState<Color?>(null, url) {
        if (url.isNullOrBlank()) value = null else Engine.coverTint(url)?.let { value = Color(it) }
    }
    return tint
}

// The cover's color, the fallback until it is read.
@Composable
internal fun rememberCoverColor(url: String?): Color = rememberCoverTint(url) ?: CoverFallback

/**
 * The cover's color over [surface] as far as [text] keeps a contrast of 4.5:1 on it (the
 * engine's wash), following a new cover with a crossfade; [surface] until read.
 */
@Composable
fun rememberWash(url: String?, surface: Color = MaterialTheme.colorScheme.surface, text: Color = MaterialTheme.colorScheme.onSurface): Color {
    val target by produceState(surface, url, surface, text) {
        value = if (url.isNullOrBlank()) surface
        else Engine.coverWash(url, surface.toArgb(), text.toArgb())?.let { (tint, a) -> lerp(surface, Color(tint), a) } ?: surface
    }
    return animateColorAsState(target, tween(Motion.COVER), label = "wash").value
}
/** A page header on its cover's wash, fading into the surface below it. */
@Composable
fun WashedHeader(wash: Color, modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val surface = MaterialTheme.colorScheme.surface
    Box(modifier.fillMaxWidth().drawBehind { drawRect(Brush.verticalGradient(listOf(wash, surface))) }) {
        Grain(fade = 0.9f)
        content()
    }
}

/**
 * A dark scheme made of the cover's color, drawn as a deep gradient behind [content], as
 * Now Playing and the lyrics show it in light and dark mode alike (the shell turns the status bar
 * icons light over it). The color follows the track with a fade.
 */
@Composable
fun CoverTheme(url: String?, content: @Composable () -> Unit) {
    val target = rememberCoverColor(url)
    val cover = animateColorAsState(target, tween(COVER_FADE_MS), label = "cover")
    val scheme = remember(target) {
        val top = lerp(target, Color.Black, TOP_SHADE)
        val bottom = lerp(target, Color.Black, BOTTOM_SHADE)
        // A light cover (a white station logo, measured on the phone) makes a light container:
        // its text then is the dark end of the gradient, not white on near white.
        val primaryContainer = lerp(target, Color.White, 0.25f)
        val secondaryContainer = lerp(top, Color.White, 0.18f)
        fun onOf(c: Color) = if (c.luminance() > 0.4f) bottom else Color.White
        darkColorScheme(
            primary = Color.White,
            onPrimary = bottom,
            primaryContainer = primaryContainer,
            onPrimaryContainer = onOf(primaryContainer),
            secondaryContainer = secondaryContainer,
            onSecondaryContainer = onOf(secondaryContainer),
            surface = bottom,
            onSurface = Color.White,
            onSurfaceVariant = Color.White.copy(alpha = 0.72f),
            // White laid over the page, not mixed into its color: on a near-black cover a mix
            // is as dark as the page, and the chips and cards have no edge.
            surfaceContainerLow = Color.White.copy(alpha = 0.06f).compositeOver(bottom),
            surfaceContainer = Color.White.copy(alpha = 0.08f).compositeOver(bottom),
            surfaceContainerHigh = Color.White.copy(alpha = 0.12f).compositeOver(bottom),
            surfaceContainerHighest = Color.White.copy(alpha = 0.16f).compositeOver(bottom),
            outline = Color.White.copy(alpha = 0.4f),
            outlineVariant = Color.White.copy(alpha = 0.16f),
            tertiary = lerp(target, Color.White, 0.85f),
        )
    }
    MaterialTheme(colorScheme = scheme, typography = MaterialTheme.typography, shapes = MaterialTheme.shapes) {
        // The fade is read in the draw phase: it redraws the gradient, not the page.
        Box(
            Modifier.fillMaxSize().drawBehind {
                val c = cover.value
                drawRect(Brush.verticalGradient(listOf(lerp(c, Color.Black, TOP_SHADE), lerp(c, Color.Black, BOTTOM_SHADE))))
            },
        ) {
            Grain()
            content()
        }
    }
}

private const val TOP_SHADE = 0.35f
private const val BOTTOM_SHADE = 0.8f

/** A page's bar on its wash: the page's title shows in it once the header has scrolled away. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WashedBar(title: String, list: LazyListState, wash: Color, onBack: () -> Unit) {
    // TV keeps the header in view beside the tracks: a bar would hold only the back arrow.
    if (LocalTv.current) return
    val collapsed by remember(list) { derivedStateOf { list.firstVisibleItemIndex > 0 } }
    TopAppBar(
        title = {
            AnimatedVisibility(collapsed, enter = fadeIn(tween(Motion.SMALL)), exit = fadeOut(tween(Motion.SMALL))) {
                Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        },
        navigationIcon = {
            AppIconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.action_back))
            }
        },
        colors = TopAppBarDefaults.topAppBarColors(containerColor = wash, scrolledContainerColor = wash),
    )
}
/** The phone's shared-transition layout and the scope a cover shows in; none on TV. */
val LocalSharedTransition = staticCompositionLocalOf<SharedTransitionScope?> { null }
val LocalCoverScope = compositionLocalOf<AnimatedVisibilityScope?> { null }

/** The playing cover [url] as one element across the mini player and Now Playing. */
@Composable
fun Modifier.sharedCover(url: String?): Modifier {
    val shared = LocalSharedTransition.current ?: return this
    val scope = LocalCoverScope.current ?: return this
    return with(shared) { this@sharedCover.sharedElement(rememberSharedContentState("cover:$url"), scope) }
}
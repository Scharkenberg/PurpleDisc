package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.border
import androidx.compose.material.icons.Icons
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R

/** True in the TV app, which draws the pages it shares with the phone for the remote. */
val LocalTv = staticCompositionLocalOf { false }

/**
 * On TV, a focused control grows a little and wears a white ring, as the TV app's own cards and
 * tiles do: the phone's faint focus layer is lost on a gradient seen across a room.
 */
@Composable
fun Modifier.tvFocusRing(shape: Shape): Modifier {
    if (!LocalTv.current) return this
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) TV_FOCUS_SCALE else 1f, label = "tvFocus")
    return this
        .graphicsLayer { scaleX = scale; scaleY = scale }
        .then(if (focused) Modifier.border(TV_RING, Color.White, shape) else Modifier)
        .onFocusChanged { focused = it.hasFocus }
}

private const val TV_FOCUS_SCALE = 1.05f
private val TV_RING = 2.dp

/**
 * A bar's back arrow. None on TV: the remote's BACK leaves the page, and the arrow would only take
 * the page's first focus away from its content.
 */
@Composable
fun BackButton(onBack: () -> Unit, icon: ImageVector = Icons.AutoMirrored.Filled.ArrowBack) {
    if (LocalTv.current) return
    AppIconButton(onClick = onBack) { Icon(icon, contentDescription = stringResource(R.string.action_back)) }
}

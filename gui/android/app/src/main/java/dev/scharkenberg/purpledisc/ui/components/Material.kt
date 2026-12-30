package dev.scharkenberg.purpledisc.ui.components

import android.graphics.Bitmap
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawOutline
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import kotlin.random.Random

// The app's materials, after acrylic and Liquid Glass: a flat fill reads as a material once it
// carries a fine grain, a sheen from the top and a rim catching the light. Plates (the mini
// player, sheets, cards over a cover) take the glass; washes and cover gradients the grain.

/** A tile of fine grain, made once: each pixel a light or dark speck of its own strength. */
private val grain: ImageBitmap by lazy {
    val rnd = Random(GRAIN_SEED)
    val px = IntArray(GRAIN_TILE * GRAIN_TILE) {
        val a = rnd.nextInt(GRAIN_MAX_ALPHA)
        if (rnd.nextBoolean()) android.graphics.Color.argb(a, 255, 255, 255) else android.graphics.Color.argb(a, 0, 0, 0)
    }
    Bitmap.createBitmap(px, GRAIN_TILE, GRAIN_TILE, Bitmap.Config.ARGB_8888).asImageBitmap()
}

private fun grainBrush() = ShaderBrush(ImageShader(grain, TileMode.Repeated, TileMode.Repeated))

/**
 * Glass for a plate of [shape], drawn over its fill and under its content: grain, a sheen
 * falling from the top edge and a hairline rim, light above and fading below.
 */
fun Modifier.glass(shape: Shape = RectangleShape): Modifier = drawWithCache {
    val outline = shape.createOutline(size, layoutDirection, this)
    val sheen = Brush.verticalGradient(0f to Color.White.copy(alpha = SHEEN), SHEEN_END to Color.Transparent)
    val rim = Brush.verticalGradient(listOf(Color.White.copy(alpha = RIM_TOP), Color.White.copy(alpha = RIM_BOTTOM), Color.Black.copy(alpha = RIM_SHADE)))
    val grainBrush = grainBrush()
    val hairline = Stroke(1.dp.toPx())
    onDrawWithContent {
        drawOutline(outline, sheen)
        drawOutline(outline, grainBrush, alpha = GRAIN_ON_GLASS)
        drawContent()
        drawOutline(outline, rim, style = hairline)
    }
}

/**
 * Grain over a wash or a cover gradient, fading out where [fade] says (a vertical fraction
 * where it is gone; 1 keeps it to the bottom), so it ends with the wash and leaves no edge.
 */
@Composable
fun BoxScope.Grain(fade: Float = 1f) {
    Box(
        Modifier.matchParentSize()
            // The fade's mask needs a layer of its own; grain to the bottom needs none.
            .then(if (fade < 1f) Modifier.graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen } else Modifier)
            .drawWithCache {
                val brush = grainBrush()
                val mask = Brush.verticalGradient(0f to Color.Black, fade to Color.Transparent)
                onDrawBehind {
                    drawRect(brush, alpha = GRAIN_ON_WASH)
                    if (fade < 1f) drawRect(mask, blendMode = BlendMode.DstIn)
                }
            },
    )
}

/** A bottom sheet of glass: its handle and [content] on the material, the rim along its top. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GlassSheet(onDismiss: () -> Unit, content: @Composable ColumnScope.() -> Unit) {
    val shape = BottomSheetDefaults.ExpandedShape
    ModalBottomSheet(onDismissRequest = onDismiss, containerColor = MaterialTheme.colorScheme.surfaceContainerLow, shape = shape, dragHandle = null) {
        Column(Modifier.fillMaxWidth().glass(shape)) {
            BottomSheetDefaults.DragHandle(Modifier.align(Alignment.CenterHorizontally))
            content()
        }
    }
}

private const val GRAIN_TILE = 128
private const val GRAIN_SEED = 7
private const val GRAIN_MAX_ALPHA = 48
private const val GRAIN_ON_GLASS = 0.55f
private const val GRAIN_ON_WASH = 0.45f
private const val SHEEN = 0.045f
private const val SHEEN_END = 0.45f
private const val RIM_TOP = 0.18f
private const val RIM_BOTTOM = 0.07f
private const val RIM_SHADE = 0.05f

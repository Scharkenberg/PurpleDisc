package dev.scharkenberg.purpledisc.tv

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.ui.theme.DeezerPurple

/**
 * The TV layout's measures. Televisions may crop the picture's edges (overscan): nothing that
 * matters sits within 5 % of them (48 × 27 dp of a 960 × 540 dp screen).
 */
object TvSpace {
    val safeH = 48.dp
    val safeV = 27.dp
    // A page's side margin inside the content area, and its top and bottom.
    val page = 32.dp
    val pageV = 24.dp
    // Between a page's sections, between cards and tiles, and around a focused card's growth.
    val shelf = 28.dp
    val gap = 16.dp
    val focusRoom = 10.dp
    // The now-playing bar's height; the pages above it stop there.
    val bar = 96.dp
    // The rail, collapsed (the page starts after it) and open (over the page).
    val rail = 88.dp
    val railOpen = 280.dp
    // A track tile's cover, the bar's cover, a quick tile's height.
    val tileArt = 56.dp
    val barArt = 64.dp
    val quickTile = 64.dp
    // The search field's dialog, over the page.
    val searchDialog = 640.dp
}

/** How many cards a shelf shows across the page, and track tiles per row. */
object TvCount {
    const val cards = 6
    const val tiles = 2
    // Home's top tracks, in rows of [tiles].
    const val topTracks = 10
    // Home's recently played row.
    const val recent = 12
}

/** Corners as every app has them: controls and art 6, panels 8. */
object TvShape {
    val small = RoundedCornerShape(6.dp)
    val card = RoundedCornerShape(6.dp)
    val panel = RoundedCornerShape(8.dp)
}

/** The app's dark scheme, as on the phone, with Deezer purple marking focus. */
object TvPalette {
    val Ink = Color(0xFF110C16)
    val Surface = Color(0xFF1A1321)
    val Raised = Color(0xFF2B2235)
    val Highest = Color(0xFF362C42)
    val Text = Color(0xFFEBE1F2)
    val TextDim = Color(0xFFD0C2DC)
    val Accent = DeezerPurple

    // A faint purple wash at the top of Home, as on the phone.
    val wash = Brush.verticalGradient(0f to DeezerPurple.copy(alpha = 0.10f), 0.4f to Color.Transparent)
}

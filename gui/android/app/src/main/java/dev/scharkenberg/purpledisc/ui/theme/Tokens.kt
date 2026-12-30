package dev.scharkenberg.purpledisc.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

/** Spacing steps; a screen's edge padding is [l]. */
object Space {
    val xs = 4.dp
    val s = 8.dp
    val m = 12.dp
    val l = 16.dp
    val xl = 24.dp
}

/** Fixed sizes shared by the screens. */
object Size {
    val row = 64.dp
    val rowArt = 48.dp
    // The Stats page's bar rows (weekday, hour): the tallest bar.
    val statsBars = 96.dp
    // A mark beside a title (the private session's in the mini player).
    val markIcon = 18.dp
    val card = 148.dp
    // Home's top tracks: the widest a column of rows gets.
    val trackColumn = 400.dp
    val miniBar = 64.dp
    // Home's Flow and Charts tiles.
    val quickTile = 56.dp
    val mark = 28.dp
    // A page's large cover or portrait, and the phone remote's QR code.
    val hero = 200.dp
    // An album's, a playlist's or an artist's cover over its wash, and its soft shadow.
    val cover = 240.dp
    val coverShadow = 16.dp
    // The launch mark's box, and the spinner's drop below its center.
    val launchMark = 192.dp
    val launchSpinner = 136.dp
    // The mini player's progress line.
    val barLine = 3.dp
}

/** Motion distances: Home's title sliding in, next and previous moving on a click, a like's ring. */
object Move {
    val titleSlide = 8.dp
    val nudge = 5.dp
    val ring = 2.dp
}

/**
 * Durations in ms: a small change (a like, a toggle), a cover's crossfade. The system's animator scale applies (0 turns them off).
 */
object Motion {
    const val SMALL = 150
    const val COVER = 200
    // A like's pop and ring; one bounce of the first now-playing bar (the others run slower).
    const val LIKE = 400
    const val BARS = 900
    const val BARS_STEP = 170
    // A card's cover settling in as it first appears.
    const val CARD_IN = 350
}

/** The circle of the app's mark (assets/icon.svg). */
val MarkPurple = Color(0xFF9A45FF)

package dev.scharkenberg.purpledisc.tv

import dev.scharkenberg.purpledisc.ui.components.LocalCollectionSheet
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.DISABLED_ALPHA
import dev.scharkenberg.purpledisc.ui.components.formatDuration
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.launch
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.ui.components.LocalIsPlaying
import dev.scharkenberg.purpledisc.ui.components.LocalPlayingId
import dev.scharkenberg.purpledisc.ui.components.PlayingBars
import dev.scharkenberg.purpledisc.ui.components.HeartIcon
import dev.scharkenberg.purpledisc.ui.components.rememberHeartPop
import dev.scharkenberg.purpledisc.ui.components.LocalFavoriteKeys
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.Role

// A shelf's card width: the page's width shared by [TvCount.cards] cards.
private val LocalCardWidth = compositionLocalOf { 120.dp }

// Focus grows a card or a tile by this much; a button a little less.
private const val FOCUS_SCALE = 1.06f
private const val BUTTON_SCALE = 1.04f
private val Ring = 2.dp

/** A section's heading, at the page's margin. */
@Composable
fun TvSectionTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        style = MaterialTheme.typography.titleLarge,
        color = TvPalette.Text,
        modifier = modifier.padding(horizontal = TvSpace.page),
    )
}

/** A page's title. */
@Composable
fun TvTitle(text: String, modifier: Modifier = Modifier, style: TextStyle = MaterialTheme.typography.headlineMedium) {
    Text(
        text,
        style = style,
        color = TvPalette.Text,
        modifier = modifier.padding(horizontal = TvSpace.page),
    )
}

/**
 * A heart as a round button, drawn by the phone's [HeartIcon]: filled while [on]; a like pops
 * it; focus fills it in purple as every button.
 */
@Composable
fun TvHeart(on: Boolean, onToggle: () -> Unit) {
    val pop = rememberHeartPop()
    TvButton(
        "",
        onClick = {
            if (!on) pop.play()
            onToggle()
        },
        icon = { fg -> HeartIcon(on, Modifier.size(24.dp), tint = fg, onTint = fg, pop = pop) },
    )
}

// A filled heart in a dark circle over a cover's corner: the item is among the favorites.
@Composable
private fun HeartBadge(modifier: Modifier = Modifier) {
    Box(modifier.size(28.dp).background(Color.Black.copy(alpha = 0.55f), CircleShape), contentAlignment = Alignment.Center) {
        // A status, not a button: no "Unlike" read over a cover.
        HeartIcon(true, Modifier.size(16.dp), onTint = TvPalette.Accent, contentDescription = null)
    }
}

/**
 * A cover with its title and subtitle under it, for the shelves. Focus grows it and rings the
 * cover in purple; holding OK opens the item's actions. A favorite ([favorite]: "album" to its
 * id, ...) shows a heart over the cover.
 */
@Composable
fun TvCard(
    title: String,
    subtitle: String,
    artworkUrl: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    // An artist's picture, as a circle.
    round: Boolean = false,
    onLongClick: (() -> Unit)? = null,
    favorite: Pair<String, String>? = null,
    // An album's or playlist's sheet, on a held OK.
    menu: CollectionSheetRequest? = null,
) {
    val openMenu = LocalCollectionSheet.current
    val onLongClick = onLongClick ?: menu?.let { { openMenu(it) } }
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) FOCUS_SCALE else 1f, label = "cardScale")
    val width = LocalCardWidth.current
    val shape: Shape = if (round) CircleShape else TvShape.card
    Column(
        modifier
            .width(width)
            .onFocusChanged { focused = it.isFocused }
            .combinedClickable(interactionSource = null, indication = null, onClick = onClick, onLongClick = onLongClick),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Box(
            Modifier
                .size(width)
                .scale(scale)
                .then(if (focused) Modifier.border(Ring, TvPalette.Accent, shape) else Modifier),
        ) {
            Artwork(artworkUrl, Modifier.fillMaxSize(), shape = shape, shown = width)
            if (favorite != null && Favorites.key(favorite.first, favorite.second) in LocalFavoriteKeys.current) {
                HeartBadge(Modifier.align(Alignment.TopEnd).padding(6.dp))
            }
        }
        Column {
            Text(
                title,
                style = MaterialTheme.typography.titleSmall,
                color = if (focused) Color.White else TvPalette.Text,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = TvPalette.TextDim, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/**
 * A titled shelf of cards across the page, [TvCount.cards] of them in view; nothing when [entries]
 * is empty. The row runs to the page's edges so a focused card is not clipped as it grows.
 */
@Composable
fun <T> TvRow(
    title: String,
    entries: List<T>,
    modifier: Modifier = Modifier,
    // A card's key (an id): a list that changes keeps the focus on the same item.
    key: ((T) -> Any)? = null,
    card: @Composable (index: Int, item: T) -> Unit,
) {
    if (entries.isEmpty()) return
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val width = (maxWidth - TvSpace.page * 2 - TvSpace.gap * (TvCount.cards - 1)) / TvCount.cards
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            TvSectionTitle(title)
            CompositionLocalProvider(LocalCardWidth provides width) {
                LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(TvSpace.gap),
                    contentPadding = PaddingValues(horizontal = TvSpace.page, vertical = TvSpace.focusRoom),
                ) {
                    itemsIndexed(entries, key = key?.let { k -> { _: Int, item: T -> k(item) } }) { i, item -> card(i, item) }
                }
            }
        }
    }
}

/**
 * [entries] in rows of [columns] across the page, each cell as wide as the others, as one section:
 * for track tiles, which read better in a list than as covers.
 */
fun <T> LazyListScope.tvGrid(
    entries: List<T>,
    key: Any,
    columns: Int = TvCount.tiles,
    // The section's title, close above its rows.
    header: (@Composable () -> Unit)? = null,
    cell: @Composable (index: Int, item: T) -> Unit,
) {
    if (entries.isEmpty()) return
    item(key = key) {
        Column {
            header?.invoke()
            Column(Modifier.fillMaxWidth().padding(start = TvSpace.page, end = TvSpace.page, top = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                entries.chunked(columns).forEachIndexed { r, row ->
                    Row(horizontalArrangement = Arrangement.spacedBy(TvSpace.gap)) {
                        for (c in 0 until columns) {
                            Box(Modifier.weight(1f)) { row.getOrNull(c)?.let { cell(r * columns + c, it) } }
                        }
                    }
                }
            }
        }
    }
}

/**
 * A track as a row: cover, title, [detail] (the artists by default), a heart while it is liked
 * and length. Focus fills it; the track playing shows its title in purple and bouncing bars.
 */
@Composable
fun TvTrackTile(
    track: Track,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    detail: String = track.artistLine,
    playing: Boolean = false,
    onLongClick: (() -> Unit)? = null,
) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier
            .fillMaxWidth()
            .clip(TvShape.panel)
            .background(if (focused) TvPalette.Highest else Color.Transparent)
            .onFocusChanged { focused = it.isFocused }
            .combinedClickable(interactionSource = null, indication = null, onClick = onClick, onLongClick = onLongClick)
            .padding(8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TvSpace.gap),
    ) {
        Artwork(track.artworkUrl, Modifier.size(TvSpace.tileArt), shape = TvShape.small, shown = TvSpace.tileArt)
        Column(Modifier.weight(1f)) {
            Text(
                track.name,
                style = MaterialTheme.typography.bodyLarge,
                color = if (playing || track.id == LocalPlayingId.current) MaterialTheme.colorScheme.primary else if (focused) Color.White else TvPalette.Text,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (detail.isNotBlank()) {
                Text(detail, style = MaterialTheme.typography.bodyMedium, color = TvPalette.TextDim, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (playing || track.id == LocalPlayingId.current) PlayingBars(LocalIsPlaying.current)
        if ("track:" + track.id in LocalFavoriteKeys.current) HeartIcon(true, Modifier.size(18.dp), onTint = TvPalette.Accent)
        if (track.durationMs > 0) {
            Text(formatDuration(track.durationMs), style = MaterialTheme.typography.bodyMedium, color = TvPalette.TextDim)
        }
    }
}

/**
 * A button: a label with an optional icon, or an icon alone in a circle. Focus fills it in purple;
 * [primary] fills it so before (the page's main action).
 */
@Composable
fun TvButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    focusRequester: FocusRequester? = null,
    leadingIcon: ImageVector? = null,
    primary: Boolean = false,
    contentDescription: String? = null,
    // Drawn in place of [leadingIcon], in the button's text color.
    icon: (@Composable (Color) -> Unit)? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) BUTTON_SCALE else 1f, label = "buttonScale")
    val iconOnly = label.isEmpty()
    val bg = when {
        focused -> TvPalette.Accent
        primary -> TvPalette.Accent.copy(alpha = 0.35f)
        else -> TvPalette.Raised
    }
    val fg = if (focused || primary) Color.White else TvPalette.Text
    Row(
        modifier
            .then(if (focusRequester != null) Modifier.focusRequester(focusRequester) else Modifier)
            .scale(scale)
            .onFocusChanged { focused = it.isFocused }
            .clip(if (iconOnly) CircleShape else TvShape.card)
            .background(bg)
            // The button shows its focus itself (fill and scale).
            .clickable(interactionSource = null, indication = null, onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(horizontal = if (iconOnly) 12.dp else 20.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        if (icon != null) {
            icon(fg)
        } else if (leadingIcon != null) {
            Icon(leadingIcon, contentDescription = contentDescription, tint = fg, modifier = Modifier.size(24.dp))
        }
        if (!iconOnly) {
            Text(label, color = fg, style = MaterialTheme.typography.labelLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** A choice among several (a Flow mood, a quality, a list): the chosen one tinted, focus filled. */
@Composable
fun TvChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    leadingIcon: ImageVector? = null,
    onLongClick: (() -> Unit)? = null,
    onLongClickLabel: String? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val bg = when {
        focused && enabled -> TvPalette.Accent
        selected -> TvPalette.Accent.copy(alpha = 0.35f)
        else -> TvPalette.Raised
    }
    val fg = if ((focused && enabled) || selected) Color.White else TvPalette.Text
    Row(
        modifier
            .alpha(if (enabled) 1f else DISABLED_ALPHA)
            .onFocusChanged { focused = it.isFocused }
            .clip(TvShape.card)
            .background(bg)
            .then(if (selected && !focused) Modifier.border(1.dp, TvPalette.Accent, TvShape.card) else Modifier)
            // TalkBack hears the chip's state (it is only a color otherwise) and its long press.
            .semantics { this.selected = selected }
            .combinedClickable(enabled = enabled, interactionSource = null, indication = null, onClick = onClick,
                onLongClick = onLongClick, onLongClickLabel = onLongClickLabel, role = Role.Tab)
            .heightIn(min = 44.dp)
            .padding(horizontal = 18.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (leadingIcon != null) Icon(leadingIcon, contentDescription = null, tint = fg, modifier = Modifier.size(20.dp))
        Text(label, color = fg, style = MaterialTheme.typography.labelLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** A row of chips across the page, under an optional title; nothing when [entries] is empty. */
@Composable
fun <T> TvChips(title: String?, entries: List<T>, chip: @Composable (T) -> Unit) {
    if (entries.isEmpty()) return
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        if (title != null) TvSectionTitle(title)
        LazyRow(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            contentPadding = PaddingValues(horizontal = TvSpace.page, vertical = TvSpace.focusRoom),
        ) {
            items(entries.size) { chip(entries[it]) }
        }
    }
}

/**
 * Home's large tiles (Flow, Charts…): the label and its glyph in the accent on a quiet fill, as
 * on the phone. Focus grows it and rings it in white.
 */
@Composable
fun TvQuickTile(
    label: String,
    icon: ImageVector,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    focusRequester: FocusRequester? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) BUTTON_SCALE else 1f, label = "tileScale")
    Row(
        modifier
            .then(if (focusRequester != null) Modifier.focusRequester(focusRequester) else Modifier)
            .height(TvSpace.quickTile)
            .scale(scale)
            .alpha(if (enabled) 1f else DISABLED_ALPHA)
            .onFocusChanged { focused = it.isFocused }
            .clip(TvShape.panel)
            .background(if (focused) TvPalette.Highest else TvPalette.Raised)
            .then(if (focused) Modifier.border(Ring, Color.White, TvShape.panel) else Modifier)
            .clickable(enabled = enabled, interactionSource = null, indication = null, onClick = onClick)
            .padding(horizontal = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(28.dp))
        Text(label, style = MaterialTheme.typography.titleSmall, color = TvPalette.Text, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** A message in the middle of the page (empty, failed), with an optional action under it. */
@Composable
fun TvMessage(text: String, modifier: Modifier = Modifier, action: (@Composable () -> Unit)? = null) {
    Column(
        modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(TvSpace.gap, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(text, color = TvPalette.TextDim, style = MaterialTheme.typography.titleMedium)
        action?.invoke()
    }
}

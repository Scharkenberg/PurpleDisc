package dev.scharkenberg.purpledisc.ui.screens

import android.content.Intent
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.VolumeOff
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Json
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormatSymbols
import java.util.Calendar
import java.util.GregorianCalendar
import java.util.Locale
import androidx.compose.ui.focus.onFocusChanged

// My Deezer Year and My Deezer Month, drawn from the engine's slides (RecapYearJSON,
// RecapMonthJSON) in seven layouts: text, hero, mosaic, list, figures, chips, calendar. The year is a
// deck that moves on by itself (Pause, Mute, Next and Previous by tap, swipe, keys or the D-pad)
// with each slide's music as its 30-second preview; the month is one scrolling page of sections.

data class SlideRow(
    val rank: Int, val picture: String, val round: Boolean, val title: String, val subtitle: String, val value: String,
    val items: List<String>, val place: Int, val of: Int, val fraction: Double, val kind: String, val id: String, val track: Track?,
)

data class Slide(
    val layout: String, val chapter: Boolean, val heading: String, val surtitle: String, val title: String, val subtitle: String,
    val caption: String, val lines: List<String>, val picture: String, val round: Boolean, val pictures: List<String>,
    val rows: List<SlideRow>, val chips: List<String>, val months: List<String>, val days: List<Int>, val sound: String,
    val shareMessage: String, val shareLink: String, val openLabel: String, val openLink: String, val openKind: String, val openId: String,
    val tracks: List<Track>,
) {
    /** The picture the deck washes its background with; none for a text slide. */
    val wash: String get() = if (layout == "text") "" else picture.ifEmpty { pictures.firstOrNull() ?: rows.firstOrNull { it.picture.isNotEmpty() }?.picture.orEmpty() }
}

/** A recap reply: its slides, the address to open it elsewhere, or why there is none. */
data class RecapReply(val slides: List<Slide>, val web: String, val error: String, val kind: String, val year: Int, val month: Int)

private fun strings(a: JSONArray?) = if (a == null) emptyList() else (0 until a.length()).map(a::optString)

private fun slide(o: JSONObject): Slide {
    val rows = o.optJSONArray("rows")?.let { a ->
        (0 until a.length()).mapNotNull { a.optJSONObject(it) }.map { r ->
            SlideRow(r.optInt("rank"), r.optString("picture"), r.optBoolean("round"), r.optString("title"), r.optString("subtitle"),
                r.optString("value"), strings(r.optJSONArray("items")), r.optInt("place"), r.optInt("of"), r.optDouble("fraction", 0.0),
                r.optString("kind"), r.optString("id"), r.optJSONObject("track")?.let { Json.track(it) })
        }
    }.orEmpty()
    val days = o.optJSONArray("days")?.let { a -> (0 until a.length()).map(a::optInt) }.orEmpty()
    val share = o.optJSONObject("share")
    val open = o.optJSONObject("open")
    val tracks = o.optJSONArray("tracks")?.let { a -> (0 until a.length()).mapNotNull { a.optJSONObject(it)?.let(Json::track) } }.orEmpty()
    return Slide(o.optString("layout"), o.optBoolean("chapter"), o.optString("heading"), o.optString("surtitle"), o.optString("title"),
        o.optString("subtitle"), o.optString("caption"), strings(o.optJSONArray("lines")), o.optString("picture"), o.optBoolean("round"),
        strings(o.optJSONArray("pictures")), rows, strings(o.optJSONArray("chips")), strings(o.optJSONArray("months")), days,
        o.optString("sound"), share?.optString("message").orEmpty(), share?.optString("link").orEmpty(),
        open?.optString("label").orEmpty(), open?.optString("link").orEmpty(), open?.optString("kind").orEmpty(), open?.optString("id").orEmpty(), tracks)
}

fun recapReply(json: String, list: String): RecapReply {
    val o = runCatching { JSONObject(json) }.getOrNull() ?: return RecapReply(emptyList(), "", "unreadable", "server", 0, 0)
    val a = o.optJSONArray(list)
    val slides = if (a == null) emptyList() else (0 until a.length()).mapNotNull { a.optJSONObject(it)?.let(::slide) }
    return RecapReply(slides, o.optString("web").ifEmpty { "https://www.deezer.com/" }, o.optString("error"), o.optString("kind"), o.optInt("year"), o.optInt("month"))
}

/** One slide or section, laid out by its layout; [large] for the deck. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SlideContent(s: Slide, large: Boolean, modifier: Modifier = Modifier, compact: Boolean = false, onRow: ((SlideRow) -> Unit)? = null) {
    val type = MaterialTheme.typography
    // A slide reflows for its room: compact (a narrow or short window) takes the type a step down
    // and smaller pictures; nothing is scaled, a slide taller than its room scrolls.
    val big = if (large && !compact) type.displaySmall else type.headlineSmall
    val heroSide = if (!large) 160 else if (compact) 120 else 220
    // In the deck a slide is a centered poster; on a page a section reads from the start.
    val align = if (large) TextAlign.Center else TextAlign.Start
    @Composable fun head() {
        if (s.surtitle.isNotEmpty()) Text(s.surtitle, style = type.titleSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = align)
        if (s.title.isNotEmpty()) Text(s.title, Modifier.semantics { heading() }, style = big, textAlign = align)
        if (s.subtitle.isNotEmpty()) Text(s.subtitle, style = type.titleMedium, textAlign = align)
    }
    Column(modifier.widthIn(max = 640.dp), verticalArrangement = Arrangement.spacedBy(Space.m),
        horizontalAlignment = if (large) Alignment.CenterHorizontally else Alignment.Start) {
        when (s.layout) {
            "text" -> s.lines.forEachIndexed { i, l ->
                val last = i == s.lines.lastIndex
                Text(l, style = if (last) big else type.titleLarge, textAlign = align,
                    color = if (last && large) MaterialTheme.colorScheme.primary else androidx.compose.ui.graphics.Color.Unspecified)
            }
            "hero" -> { Picture(s.picture, heroSide, s.round); head() }
            "mosaic" -> {
                head()
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Space.s, if (large) Alignment.CenterHorizontally else Alignment.Start),
                    verticalArrangement = Arrangement.spacedBy(Space.s)) {
                    s.pictures.forEach { Picture(it, if (compact) 64 else 88, false) }
                }
            }
            "list" -> {
                head()
                // A compact column: the value stays near its name however wide the screen.
                Column(Modifier.widthIn(max = 480.dp)) { s.rows.forEach { r -> ListRow(r, onRow) } }
            }
            "figures" -> {
                if (large && s.picture.isNotEmpty()) Picture(s.picture, if (compact) 88 else 132, s.round)
                head()
                Column(Modifier.widthIn(max = 480.dp), verticalArrangement = Arrangement.spacedBy(Space.s)) { s.rows.forEach { Figure(it) } }
            }
            "chips" -> {
                head()
                // Labels, not buttons: a pill a screen reader reads as text.
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Space.s, if (large) Alignment.CenterHorizontally else Alignment.Start),
                    verticalArrangement = Arrangement.spacedBy(Space.s)) {
                    s.chips.forEach {
                        Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.secondaryContainer) {
                            Text(it, Modifier.padding(horizontal = Space.m, vertical = Space.xs), style = type.labelLarge)
                        }
                    }
                }
            }
            "calendar" -> { head(); Calendar(s) }
        }
        if (s.caption.isNotEmpty() && s.layout != "text")
            Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.secondaryContainer) {
                Text(s.caption, Modifier.padding(horizontal = Space.m, vertical = Space.xs), style = type.bodyMedium)
            }
    }
}

@Composable
private fun Picture(url: String, side: Int, round: Boolean) {
    // Through Artwork: the CDN's size for the cell, not the URL's 500 px.
    dev.scharkenberg.purpledisc.ui.components.Artwork(url, Modifier.size(side.dp), if (round) CircleShape else RoundedCornerShape(12.dp), shown = side.dp)
}

@Composable
private fun ListRow(r: SlideRow, onRow: ((SlideRow) -> Unit)?) {
    val title = if (r.rank > 0) "${r.rank}. ${r.title}" else r.title
    ListItem(
        modifier = if (onRow != null && r.kind.isNotEmpty()) Modifier.clickable { onRow(r) } else Modifier,
        colors = ListItemDefaults.colors(containerColor = androidx.compose.ui.graphics.Color.Transparent),
        leadingContent = if (r.picture.isNotEmpty()) ({ Picture(r.picture, 48, r.round) }) else null,
        supportingContent = if (r.subtitle.isNotEmpty()) ({ Text(r.subtitle, maxLines = 2) }) else null,
        trailingContent = if (r.value.isNotEmpty()) ({
            Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.secondaryContainer) {
                Text(r.value, Modifier.padding(horizontal = Space.s, vertical = 2.dp), style = MaterialTheme.typography.labelLarge)
            }
        }) else null,
    ) { Text(title, maxLines = 2) }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Figure(r: SlideRow) {
    ElevatedCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(Space.m), verticalArrangement = Arrangement.spacedBy(Space.xs)) {
            if (r.picture.isNotEmpty()) Picture(r.picture, 56, r.round)
            Text(r.title, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (r.value.isNotEmpty()) Text(r.value, style = MaterialTheme.typography.titleLarge)
            r.items.forEach { Text(it, style = MaterialTheme.typography.bodyMedium) }
            if (r.of > 0) {
                // The days from Monday, or the months, the place marked.
                val names = if (r.of == 7) DateFormatSymbols.getInstance().shortWeekdays.let { w -> (0 until 7).map { w[(it + 1) % 7 + 1] } }
                    else DateFormatSymbols.getInstance().shortMonths.take(12)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Space.xs), verticalArrangement = Arrangement.spacedBy(Space.xs)) {
                    names.forEachIndexed { i, n ->
                        val on = i + 1 == r.place
                        Surface(shape = RoundedCornerShape(50), color = if (on) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceVariant) {
                            Text(n, Modifier.padding(horizontal = Space.s, vertical = 2.dp), style = MaterialTheme.typography.labelMedium,
                                color = if (on) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
            if (r.fraction > 0) LinearProgressIndicator(progress = { r.fraction.toFloat() }, modifier = Modifier.fillMaxWidth())
        }
    }
}

/** One grid of dots per month, weeks as columns; listened days filled, the peak in the accent. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Calendar(s: Slide) {
    val year = remember { Engine.recapYear() }
    val none = MaterialTheme.colorScheme.surfaceVariant
    val on = MaterialTheme.colorScheme.onSurfaceVariant
    val peak = MaterialTheme.colorScheme.primary
    FlowRow(
        Modifier.semantics { contentDescription = listOf(s.title, s.caption).filter { it.isNotEmpty() }.joinToString(", ") },
        horizontalArrangement = Arrangement.spacedBy(Space.m), verticalArrangement = Arrangement.spacedBy(Space.m),
    ) {
        var day = 0
        for (m in 0 until minOf(12, s.months.size)) {
            val first = (GregorianCalendar(year, m, 1).get(Calendar.DAY_OF_WEEK) + 5) % 7
            val length = GregorianCalendar(year, m, 1).getActualMaximum(Calendar.DAY_OF_MONTH)
            val values = (0 until length).map { s.days.getOrElse(day + it) { 0 } }
            day += length
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(s.months[m], style = MaterialTheme.typography.labelSmall)
                for (row in 0 until 7) Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                    for (col in 0 until 6) {
                        val d = col * 7 + row - first
                        val v = if (d in 0 until length) values[d] else -1
                        Box(Modifier.size(6.dp).clip(CircleShape).background(when (v) { -1 -> androidx.compose.ui.graphics.Color.Transparent; 2 -> peak; 1 -> on; else -> none }))
                    }
                }
            }
        }
    }
}

private fun animationsOff(context: android.content.Context) =
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f

/** A screen reader that explores by touch (TalkBack): the deck then waits for the reader, as a
 * slide that moves on by itself would cut it off (WCAG 2.2.2). */
private fun readerOn(context: android.content.Context) =
    (context.getSystemService(android.content.Context.ACCESSIBILITY_SERVICE) as? android.view.accessibility.AccessibilityManager)?.isTouchExplorationEnabled == true

internal fun openLink(context: android.content.Context, link: String) {
    val u = Uri.parse(link)
    if (u.scheme == "https") runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, u)) }
}

/** A recap that could not be read: the engine's sentence, Retry where it can help, and deezer.com. */
@Composable
private fun RecapFailed(reply: RecapReply, retry: () -> Unit) {
    val context = LocalContext.current
    Column(Modifier.fillMaxSize().padding(Space.xl), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
        Icon(Icons.Filled.AutoAwesome, null, tint = MaterialTheme.colorScheme.primary)
        Spacer(Modifier.height(Space.m))
        Text(Engine.text("errornone"), style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
        Spacer(Modifier.height(Space.m))
        if (reply.kind == "network" || reply.kind == "server") Button(onClick = retry) { Text(stringResourceRetry()) }
        FilledTonalButton(onClick = { openLink(context, reply.web) }) { Text(Engine.text("recapOpenWeb")) }
    }
}

@Composable
private fun stringResourceRetry() = androidx.compose.ui.res.stringResource(dev.scharkenberg.purpledisc.R.string.action_retry)

/** My Deezer Year: one slide at a time on the wash of its picture. */
@Composable
fun RecapYearScreen(onClose: () -> Unit, onNavigate: (String) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var reload by remember { mutableIntStateOf(0) }
    val reply by produceState<RecapReply?>(null, reload) { value = null; value = recapReply(Engine.recapYearJson(), "slides") }
    var index by remember { mutableIntStateOf(0) }
    var elapsed by remember { mutableFloatStateOf(0f) }
    val still = remember { animationsOff(context) }
    var paused by remember { mutableStateOf(still || readerOn(context)) }
    var forward by remember { mutableStateOf(true) }
    var held by remember { mutableStateOf(false) }
    var muted by remember { mutableStateOf(Engine.recapMuted()) }
    val focus = remember { FocusRequester() }
    val rtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    // The deck's labels, read from the engine once.
    val label = remember {
        listOf("recapPlay", "recapPause", "recapMute", "recapUnmute", "recapClose", "recapNext", "recapPrevious", "recapShare", "recapOpenWeb")
            .associateWith { Engine.text(it) }
    }
    // The app out of sight (Home, a call): the music and the clock stop until it is back.
    var away by remember { mutableStateOf(false) }
    androidx.lifecycle.compose.LifecycleEventEffect(androidx.lifecycle.Lifecycle.Event.ON_STOP) { away = true }
    androidx.lifecycle.compose.LifecycleEventEffect(androidx.lifecycle.Lifecycle.Event.ON_START) { away = false }
    BackHandler(onBack = onClose)

    // The app's own playback pauses while the deck shows and resumes after it.
    // Opened, then closed, in that order on one coroutine: a close at once never runs first
    // (after which the open would pause the music for good).
    LaunchedEffect(Unit) {
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { Engine.recapOpened() }
        try {
            kotlinx.coroutines.awaitCancellation()
        } finally {
            kotlinx.coroutines.withContext(kotlinx.coroutines.NonCancellable + kotlinx.coroutines.Dispatchers.IO) { Engine.recapClosed() }
        }
    }
    val r = reply
    if (r == null) { Box(Modifier.fillMaxSize()) { androidx.compose.material3.CircularProgressIndicator(Modifier.align(Alignment.Center)) }; return }
    if (r.slides.isEmpty()) { Box(Modifier.fillMaxSize().safeDrawingPadding()) { RecapFailed(r) { reload++ } }; return }
    val slides = r.slides
    val chapters = remember(slides) { slides.indices.filter { it == 0 || slides[it].chapter } }
    val s = slides[index.coerceIn(slides.indices)]
    fun go(to: Int) { if (to in slides.indices) { forward = to > index; index = to; elapsed = 0f } }
    val length = if (s.layout == "text") 3f else 6f

    // The deck moves on by itself unless paused (a held press pauses it too); the last slide stays.
    LaunchedEffect(index, paused, held, away) {
        while (!paused && !held && !away) {
            delay(100)
            elapsed += 0.1f
            if (elapsed >= length) { if (index < slides.lastIndex) go(index + 1); break }
        }
    }
    RecapMusic(s.sound, muted, away)
    var rootFocused by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }

    Box(
        Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)
            .focusRequester(focus).onFocusChanged { rootFocused = it.isFocused }.focusable()
            .onKeyEvent { e ->
                if (e.type != KeyEventType.KeyDown) return@onKeyEvent false
                // Left and Right turn slides from the deck itself; on a button (Mute, Close, on a
                // TV) they move the focus.
                when (e.key) {
                    Key.DirectionRight -> if (rootFocused) { go(if (rtl) index - 1 else index + 1); true } else false
                    Key.DirectionLeft -> if (rootFocused) { go(if (rtl) index + 1 else index - 1); true } else false
                    Key.Spacebar, Key.MediaPlayPause, Key.DirectionCenter -> { paused = !paused; true }
                    else -> false
                }
            },
    ) {
        // The wash fades from one slide's picture to the next (at once with animations off).
        Crossfade(s.wash, animationSpec = tween(if (still) 0 else 600), label = "wash") { wash ->
            if (wash.isNotEmpty()) Box(Modifier.fillMaxSize()) {
                AsyncImage(wash, null, Modifier.fillMaxSize().blur(60.dp), contentScale = ContentScale.Crop)
                Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background.copy(alpha = 0.72f)))
            }
        }
        Column(Modifier.fillMaxSize().safeDrawingPadding().padding(Space.l)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                // One bar per chapter; a screen reader hears where the deck is instead ("3 / 29").
                Row(Modifier.weight(1f).clearAndSetSemantics { contentDescription = "${index + 1} / ${slides.size}" },
                    horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                    chapters.forEachIndexed { c, start ->
                        val end = chapters.getOrElse(c + 1) { slides.size }
                        // elapsed is read in the lambda: only the bar redraws as it moves, not the deck.
                        LinearProgressIndicator(progress = {
                            when { index >= end -> 1f; index < start -> 0f; else -> (index - start + minOf(1f, elapsed / length)) / (end - start) }
                        }, modifier = Modifier.weight(1f).height(4.dp).clip(RoundedCornerShape(50)),
                            gapSize = 0.dp, drawStopIndicator = {})
                    }
                }
                IconButton(onClick = { paused = !paused }) {
                    Icon(if (paused) Icons.Filled.PlayArrow else Icons.Filled.Pause, label[if (paused) "recapPlay" else "recapPause"].orEmpty())
                }
                IconButton(onClick = { muted = !muted; Engine.setRecapMuted(muted) }) {
                    Icon(if (muted) Icons.AutoMirrored.Filled.VolumeOff else Icons.AutoMirrored.Filled.VolumeUp, label[if (muted) "recapUnmute" else "recapMute"].orEmpty())
                }
                IconButton(onClick = onClose) { Icon(Icons.Filled.Close, label["recapClose"].orEmpty()) }
            }
            // A tap on the right half goes on, on the left half back (mirrored right to left); a
            // swipe the same; a held press pauses until it lets go.
            Box(
                Modifier.weight(1f).fillMaxWidth()
                    .pointerInput(index, rtl) {
                        detectTapGestures(
                            onPress = { held = true; tryAwaitRelease(); held = false },
                            onTap = { o -> val right = o.x >= size.width / 2; go(if (right != rtl) index + 1 else index - 1) },
                        )
                    }
                    .pointerInput(index, rtl) {
                        var dx = 0f
                        detectHorizontalDragGestures(onDragStart = { dx = 0f }, onDragEnd = {
                            if (kotlin.math.abs(dx) > 48.dp.toPx()) go(if ((dx < 0) != rtl) index + 1 else index - 1)
                        }) { _, d -> dx += d }
                    },
                contentAlignment = Alignment.Center,
            ) {
                val next = label["recapNext"].orEmpty()
                val previous = label["recapPrevious"].orEmpty()
                val fontScale = LocalDensity.current.fontScale
                androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    // Compact for a narrow or short room, and for large text (a font scale past 1.3),
                    // where the poster type would otherwise fill the screen a few words at a time.
                    val compact = maxWidth < 360.dp || maxHeight < 440.dp || fontScale > 1.3f
                    // A slide comes in from the side it is in the deck and the last goes the other
                    // way; with animations off it changes at once.
                    AnimatedContent(index, Modifier.fillMaxSize(), label = "slide", transitionSpec = {
                        if (still) fadeIn(tween(0)) togetherWith fadeOut(tween(0))
                        else {
                            val sign = (if (forward) 1 else -1) * (if (rtl) -1 else 1)
                            (slideInHorizontally(tween(420)) { w -> sign * w / 6 } + fadeIn(tween(420)) + scaleIn(tween(420), initialScale = 0.96f)) togetherWith
                                (slideOutHorizontally(tween(260)) { w -> -sign * w / 8 } + fadeOut(tween(260)))
                        }
                    }) { at ->
                        val shown = slides[at.coerceIn(slides.indices)]
                        val lines = listOf(shown.surtitle, shown.title, shown.subtitle) + shown.lines
                        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            SlideContent(shown, large = true, compact = compact, modifier = Modifier.verticalScroll(rememberScrollState())
                                .semantics {
                                    contentDescription = lines.filter { it.isNotEmpty() }.joinToString(". ")
                                    liveRegion = LiveRegionMode.Polite // a new slide is read out
                                    customActions = listOf(
                                        CustomAccessibilityAction(next) { go(index + 1); true },
                                        CustomAccessibilityAction(previous) { go(index - 1); true },
                                    )
                                })
                        }
                    }
                }
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                when {
                    s.shareMessage.isNotEmpty() -> FilledTonalButton(onClick = {
                        val text = listOf(s.shareMessage, s.shareLink).filter { it.isNotEmpty() }.joinToString(" ")
                        context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null))
                    }) { Icon(Icons.Filled.Share, null); Spacer(Modifier.size(Space.s)); Text(label["recapShare"].orEmpty()) }
                    s.openLink.isNotEmpty() -> Button(onClick = {
                        openLinked(context, s.openKind, s.openId, "", "", "", s.openLink, onNavigate)
                    }) { Text(s.openLabel.ifEmpty { label["recapOpenWeb"].orEmpty() }) }
                }
            }
        }
    }
}

/** A slide's music: its track's preview from the moment it shows, looping, the same track kept
 * across slides, at half volume as Deezer's story plays it; Mute silences it. */
@Composable
private fun RecapMusic(sound: String, muted: Boolean, away: Boolean) {
    val player = remember { mutableStateOf<MediaPlayer?>(null) }
    val playing = remember { mutableStateOf("") }
    val ready = remember { mutableStateOf(false) } // the player is prepared: start and pause are allowed
    val awayNow by androidx.compose.runtime.rememberUpdatedState(away)
    // The listener of a preview still buffering reads Mute as it is then, not as it was.
    val mutedNow by androidx.compose.runtime.rememberUpdatedState(muted)
    fun volume(p: MediaPlayer?) { val v = if (mutedNow) 0f else 0.5f; p?.setVolume(v, v) }
    LaunchedEffect(muted) { if (ready.value) volume(player.value) }
    LaunchedEffect(away) {
        val p = player.value ?: return@LaunchedEffect
        if (ready.value) runCatching { if (away) p.pause() else p.start() }
    }
    LaunchedEffect(sound) {
        if (sound == playing.value) return@LaunchedEffect
        player.value?.release(); player.value = null; ready.value = false
        playing.value = sound
        if (sound.isEmpty()) return@LaunchedEffect
        val url = Engine.recapSound(sound).takeIf { it.isNotEmpty() } ?: return@LaunchedEffect
        if (playing.value != sound) return@LaunchedEffect
        player.value = runCatching {
            MediaPlayer().apply {
                setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build())
                setOnErrorListener { _, _, _ -> true }
                isLooping = true
                setDataSource(url)
                setOnPreparedListener { ready.value = true; volume(it); if (!awayNow) it.start() }
                prepareAsync()
            }
        }.getOrNull()
    }
    DisposableEffect(Unit) { onDispose { player.value?.release(); player.value = null } }
}

/** A month of My Deezer Month: its sections on one page; tracks play, artists open. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RecapMonthScreen(year: Int, month: Int, player: PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    var reload by remember { mutableIntStateOf(0) }
    val reply by produceState<RecapReply?>(null, reload) { value = null; value = recapReply(Engine.recapMonthJson(year, month), "sections") }
    Scaffold(topBar = {
        TopAppBar(title = { Text(monthYear(year, month)) },
            navigationIcon = { dev.scharkenberg.purpledisc.ui.components.BackButton(onBack) })
    }) { pad ->
        val r = reply
        when {
            r == null -> Box(Modifier.fillMaxSize().padding(pad)) { androidx.compose.material3.CircularProgressIndicator(Modifier.align(Alignment.Center)) }
            r.slides.isEmpty() -> Box(Modifier.fillMaxSize().padding(pad)) { RecapFailed(r) { reload++ } }
            else -> LazyColumn(Modifier.fillMaxSize().padding(pad), contentPadding = androidx.compose.foundation.layout.PaddingValues(Space.l),
                verticalArrangement = Arrangement.spacedBy(Space.xl)) {
                items(r.slides) { s ->
                    // Sections fade in as they arrive and slide as the list changes.
                    Column(Modifier.animateItem(), verticalArrangement = Arrangement.spacedBy(Space.s)) {
                        if (s.heading.isNotEmpty()) Text(s.heading, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleLarge)
                        SlideContent(s.copy(title = if (s.heading.isEmpty()) "" else s.title), large = false) { row ->
                            if (row.kind == "artist") onNavigate(dev.scharkenberg.purpledisc.Routes.artist(row.id, row.title))
                            else {
                                val tracks = s.rows.mapNotNull { it.track }
                                val at = tracks.indexOfFirst { it.id == row.id }
                                if (at >= 0) player.playQueue(tracks, at, ListenContext.NONE)
                            }
                        }
                        if (s.tracks.isNotEmpty()) Button(onClick = { player.playQueue(s.tracks, 0, ListenContext.NONE) }) {
                            Icon(Icons.Filled.PlayArrow, null); Spacer(Modifier.size(Space.s)); Text(Engine.text("recapPlay"))
                        }
                    }
                }
            }
        }
    }
}


/** One of Deezer's channels: its title over its sections, each a row of cards (a grid where Deezer
 * lays it out so), View all where it has more; a card opens its item here, a link the browser. */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun ChannelScreen(page: String, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val context = LocalContext.current
    var reload by remember { mutableIntStateOf(0) }
    val channel by produceState<JSONObject?>(null, page, reload) { value = null; value = runCatching { JSONObject(Engine.channelJson(page)) }.getOrNull() ?: JSONObject() }
    val sections = channel?.optJSONArray("sections")
    Scaffold(topBar = {
        TopAppBar(title = { Text(channel?.optString("title").orEmpty()) },
            navigationIcon = { dev.scharkenberg.purpledisc.ui.components.BackButton(onBack) })
    }) { pad ->
        when {
            channel == null -> Box(Modifier.fillMaxSize().padding(pad)) { androidx.compose.material3.CircularProgressIndicator(Modifier.align(Alignment.Center)) }
            sections == null || sections.length() == 0 -> Box(Modifier.fillMaxSize().padding(pad)) {
                RecapFailed(RecapReply(emptyList(), "https://www.deezer.com/" + page, "", channel?.optString("kind").orEmpty(), 0, 0)) { reload++ }
            }
            else -> LazyColumn(Modifier.fillMaxSize().padding(pad), contentPadding = androidx.compose.foundation.layout.PaddingValues(vertical = Space.l),
                verticalArrangement = Arrangement.spacedBy(Space.xl)) {
                items((0 until sections.length()).mapNotNull { sections.optJSONObject(it) }) { s ->
                    Column(Modifier.animateItem(), verticalArrangement = Arrangement.spacedBy(Space.s)) {
                        Row(Modifier.padding(horizontal = Space.l), verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                if (s.optString("title").isNotEmpty()) Text(s.optString("title"), Modifier.semantics { heading() }, style = MaterialTheme.typography.titleLarge)
                                if (s.optString("subtitle").isNotEmpty()) Text(s.optString("subtitle"), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            val more = s.optString("more")
                            if (more.isNotEmpty()) androidx.compose.material3.TextButton(onClick = { onNavigate(dev.scharkenberg.purpledisc.Routes.channel(more)) }) {
                                Text(androidx.compose.ui.res.stringResource(dev.scharkenberg.purpledisc.R.string.action_show_all))
                            }
                        }
                        val its = s.optJSONArray("items") ?: JSONArray()
                        val cards = (0 until its.length()).mapNotNull { its.optJSONObject(it) }
                        val open = { it: JSONObject ->
                            openLinked(context, it.optString("kind"), it.optString("id"), it.optString("title"), it.optString("subtitle"),
                                it.optString("picture"), it.optString("link"), onNavigate)
                        }
                        if (s.optString("layout") == "grid") {
                            FlowRow(Modifier.padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.m), verticalArrangement = Arrangement.spacedBy(Space.m)) {
                                cards.forEach { ChannelCard(it) { open(it) } }
                            }
                        } else {
                            androidx.compose.foundation.lazy.LazyRow(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.m)) {
                                items(cards) { ChannelCard(it) { open(it) } }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** A channel's card: its picture (round for a person) over its title and line. It presses in a
 * little under the finger; the picture keeps its side whatever the text size, the text wraps. */
@Composable
private fun ChannelCard(it: JSONObject, onClick: () -> Unit) {
    val color = runCatching { androidx.compose.ui.graphics.Color(android.graphics.Color.parseColor(it.optString("color"))) }.getOrNull()
    val press = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }
    val pressed by press.collectIsPressedAsState()
    val scale by androidx.compose.animation.core.animateFloatAsState(if (pressed) 0.96f else 1f, label = "press")
    Column(Modifier.widthIn(max = 148.dp).scale(scale).clip(RoundedCornerShape(12.dp))
        .clickable(interactionSource = press, indication = androidx.compose.foundation.LocalIndication.current, onClick = onClick).padding(Space.xs),
        verticalArrangement = Arrangement.spacedBy(Space.xs)) {
        val round = it.optBoolean("round")
        Box(Modifier.size(140.dp).clip(if (round) CircleShape else RoundedCornerShape(12.dp)).background(color ?: MaterialTheme.colorScheme.surfaceVariant)) {
            val pic = it.optString("picture")
            if (pic.isNotEmpty()) dev.scharkenberg.purpledisc.ui.components.Artwork(pic, Modifier.fillMaxSize(), if (round) CircleShape else RoundedCornerShape(12.dp), shown = 140.dp)
        }
        Text(it.optString("title"), style = MaterialTheme.typography.titleSmall, maxLines = 2)
        if (it.optString("subtitle").isNotEmpty()) Text(it.optString("subtitle"), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
    }
}

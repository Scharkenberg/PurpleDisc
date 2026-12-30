package dev.scharkenberg.purpledisc.ui.screens

import androidx.compose.ui.focus.focusRequester
import dev.scharkenberg.purpledisc.ui.components.BackButton
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.animation.Crossfade
import android.media.MediaRouter2
import android.os.Build
import androidx.compose.ui.platform.LocalContext
import androidx.compose.material.icons.filled.SpeakerGroup
import androidx.compose.animation.core.tween
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.gestures.detectTapGestures
import dev.scharkenberg.purpledisc.ui.theme.Motion
import dev.scharkenberg.purpledisc.ui.components.sharedCover
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.util.lerp
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import dev.scharkenberg.purpledisc.ui.components.FULL_TURN
import dev.scharkenberg.purpledisc.ui.components.PlayPauseIcon
import dev.scharkenberg.purpledisc.ui.components.pressScale
import dev.scharkenberg.purpledisc.ui.theme.Move
import kotlinx.coroutines.launch
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.Surface
import dev.scharkenberg.purpledisc.ui.components.CoverTheme
import dev.scharkenberg.purpledisc.ui.components.MarqueeText
import dev.scharkenberg.purpledisc.ui.theme.Size
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Bedtime
import androidx.compose.material.icons.filled.Cast
import androidx.compose.material.icons.filled.CastConnected
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Lyrics
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material.icons.filled.Timer
import androidx.compose.material.icons.filled.TimerOff
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.LinearWavyProgressIndicator
import androidx.compose.material3.Slider
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.material3.SliderDefaults
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpSize
import androidx.compose.foundation.horizontalScroll
import androidx.compose.ui.layout.layout
import dev.scharkenberg.purpledisc.ui.components.AppChip
import androidx.compose.material3.SliderState
import androidx.compose.material3.Text
import androidx.compose.material3.DropdownMenu
import dev.scharkenberg.purpledisc.engine.FormatDetails
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.heartKey
import dev.scharkenberg.purpledisc.engine.kind
import dev.scharkenberg.purpledisc.engine.secondLine
import dev.scharkenberg.purpledisc.data.Favorites
import dev.scharkenberg.purpledisc.ui.components.liveLabel
import androidx.compose.material3.LinearProgressIndicator
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.player.PlayerState
import dev.scharkenberg.purpledisc.ui.HingeSplit
import dev.scharkenberg.purpledisc.ui.LocalFoldState
import dev.scharkenberg.purpledisc.ui.LocalWindowLayout
import dev.scharkenberg.purpledisc.ui.TwoPane
import dev.scharkenberg.purpledisc.ui.components.ActionSheet
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.HeartButton
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.LocalCollectionSheet
import dev.scharkenberg.purpledisc.ui.components.LocalTrackSheet
import dev.scharkenberg.purpledisc.ui.components.MoreButton
import dev.scharkenberg.purpledisc.ui.components.glass
import dev.scharkenberg.purpledisc.ui.components.SheetItem
import dev.scharkenberg.purpledisc.ui.components.TrackSheetRequest
import dev.scharkenberg.purpledisc.ui.components.formatDuration
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.filterNotNull
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle

private val PlaySize = 72.dp
private const val MODE_TURN_MS = 350
private const val VOLUME_STEP_MS = 33L
// The engine's choices: the sleep timer's minutes (end of track is its own row), the episode speeds.
private val SleepMinutes by lazy { Engine.choices("sleep").filter { it > 0 }.map { it.toInt() } } // constants of the engine
private val Speeds by lazy { Engine.choices("speed") }

/** A top bar with no fill, for the pages on the backdrop. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BackdropBar(title: @Composable () -> Unit, onBack: () -> Unit, actions: @Composable () -> Unit = {}) {
    TopAppBar(
        title = title,
        navigationIcon = { BackButton(onBack, Icons.Filled.KeyboardArrowDown) },
        actions = { actions() },
        colors = TopAppBarDefaults.topAppBarColors(containerColor = Color.Transparent),
    )
}

private const val SLEEP_CHECK_MS = 1000L

// The cover's largest size on this page.
private val CoverMax = 520.dp

@Composable
fun NowPlayingScreen(player: PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit, onCast: () -> Unit) {
    val state by player.state.collectAsStateWithLifecycle()
    val track = state.current
    val openSheet = LocalTrackSheet.current
    CoverTheme(track?.artworkUrl) {
        Scaffold(
            containerColor = Color.Transparent,
            contentColor = MaterialTheme.colorScheme.onSurface,
            topBar = {
                BackdropBar({}, onBack) {
                    if (track != null) MoreButton { openSheet(TrackSheetRequest(track, ListenContext.NONE)) }
                }
            },
        ) { padding ->
            if (track == null) {
                Box(Modifier.fillMaxSize().padding(padding), contentAlignment = Alignment.Center) {
                    Text(stringResource(R.string.np_nothing_playing), color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                return@Scaffold
            }
            val fold = LocalFoldState.current
            val hinge = fold.hingeBounds
            if (fold.isTableTop && hinge != null) {
                // Tabletop posture: the upright half shows the cover and the lyrics, the
                // flat half keeps the controls under the fingers.
                HingeSplit(
                    hingeBounds = hinge,
                    horizontalHinge = true,
                    modifier = Modifier.fillMaxSize().padding(padding),
                    first = {
                        Row(Modifier.fillMaxSize().padding(Space.l), horizontalArrangement = Arrangement.spacedBy(Space.l)) {
                            Box(Modifier.weight(1f).fillMaxHeight(), contentAlignment = Alignment.Center) {
                                NowCover(track.artworkUrl, Modifier.aspectRatio(1f))
                            }
                            LyricsContent(player, Modifier.weight(1f).fillMaxHeight())
                        }
                    },
                    second = {
                        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = Space.xl)) {
                            Controls(state, track, player, onNavigate, onCast)
                        }
                    },
                )
            } else if (LocalWindowLayout.current.twoPane) {
                // Landscape, a tablet or an open foldable: the cover beside the controls.
                TwoPane(Modifier.fillMaxSize().padding(padding), firstShare = 0.45f, first = {
                    Box(Modifier.fillMaxSize().padding(Space.l), contentAlignment = Alignment.Center) {
                        NowCover(track.artworkUrl, Modifier.widthIn(max = CoverMax).aspectRatio(1f))
                    }
                }, second = {
                    Column(
                        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = Space.xl),
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Controls(state, track, player, onNavigate, onCast)
                    }
                })
            } else {
                Column(
                    Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()).padding(horizontal = Space.xl),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    NowCover(track.artworkUrl, Modifier.widthIn(max = CoverMax).fillMaxWidth().aspectRatio(1f))
                    Spacer(Modifier.height(Space.xl))
                    Controls(state, track, player, onNavigate, onCast)
                }
            }
        }
    }
}

// Title and heart, the seek bar, the transport row, the row of pages and timers, and the
// volume of a Connect device.
@Composable
private fun Controls(state: PlayerState, track: Track, player: PlayerController, onNavigate: (String) -> Unit, onCast: () -> Unit) {
    var sleepSheet by remember { mutableStateOf(false) }
    var speedSheet by remember { mutableStateOf(false) }
    var sleeping by remember { mutableStateOf(Engine.sleepActive()) }
    // The timer ends by itself: the button follows the engine's remaining time, while the screen
    // is seen (no call a second in the background).
    val lifecycle = androidx.lifecycle.compose.LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(sleeping) {
        lifecycle.repeatOnLifecycle(androidx.lifecycle.Lifecycle.State.STARTED) {
            sleeping = Engine.sleepActive()
            while (sleeping) {
                delay(SLEEP_CHECK_MS)
                sleeping = Engine.sleepActive()
            }
        }
    }
    val connected = state.connectedDevice.isNotBlank()

    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            // A station's title opens its own sheet: favorite, share.
            val stationSheet = LocalCollectionSheet.current
            MarqueeText(
                track.name.ifBlank { stringResource(R.string.unknown_title) },
                style = MaterialTheme.typography.titleLarge,
                modifier = if (track.isLive) Modifier.clickable {
                    stationSheet(CollectionSheetRequest("livestream", track.id, track.station.ifBlank { track.name }, context = ListenContext("livestream", track.id)))
                } else Modifier,
            )
            val artist = track.artists.firstOrNull()
            MarqueeText(
                track.secondLine,
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = if (artist != null && artist.id.isNotEmpty()) Modifier.clickable { onNavigate(Routes.artist(artist.id, artist.name)) } else Modifier,
            )
            if (connected) {
                Text(stringResource(R.string.np_playing_on, state.connectedDevice), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else if (state.format.isNotBlank()) {
                FormatChip(state.format, state.formatChip)
            }
        }
        // A like (not an unlike): the heart pops and one ring spreads from it.
        // A station's heart is its favorite (kept on this device): the engine's key says which.
        val favs by Favorites.ids.collectAsStateWithLifecycle()
        val key = track.heartKey
        val on = key != null && key in favs
        if (!track.isEpisode && key != null) HeartButton(on, { player.toggleFavorite(track) }, tint = MaterialTheme.colorScheme.onSurface)
    }
    // A 30 s preview (a track the account cannot stream) says so.
    if (state.preview) {
        Surface(shape = MaterialTheme.shapes.small, color = MaterialTheme.colorScheme.secondaryContainer) {
            Text(stringResource(R.string.preview_chip), style = MaterialTheme.typography.labelLarge, modifier = Modifier.padding(horizontal = Space.m, vertical = Space.xs))
        }
    }

    // What the engine refuses for this item (a station: seek, shuffle, repeat, lyrics) shows
    // disabled; LIVE says why, with no standing line under the transport.
    val can = remember(track.kind) { Engine.capabilities(track.kind) }
    // An item with no position: LIVE where the seek bar stands.
    if ("seek" !in can) LiveRow(track) else SeekBar(player, state.state == Engine.PLAYING)

    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        ModeButton(state.shuffle && "shuffle" in can, { player.setShuffle(it) }, Icons.Filled.Shuffle, stringResource(R.string.cd_shuffle), turn = true, enabled = "shuffle" in can)
        AppIconButton(onClick = player::prev, enabled = state.hasPrev, nudge = -Move.nudge) {
            Icon(Icons.Filled.SkipPrevious, contentDescription = stringResource(R.string.action_previous), modifier = Modifier.size(Space.xl + Space.s))
        }
        val playPress = remember { MutableInteractionSource() }
        // On TV the page opens on Play/Pause, not on the bar's More at the top.
        val playFocus = remember { androidx.compose.ui.focus.FocusRequester() }
        if (dev.scharkenberg.purpledisc.ui.components.LocalTv.current) LaunchedEffect(Unit) {
            androidx.compose.runtime.withFrameNanos {}
            runCatching { playFocus.requestFocus() }
        }
        // The button's shape morphs as it is pressed.
        FilledIconButton(onClick = player::togglePause, shapes = IconButtonDefaults.shapes(), modifier = Modifier.size(PlaySize).focusRequester(playFocus), interactionSource = playPress) {
            PlayPauseIcon(state.state == Engine.PLAYING, stringResource(R.string.cd_play_pause), Modifier.size(Space.xl + Space.m))
        }
        AppIconButton(onClick = player::next, enabled = state.hasNext, nudge = Move.nudge) {
            Icon(Icons.Filled.SkipNext, contentDescription = stringResource(R.string.action_next), modifier = Modifier.size(Space.xl + Space.s))
        }
        ModeButton(
            state.repeatMode != 0 && "repeat" in can,
            { player.setRepeat((state.repeatMode + 1) % 3) },
            if (state.repeatMode == 2) Icons.Filled.RepeatOne else Icons.Filled.Repeat,
            // Each mode its own words for TalkBack, not one "Repeat" for off, all and one.
            stringResource(when (state.repeatMode) { 1 -> R.string.cd_repeat_all; 2 -> R.string.cd_repeat_one; else -> R.string.cd_repeat_off }),
            turn = true,
            enabled = "repeat" in can,
        )
    }

    // The pages and switches as labelled chips, in one row that scrolls past the page's margins;
    // the ones that are on are filled.
    Row(
        Modifier.fillMaxWidth().padding(vertical = Space.s).bleed(Space.xl).horizontalScroll(rememberScrollState()).padding(horizontal = Space.xl),
        horizontalArrangement = Arrangement.spacedBy(Space.s),
    ) {
        ActionChip(Icons.AutoMirrored.Filled.QueueMusic, stringResource(R.string.queue_title)) { onNavigate(Routes.QUEUE) }
        if (track.isEpisode) {
            ActionChip(Icons.Filled.Speed, stringResource(R.string.cd_speed), on = remember(speedSheet) { Engine.playbackSpeed() } != 1.0) { speedSheet = true }
        } else {
            ActionChip(Icons.Filled.Lyrics, stringResource(R.string.lyrics_title), enabled = "lyrics" in can) { onNavigate(Routes.LYRICS) }
        }
        ActionChip(if (connected) Icons.Filled.CastConnected else Icons.Filled.Cast, stringResource(R.string.cd_connect), on = connected, onClick = onCast)
        // The system's own output switcher (speaker, headphones, Bluetooth), Android 14 on.
        if (Build.VERSION.SDK_INT >= 34 && !connected) {
            val ctx = LocalContext.current
            ActionChip(Icons.Filled.SpeakerGroup, stringResource(R.string.cd_output_switcher)) { MediaRouter2.getInstance(ctx).showSystemOutputSwitcher() }
        }
        ActionChip(Icons.Filled.Bedtime, stringResource(R.string.settings_sleep_timer), on = sleeping) { sleeping = Engine.sleepActive(); sleepSheet = true }
        // The private session: filled while on (the player's mark), a tap turns it on or off.
        val private by Engine.privateSession.collectAsStateWithLifecycle()
        ActionChip(Icons.Filled.VisibilityOff, stringResource(R.string.private_title), on = private) { Engine.setPrivate(!private) }
    }

    // The player's own volume (the phone's keys set the system's), and a Connect device's.
    VolumeBar(state, player)
    state.queue.getOrNull(state.index + 1)?.let { next -> UpNext(next.track) { onNavigate(Routes.QUEUE) } }
    Spacer(Modifier.height(Space.l))

    // The sheet closes before its choice runs: the button reads the engine after the choice.
    if (sleepSheet) SleepSheet(onDismiss = { sleepSheet = false }, onSet = { sleeping = Engine.sleepActive() })
    if (speedSheet) SpeedSheet(onDismiss = { speedSheet = false })
}

@Composable
private fun ActionChip(icon: ImageVector, label: String, on: Boolean = false, enabled: Boolean = true, onClick: () -> Unit) {
    AppChip(on, onClick, { Text(label, maxLines = 1) }, enabled = enabled, leadingIcon = { Icon(icon, contentDescription = null, modifier = Modifier.size(Size.markIcon)) })
}

// Widens the content by [edge] past both sides of its place: a scrolling row runs to the page's edges.
private fun Modifier.bleed(edge: Dp) = layout { measurable, constraints ->
    val e = edge.roundToPx()
    val placeable = measurable.measure(constraints.copy(minWidth = constraints.maxWidth + 2 * e, maxWidth = constraints.maxWidth + 2 * e))
    layout(constraints.maxWidth, placeable.height) { placeable.place(-e, 0) }
}

// A slider with a thin track and a round thumb, quieter than the default over a cover; [wavy],
// the track waves up to the thumb (a playing track's position). The wave stands still: a
// moving one redraws the page at the display's full rate for as long as it is open.
@Composable
private fun ThinSlider(state: SliderState, onValueChange: (Float) -> Unit, modifier: Modifier = Modifier, onValueChangeFinished: (() -> Unit)? = null, wavy: Boolean = false) {
    val interaction = remember { MutableInteractionSource() }
    Slider(
        state = state,
        onValueChange = onValueChange,
        onValueChangeFinished = onValueChangeFinished,
        modifier = modifier,
        interactionSource = interaction,
        thumb = { SliderDefaults.Thumb(interaction, thumbSize = DpSize(Space.l, Space.l)) },
        track = {
            if (wavy) {
                LinearWavyProgressIndicator(progress = { it.coercedValueAsFraction }, modifier = Modifier.fillMaxWidth(), stopSize = 0.dp, waveSpeed = 0.dp)
            } else {
                SliderDefaults.Track(sliderState = it, modifier = Modifier.height(Space.xs), drawStopIndicator = null, thumbTrackGapSize = 0.dp)
            }
        },
    )
}

// A mode that is on or off (shuffle, repeat, timer, speed, Connect): in the accent with a dot
// under it when on; off, dimmed (shuffle, repeat) or as the buttons beside it ([offColor]).
@Composable
private fun ModeButton(
    on: Boolean,
    onToggle: (Boolean) -> Unit,
    icon: ImageVector,
    description: String,
    offColor: Color = MaterialTheme.colorScheme.onSurfaceVariant,
    turn: Boolean = false,
    enabled: Boolean = true,
) {
    // A toggle by the user turns the glyph once around; a change read from the engine does not.
    val rotation = remember { Animatable(0f) }
    val scope = rememberCoroutineScope()
    val interaction = remember { MutableInteractionSource() }
    IconToggleButton(
        checked = on,
        onCheckedChange = {
            if (turn) scope.launch { rotation.animateTo(rotation.targetValue + FULL_TURN, tween(MODE_TURN_MS)) }
            onToggle(it)
        },
        modifier = Modifier.pressScale(interaction).graphicsLayer { rotationZ = rotation.value },
        enabled = enabled,
        interactionSource = interaction,
        colors = IconButtonDefaults.iconToggleButtonColors(
            contentColor = offColor,
            checkedContentColor = MaterialTheme.colorScheme.primary,
        ),
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(icon, contentDescription = description)
            if (on) Box(Modifier.offset(y = Space.m + Space.xs).size(Space.xs).background(MaterialTheme.colorScheme.primary, CircleShape))
        }
    }
}

// The next row, as a card that opens the queue.
@Composable
private fun UpNext(track: Track, onOpen: () -> Unit) {
    Surface(onClick = onOpen, shape = MaterialTheme.shapes.medium, color = MaterialTheme.colorScheme.surfaceContainerHigh, modifier = Modifier.fillMaxWidth().padding(top = Space.m)) {
        Row(Modifier.glass(MaterialTheme.shapes.medium).padding(Space.m), verticalAlignment = Alignment.CenterVertically) {
            Artwork(track.artworkUrl, Modifier.size(Size.rowArt), shown = Size.rowArt)
            Spacer(Modifier.width(Space.m))
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.queue_next_up), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                MarqueeText(track.name, style = MaterialTheme.typography.titleSmall)
                MarqueeText(track.artistLine, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = stringResource(R.string.queue_title), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

// A station: an empty line where the seek bar would be, LIVE (or that it reconnects) under it
// where the elapsed time stands, so the play button keeps the room it has for a track.
@Composable
private fun LiveRow(track: Track) {
    LinearProgressIndicator(progress = { 0f }, modifier = Modifier.fillMaxWidth().padding(vertical = Space.m), drawStopIndicator = {})
    Row(Modifier.fillMaxWidth()) {
        Surface(shape = MaterialTheme.shapes.small, color = MaterialTheme.colorScheme.primaryContainer) {
            Text(liveLabel(track), style = MaterialTheme.typography.labelLarge, modifier = Modifier.padding(horizontal = Space.m, vertical = Space.xs))
        }
    }
}

// The position moves the thumb unless it is held; the times follow the thumb.
@Composable
private fun SeekBar(player: PlayerController, playing: Boolean) {
    val slider = remember { SliderState() }
    val haptic = LocalHapticFeedback.current
    val durationMs by remember(player) { player.progress.map { it.durationMs }.distinctUntilChanged() }.collectAsStateWithLifecycle(0L)
    LaunchedEffect(player) {
        player.progress.collect { p ->
            if (!slider.isDragging && p.durationMs > 0) slider.value = (p.positionMs.toFloat() / p.durationMs).coerceIn(0f, 1f)
        }
    }
    ThinSlider(slider, {
        // A tick as the thumb reaches either end.
        if ((it == 0f || it == 1f) && it != slider.value) haptic.performHapticFeedback(HapticFeedbackType.GestureThresholdActivate)
        slider.value = it
    }, onValueChangeFinished = { player.seek((slider.value * durationMs).toLong()) }, wavy = playing && !slider.isDragging)
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(formatDuration((slider.value * durationMs).toLong()), style = MaterialTheme.typography.labelSmall)
        Text(formatDuration(durationMs), style = MaterialTheme.typography.labelSmall)
    }
}

// Drags fire on every frame; they reach the device at most ~30 times a second.
@Composable
private fun VolumeBar(state: PlayerState, player: PlayerController) {
    val slider = remember { SliderState(state.volume.toFloat().coerceIn(0f, 1f)) }
    if (!slider.isDragging) slider.value = state.volume.toFloat().coerceIn(0f, 1f)
    val pending = remember { MutableStateFlow<Float?>(null) }
    LaunchedEffect(Unit) {
        pending.filterNotNull().conflate().collect {
            player.setVolume(it.toDouble())
            delay(VOLUME_STEP_MS)
        }
    }
    // A double tap goes back to 100% (the curve is cubic: 80% is already -6 dB).
    val full = Modifier.pointerInput(Unit) { detectTapGestures(onDoubleTap = { slider.value = 1f; pending.value = 1f }) }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Icon(Icons.AutoMirrored.Filled.VolumeUp, contentDescription = stringResource(R.string.cd_volume), tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = full)
        Spacer(Modifier.size(Space.s))
        ThinSlider(slider, { slider.value = it; pending.value = it }, Modifier.weight(1f))
        Spacer(Modifier.size(Space.s))
        // The percent while dragged; its place is kept so the slider does not move. On TV, moved by
        // the remote, it always shows, and OK on it goes back to 100%.
        val percent = remember { java.text.NumberFormat.getPercentInstance() }
        val tv = dev.scharkenberg.purpledisc.ui.components.LocalTv.current
        Text(
            percent.format(slider.value.toDouble()),
            style = MaterialTheme.typography.labelSmall,
            modifier = if (tv) Modifier.clickable { slider.value = 1f; pending.value = 1f } else full.alpha(if (slider.isDragging) 1f else 0f),
        )
    }
}

// The sleep timer's choices; the state is read each time the sheet opens.
@Composable
private fun SleepSheet(onDismiss: () -> Unit, onSet: () -> Unit) {
    val active = remember { Engine.sleepActive() }
    val status = when {
        Engine.sleepEndOfTrack() -> stringResource(R.string.sleep_desc_end)
        active -> {
            val min = ((Engine.sleepRemainingMs() + 59_999L) / 60_000L).toInt()
            pluralStringResource(R.plurals.pauses_in_minutes, min, min)
        }
        else -> stringResource(R.string.sleep_desc_off)
    }
    ActionSheet(onDismiss, header = {
        ListItem(
            supportingContent = { Text(status) },
            colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
        ) { Text(stringResource(R.string.settings_sleep_timer), style = MaterialTheme.typography.titleMedium) }
    }) { close ->
        SleepMinutes.forEach { m ->
            SheetItem(Icons.Filled.Timer, pluralStringResource(R.plurals.pauses_in_minutes, m, m)) { close { Engine.setSleepTimer(m, endOfTrack = false); onSet() } }
        }
        SheetItem(Icons.Filled.Timer, stringResource(R.string.sleep_desc_end)) { close { Engine.setSleepTimer(0, endOfTrack = true); onSet() } }
        if (active) SheetItem(Icons.Filled.TimerOff, stringResource(R.string.sleep_turn_off)) { close { Engine.cancelSleepTimer(); onSet() } }
    }
}

@Composable
private fun SpeedSheet(onDismiss: () -> Unit) {
    val current = remember { Engine.playbackSpeed() }
    ActionSheet(onDismiss, header = {
        ListItem(colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
            Text(stringResource(R.string.cd_speed), style = MaterialTheme.typography.titleMedium)
        }
    }) { close ->
        Speeds.forEach { s ->
            val label = "${java.text.NumberFormat.getInstance().apply { maximumFractionDigits = 2 }.format(s)}×"
            ListItem(
                selected = s == current,
                onClick = { close { Engine.setPlaybackSpeed(s) } },
                colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) { Text(label) }
        }
    }
}

// The playing cover on a soft shadow, crossfading into the next track's.
@Composable
private fun NowCover(url: String?, modifier: Modifier) {
    val shape = MaterialTheme.shapes.large
    Crossfade(url, modifier.sharedCover(url).shadow(Size.coverShadow, shape), animationSpec = tween(Motion.COVER), label = "cover") { u ->
        Artwork(u, Modifier.fillMaxSize(), shape = shape, shown = CoverMax)
    }
}

/**
 * The stream's codec as a chip ("MP3", "FLAC"); a tap shows the rest, read from the engine as it
 * opens: the stream as it plays, what else its decoder found or a preview, and the quality setting
 * when a track plays below it.
 */
@Composable
private fun FormatChip(format: String, chip: String) {
    var open by remember { mutableStateOf(false) }
    var details by remember { mutableStateOf<FormatDetails?>(null) }
    LaunchedEffect(open) { if (open) details = Engine.formatDetails() }
    Box {
        Surface(
            onClick = { open = true },
            shape = MaterialTheme.shapes.extraSmall,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            modifier = Modifier.padding(top = Space.xs),
        ) {
            Text(
                chip,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.glass(MaterialTheme.shapes.extraSmall).padding(horizontal = Space.s, vertical = 2.dp),
            )
        }
        // Facts to read, not actions: a raised panel with an outline, so it stands off the cover's
        // dark gradient, and plain lines, each fact once (the engine's Details).
        DropdownMenu(
            expanded = open,
            onDismissRequest = { open = false },
            shape = MaterialTheme.shapes.medium,
            containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
            shadowElevation = 8.dp,
        ) {
            val d = details
            Column(Modifier.padding(horizontal = Space.m, vertical = Space.s), verticalArrangement = Arrangement.spacedBy(Space.xs)) {
                Text(d?.label?.ifBlank { null } ?: format, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface)
                val facts = listOfNotNull(
                    d?.detail?.takeIf { it.isNotBlank() },
                    if (d?.preview == true) stringResource(R.string.preview_chip) else null,
                )
                if (facts.isNotEmpty()) {
                    Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                d?.setting?.takeIf { it.isNotBlank() }?.let {
                    Text(stringResource(R.string.format_setting, it), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}
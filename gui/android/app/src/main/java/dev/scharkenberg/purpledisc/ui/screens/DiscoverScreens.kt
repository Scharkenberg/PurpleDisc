package dev.scharkenberg.purpledisc.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.GroupAdd
import androidx.compose.material.icons.filled.Groups
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Quiz
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Badge
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.unit.dp
import androidx.compose.ui.Modifier
import androidx.compose.material.icons.filled.Explore
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.Album
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Inbox
import dev.scharkenberg.purpledisc.engine.InboxItem
import dev.scharkenberg.purpledisc.engine.MonthRecap
import dev.scharkenberg.purpledisc.ui.components.AppChip
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.MediaCard
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.glass
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.readableWidth
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.launch
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Locale

/** Opens a route from deep in a page that was given no navigation of its own. */
val LocalNavigate = androidx.compose.runtime.staticCompositionLocalOf<(String) -> Unit> { {} }

// The formatters, made again when the language changed (they are read on the main thread only).
private var formatLocale: Locale? = null
private lateinit var monthFormat: SimpleDateFormat
private lateinit var mediumDate: DateFormat
private lateinit var monthYearFormat: SimpleDateFormat
private fun formats() {
    val l = Locale.getDefault()
    if (l == formatLocale) return
    formatLocale = l
    monthFormat = SimpleDateFormat("LLLL", l)
    mediumDate = DateFormat.getDateInstance(DateFormat.MEDIUM, l)
    monthYearFormat = SimpleDateFormat(android.text.format.DateFormat.getBestDateTimePattern(l, "MMMMy"), l)
}
private val rfc3339 = listOf("yyyy-MM-dd'T'HH:mm:ss.SSSX", "yyyy-MM-dd'T'HH:mm:ssX").map { SimpleDateFormat(it, Locale.ROOT) }

/** A month's name in the reader's language, standalone ("November"). */
fun monthName(month: Int): String {
    formats()
    return monthFormat.format(Calendar.getInstance().apply { set(2000, month - 1, 1) }.time)
}

/** A month of a year as the reader's language writes it ("May 2026", "2026年5月"). */
fun monthYear(year: Int, month: Int): String {
    formats()
    return monthYearFormat.format(Calendar.getInstance().apply { set(year, month - 1, 1) }.time)
}

/** An RFC 3339 time, with or without its fraction, as the reader's medium date in their zone
 *  ("Jun 9, 2027"); its date part when unreadable. (java.time needs API 26: minSdk is 24.) */
fun shortDate(iso: String): String {
    formats()
    return rfc3339.firstNotNullOfOrNull { f -> runCatching { f.parse(iso) }.getOrNull() }?.let(mediumDate::format) ?: iso.take(10)
}

/** The route an item of [kind] ("album", "artist", ...) opens at, null for one played in place. */
fun routeOf(kind: String, id: String, name: String = ""): String? = when (kind) {
    "album" -> Routes.album(id, name)
    "artist" -> Routes.artist(id, name)
    "playlist" -> Routes.playlist(id, name)
    "podcast" -> Routes.podcast(id, name)
    "channel" -> Routes.channel(id)
    "story" -> if (id == "mdy" || id == "mdy-recap") Routes.RECAP else null
    else -> null
}

/** Opens what an item names: its page; a track or a live station plays here; else its link in
 * the browser. [title], [subtitle] and [picture] are the card's, so what opens is named at once. */
fun openLinked(context: android.content.Context, kind: String, id: String, title: String, subtitle: String, picture: String, link: String, onNavigate: (String) -> Unit) {
    val route = routeOf(kind, id, title)
    val player = (context.applicationContext as dev.scharkenberg.purpledisc.PurpleDiscApplication).player
    when {
        route != null -> onNavigate(route)
        kind == "track" && id.isNotEmpty() -> player.playSingle(
            dev.scharkenberg.purpledisc.engine.Track(id = id, name = title, durationMs = 0L, artists = emptyList(), artistLine = subtitle,
                albumName = "", artworkUrl = picture, explicit = false),
            dev.scharkenberg.purpledisc.engine.ListenContext.NONE)
        kind == "live" && id.isNotEmpty() -> dev.scharkenberg.purpledisc.engine.Station(id, title, "", picture, true).let { player.playStation(it, listOf(it)) }
        link.isNotEmpty() -> openLink(context, link)
    }
}

/** My Deezer recaps: the year's story while Deezer has one, the year on Deezer (its channel, open
 * to everyone), then the months Deezer unlocked, newest first. */
@Composable
fun MonthsScreen(onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val (load, retry) = rememberLoad("months") { Engine.monthRecaps() }
    val year by androidx.compose.runtime.produceState(false) { value = Engine.recapAvailable() }
    Scaffold(topBar = { PageBar(stringResource(R.string.recaps_title), onBack) }) { padding ->
        LoadView(load, retry, Icons.Filled.CalendarMonth, stringResource(R.string.web_none), Modifier.padding(padding), isEmpty = { false }) { months ->
            LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
                if (year) item(key = "year") {
                    ListItem(modifier = Modifier.clickable { onNavigate(Routes.RECAP) },
                        leadingContent = { Icon(Icons.Filled.AutoAwesome, contentDescription = null, Modifier.size(Size.rowArt), tint = MaterialTheme.colorScheme.primary) },
                        supportingContent = { Text(stringResource(R.string.recap_entry_text)) },
                    ) { Text(stringResource(R.string.recap_entry_title, Engine.recapYear().toString())) }
                }
                item(key = "channel") {
                    ListItem(modifier = Modifier.clickable { onNavigate(Routes.channel("channels/mydeezeryear")) },
                        leadingContent = { Icon(Icons.Filled.Explore, contentDescription = null, Modifier.size(Size.rowArt), tint = MaterialTheme.colorScheme.primary) },
                        supportingContent = { Text(Engine.text("recapChannelLine")) },
                    ) { Text(Engine.text("recapChannel")) }
                }
                if (months.isNotEmpty()) item(key = "months") { SectionHeader(stringResource(R.string.month_title)) }
                items(months, key = { "${it.year}-${it.month}" }) { m ->
                    val title = "${monthName(m.month)} ${m.year}"
                    ListItem(
                        modifier = Modifier.clickable { onNavigate(Routes.month(m.year, m.month)) }, // unlocked months only
                        leadingContent = {
                            BadgedBox(badge = { if (!m.seen) Badge() }) {
                                if (m.picture.isNotEmpty()) Artwork(m.picture, Modifier.size(Size.rowArt), shape = CircleShape, shown = Size.rowArt)
                                else Icon(Icons.Filled.CalendarMonth, contentDescription = null, Modifier.size(Size.rowArt))
                            }
                        },
                        supportingContent = {
                            Text(m.message, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        },
                    ) { Text(title) }
                }
            }
        }
    }
}

/** The Library's banner for the newest month while it is unlocked and not opened yet. */
@Composable
fun MonthBanner(onNavigate: (String) -> Unit) {
    var month by remember { mutableStateOf<MonthRecap?>(null) }
    // Read once a session (the kept reply), the newest month only.
    val newest = rememberLoad("month") { Engine.monthRecaps(1) }.first
    LaunchedEffect(newest) { month = (newest as? dev.scharkenberg.purpledisc.ui.components.Load.Ready)?.value?.firstOrNull()?.takeIf { it.available && !it.seen } }
    val m = month ?: return
    ElevatedCard(onClick = { month = null; dev.scharkenberg.purpledisc.data.Library.drop("month"); onNavigate(Routes.month(m.year, m.month)) },
        modifier = Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s)) {
        Row(Modifier.padding(Space.m), verticalAlignment = Alignment.CenterVertically) {
            if (m.picture.isNotEmpty()) Artwork(m.picture, Modifier.size(Size.rowArt), shape = CircleShape, shown = Size.rowArt)
            else Icon(Icons.Filled.CalendarMonth, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
            Column(Modifier.weight(1f).padding(start = Space.m)) {
                Text(stringResource(R.string.month_unlocked, monthName(m.month)), style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.month_banner), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            // Closed: the kept reply marks the month seen, so the banner does not come back.
            IconButton(onClick = {
                month = null
                dev.scharkenberg.purpledisc.data.Library.store("month", listOf(m.copy(seen = true)))
            }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.action_close)) }
        }
    }
}

/** Home's bell: the notification center, with a badge for the entries since the last look. */
@Composable
fun InboxButton(onNavigate: (String) -> Unit) {
    // The center's read, kept for the session: the page shares it and clears the count.
    val unseen = (rememberLoad("inbox") { Engine.inbox() }.first as? dev.scharkenberg.purpledisc.ui.components.Load.Ready)?.value?.unseen ?: 0
    val label = if (unseen > 0) stringResource(R.string.inbox_new, unseen) else stringResource(R.string.inbox_title)
    // Not an IconButton: it clips what it holds to its circle, which cut the count off the bell's
    // corner. The same 48 dp target and round ripple, with the badge free to stand out.
    androidx.compose.foundation.layout.Box(
        Modifier
            .size(48.dp)
            .clickable(
                interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                indication = androidx.compose.material3.ripple(bounded = false, radius = 20.dp),
                role = androidx.compose.ui.semantics.Role.Button,
                onClick = { onNavigate(Routes.INBOX) },
            )
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        BadgedBox(badge = { if (unseen > 0) Badge { Text(if (unseen > 9) "9+" else unseen.toString()) } }) {
            Icon(Icons.Filled.Notifications, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

/** The notification center: new releases of the artists the account follows, as Deezer words them. */
@Composable
fun InboxScreen(onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val (load, retry) = rememberLoad("inbox") { Engine.inbox() }
    // What came since the last look stays marked while the page shows; the look is recorded now.
    LaunchedEffect(load) {
        val inbox = (load as? dev.scharkenberg.purpledisc.ui.components.Load.Ready)?.value ?: return@LaunchedEffect
        if (inbox.unseen == 0) return@LaunchedEffect
        Engine.inboxSeen()
        dev.scharkenberg.purpledisc.data.Library.store("inbox", inbox.copy(unseen = 0)) // the bell's count with it
    }
    Scaffold(topBar = { PageBar(stringResource(R.string.inbox_title), onBack) }) { padding ->
        LoadView(load, retry, Icons.Filled.Notifications, stringResource(R.string.inbox_empty), Modifier.padding(padding), isEmpty = { it.items.isEmpty() }) { inbox: Inbox ->
            LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
                items(inbox.items, key = { it.id }) { n ->
                    // An episode (or another kind without a page here) opens its deezer.com page.
                    val link = if (n.kind.isNotEmpty() && n.itemId.isNotEmpty() && routeOf(n.kind, n.itemId) == null && n.kind != "track" && n.kind != "live")
                        Engine.itemShareURL(n.kind, n.itemId) else ""
                    InboxRow(n, opens = n.itemId.isNotEmpty() && (routeOf(n.kind, n.itemId) != null || n.kind == "track" || n.kind == "live" || link.isNotEmpty())) {
                        openLinked(context, n.kind, n.itemId, n.title, n.subtitle, n.picture, link, onNavigate)
                    }
                }
            }
        }
    }
}

@Composable
private fun InboxRow(n: InboxItem, opens: Boolean, onClick: () -> Unit) {
    ListItem(
        modifier = Modifier.clickable(enabled = opens, onClick = onClick),
        leadingContent = { Artwork(n.picture, Modifier.size(Size.rowArt), shape = MaterialTheme.shapes.small, shown = Size.rowArt) },
        overlineContent = { if (n.footer.isNotEmpty()) Text(n.footer, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        supportingContent = { if (n.subtitle.isNotEmpty()) Text(n.subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        trailingContent = { if (!n.read) Box(Modifier.size(Space.s).background(MaterialTheme.colorScheme.primary, CircleShape)) },
    ) { Text(n.title, maxLines = 2, overflow = TextOverflow.Ellipsis) }
}

/** A row of albums under a header ("New releases", "Other versions"); nothing while empty. */
@Composable
fun AlbumShelf(title: String, albums: List<Album>, onNavigate: (String) -> Unit) {
    if (albums.isEmpty()) return
    Column {
        SectionHeader(title)
        CardRow(albums, { it.id }) { a ->
            MediaCard(a.name, a.artistLine, a.artworkUrl, onClick = { onNavigate(Routes.album(a.id, a.name)) }, favorite = "album" to a.id, menu = CollectionSheetRequest("album", a.id, a.name))
        }
    }
}

/** An album page's other versions (deluxe, anniversary, live, ...), under its tracks. */
@Composable
fun AlbumVersions(albumId: String) {
    // Kept: scrolling back or coming back does not read them again.
    val versions = (rememberLoad("versions:$albumId") { Engine.albumVersions(albumId) }.first as? dev.scharkenberg.purpledisc.ui.components.Load.Ready)?.value.orEmpty()
    AlbumShelf(stringResource(R.string.album_versions), versions, LocalNavigate.current)
}

/** Home's tiles for Deezer's web features: the music quizzes and the AI playlist. */
@Composable
fun WebFeatureTiles(onNavigate: (String) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
        WebTile(Icons.Filled.Quiz, stringResource(R.string.quiz_title), stringResource(R.string.quiz_text), Modifier.weight(1f)) { onNavigate(Routes.web("quiz", "")) }
        WebTile(Icons.Filled.AutoAwesome, stringResource(R.string.ai_playlist_title), stringResource(R.string.ai_playlist_text), Modifier.weight(1f)) { onNavigate(Routes.web("aiplaylist", "")) }
    }
}

@Composable
private fun WebTile(icon: androidx.compose.ui.graphics.vector.ImageVector, title: String, text: String, modifier: Modifier, onClick: () -> Unit) {
    // As Home's Flow and Charts tiles above them.
    Card(onClick, modifier.heightIn(min = Size.quickTile), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerHigh)) {
        Column(Modifier.padding(Space.m)) {
            Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
            Text(title, style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = Space.s))
            Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Home's tuner for one of the account's Flows: its genres on or off, saved to the account. */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun FlowTuneSheet(moods: List<Pair<String, String>>, start: String, onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    var flow by remember { mutableStateOf(start.ifEmpty { moods.firstOrNull()?.first.orEmpty() }) }
    val changed = remember(flow) { mutableStateMapOf<String, Boolean>() }
    val (load, retry) = rememberLoad("flowTuning:$flow") { Engine.flowTuning(flow) }
    dev.scharkenberg.purpledisc.ui.components.GlassSheet(onDismiss) {
        Text(stringResource(R.string.flow_tune), style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(horizontal = Space.l))
        LazyRow(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = Space.l, vertical = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
            items(moods, key = { it.first }) { (id, title) -> AppChip(selected = id == flow, onClick = { flow = id }, label = { Text(title) }) }
        }
        val title = moods.firstOrNull { it.first == flow }?.second.orEmpty()
        Text(stringResource(R.string.flow_tune_text, title), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = Space.l))
        Box(Modifier.weight(1f, fill = false).heightIn(min = Size.quickTile)) {
            LoadView(load, retry, Icons.Filled.Tune, stringResource(R.string.web_none), isEmpty = { it.isEmpty() }) { clusters ->
                FlowRow(Modifier.verticalScroll(rememberScrollState()).padding(Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                    clusters.forEach { c ->
                        val on = changed[c.id] ?: c.on
                        FilterChip(selected = on, onClick = { changed[c.id] = !on }, label = { Text(c.title) })
                    }
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(Space.l), horizontalArrangement = Arrangement.End) {
            // The kept genres go with a save or reset (the tuner read them again stale), and a
            // refusal is said.
            val tuneContext = LocalContext.current
            fun refused() = android.widget.Toast.makeText(tuneContext, tuneContext.getString(R.string.load_failed), android.widget.Toast.LENGTH_SHORT).show()
            TextButton(onClick = { scope.launch {
                if (Engine.setFlowTuning(flow, emptyMap(), reset = true)) { changed.clear(); dev.scharkenberg.purpledisc.data.Library.drop("flowTuning:$flow") } else refused()
            } }) { Text(stringResource(R.string.action_reset)) }
            TextButton(enabled = changed.isNotEmpty(), onClick = {
                val set = changed.toMap()
                val tuned = flow
                scope.launch {
                    if (Engine.setFlowTuning(tuned, set)) {
                        dev.scharkenberg.purpledisc.data.Library.drop("flowTuning:$tuned")
                        onDismiss()
                    } else refused()
                }
            }) { Text(stringResource(R.string.action_save)) }
        }
    }
}

/** Report a problem with a track to Deezer's catalog team; [onMessage] thanks when it went. The
 *  report runs in [scope], which outlives the dialog. */
@Composable
fun ReportDialog(trackId: String, scope: kotlinx.coroutines.CoroutineScope, onMessage: (String) -> Unit, onDismiss: () -> Unit) {
    var problem by remember { mutableStateOf<String?>(null) }
    // The engine's codes and labels.
    val problems by produceState(emptyList<Pair<String, String>>()) { value = Engine.trackProblems() }
    val thanks = stringResource(R.string.report_sent)
    val failedText = stringResource(R.string.load_failed)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.report_title)) },
        text = {
            Column {
                problems.forEach { (p, label) ->
                    Row(Modifier.fillMaxWidth().clickable { problem = p }, verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = problem == p, onClick = { problem = p })
                        Text(label)
                    }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = problem != null, onClick = {
                val p = problem ?: return@TextButton
                onDismiss()
                scope.launch { onMessage(if (Engine.reportTrack(trackId, p)) thanks else failedText) }
            }) { Text(stringResource(R.string.report_title)) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) } },
    )
}

/** An artist page's biography (a few lines, all on a tap) and next concerts (Deezer's page on a tap). */
@Composable
fun ArtistAboutSection(artistId: String) {
    // Kept: scrolling back or coming back does not read it again.
    val a = (rememberLoad("about:$artistId") { Engine.artistAbout(artistId) }.first as? dev.scharkenberg.purpledisc.ui.components.Load.Ready)?.value ?: return
    val context = LocalContext.current
    Column {
    if (a.concerts.isNotEmpty()) {
        SectionHeader(stringResource(R.string.artist_concerts))
        a.concerts.forEach { c ->
            ListItem(
                modifier = Modifier.clickable { runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("https://www.deezer.com/concert/${c.id}"))) } },
                leadingContent = { Icon(Icons.Filled.Event, contentDescription = null) },
                overlineContent = { Text(shortDate(c.date)) },
                supportingContent = { Text(c.where, maxLines = 1, overflow = TextOverflow.Ellipsis) },
            ) { Text(c.name, maxLines = 2, overflow = TextOverflow.Ellipsis) }
        }
    }
    if (a.bio.isNotEmpty()) {
        SectionHeader(stringResource(R.string.artist_bio))
        var open by remember { mutableStateOf(false) }
        // Plain text from the engine.
        val text = a.bio
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = if (open) Int.MAX_VALUE else BIO_LINES,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.fillMaxWidth().clickable { open = !open }.animateContentSize().padding(horizontal = Space.l, vertical = Space.s),
        )
    }
    }
}

private const val BIO_LINES = 4

/**
 * Music Together, Deezer's Shaker: the account's groups, each with its mix (once a friend
 * joined), its group playlist, an invite link and a way out; a new group, or one joined by link.
 */
@Composable
fun GroupsScreen(player: dev.scharkenberg.purpledisc.player.PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val (load, retry) = rememberLoad("groups") { Engine.groups() }
    var link by remember { mutableStateOf("") }
    var leaving by remember { mutableStateOf<dev.scharkenberg.purpledisc.engine.Group?>(null) }
    val failed = stringResource(R.string.load_failed)
    fun change(action: String, group: String) = scope.launch {
        if (Engine.groupChange(action, group)) retry() else android.widget.Toast.makeText(context, failed, android.widget.Toast.LENGTH_SHORT).show()
    }
    Scaffold(topBar = {
        PageBar(stringResource(R.string.together_title), onBack) {
            AppIconButton(onClick = { scope.launch { if (Engine.createGroup() != null) retry() else android.widget.Toast.makeText(context, failed, android.widget.Toast.LENGTH_SHORT).show() } }) {
                Icon(Icons.Filled.GroupAdd, contentDescription = stringResource(R.string.together_create))
            }
        }
    }) { padding ->
        LazyColumn(Modifier.fillMaxSize().padding(padding).readableWidth(), contentPadding = listEnd()) {
            item(key = "join") {
                Row(Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s), verticalAlignment = Alignment.CenterVertically) {
                    androidx.compose.material3.OutlinedTextField(link, { link = it }, Modifier.weight(1f), singleLine = true,
                        label = { Text(stringResource(R.string.together_join_hint)) })
                    TextButton(enabled = link.isNotBlank(), onClick = { change("join", link.trim()); link = "" }) { Text(stringResource(R.string.together_join)) }
                }
            }
            item(key = "list") {
                LoadView(load, retry, Icons.Filled.Groups, stringResource(R.string.together_empty), isEmpty = { it.isEmpty() }) { groups ->
                    Column { groups.forEach { g -> GroupCard(g, player, onNavigate, onInvite = {
                        runCatching { context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, g.link), null)) }
                    }, onRefresh = { change("refresh", g.id) }, onLeave = { leaving = g }) } }
                }
            }
        }
    }
    leaving?.let { g ->
        AlertDialog(
            onDismissRequest = { leaving = null },
            title = { Text(g.name) },
            text = { Text(stringResource(R.string.together_leave)) },
            confirmButton = { TextButton(onClick = { leaving = null; change("leave", g.id) }) { Text(stringResource(R.string.together_leave)) } },
            dismissButton = { TextButton(onClick = { leaving = null }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

@Composable
private fun GroupCard(
    g: dev.scharkenberg.purpledisc.engine.Group,
    player: dev.scharkenberg.purpledisc.player.PlayerController,
    onNavigate: (String) -> Unit,
    onInvite: () -> Unit,
    onRefresh: () -> Unit,
    onLeave: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    ElevatedCard(Modifier.fillMaxWidth().padding(horizontal = Space.l, vertical = Space.s)) {
        Column(Modifier.glass(MaterialTheme.shapes.medium).padding(Space.m)) {
            Text(g.name, style = MaterialTheme.typography.titleMedium)
            Text(g.members.joinToString(", "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (!g.ready) Text(stringResource(R.string.together_waiting), style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(top = Space.xs))
            FlowRow(Modifier.padding(top = Space.s), horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                if (g.ready) TextButton(onClick = { scope.launch {
                    val mix = Engine.groupMix(g.id)?.takeIf { it.isNotEmpty() }
                    if (mix != null) player.playQueue(mix, 0, dev.scharkenberg.purpledisc.engine.ListenContext.NONE)
                    else android.widget.Toast.makeText(context, context.getString(R.string.load_failed), android.widget.Toast.LENGTH_SHORT).show()
                } }) {
                    Text(stringResource(R.string.together_mix))
                }
                if (g.playlist.isNotEmpty()) TextButton(onClick = { onNavigate(Routes.playlist(g.playlist, g.name)) }) { Text(stringResource(R.string.together_playlist)) }
                TextButton(onClick = onInvite) { Text(stringResource(R.string.together_invite)) }
                if (g.ready) TextButton(onClick = onRefresh) { Text(stringResource(R.string.together_refresh)) }
                TextButton(onClick = onLeave) { Text(stringResource(R.string.together_leave)) }
            }
        }
    }
}
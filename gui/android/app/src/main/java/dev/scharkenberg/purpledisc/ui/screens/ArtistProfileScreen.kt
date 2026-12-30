package dev.scharkenberg.purpledisc.ui.screens

import dev.scharkenberg.purpledisc.ui.components.ButtonLabel
import dev.scharkenberg.purpledisc.ui.components.CollectionSheetRequest
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.AppButton
import androidx.compose.foundation.interaction.MutableInteractionSource
import dev.scharkenberg.purpledisc.ui.components.pressScale
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Block
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Radio
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.Icon
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.ui.LocalWindowLayout
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.engine.ArtistPage
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ListenContext
import dev.scharkenberg.purpledisc.player.PlayerController
import dev.scharkenberg.purpledisc.ui.components.ActionSheet
import dev.scharkenberg.purpledisc.ui.components.Artwork
import dev.scharkenberg.purpledisc.ui.components.ButtonIcon
import dev.scharkenberg.purpledisc.ui.components.LoadView
import dev.scharkenberg.purpledisc.ui.components.LocalOfflineMode
import dev.scharkenberg.purpledisc.ui.components.MediaCard
import dev.scharkenberg.purpledisc.ui.components.MoreButton
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.components.SheetItem
import dev.scharkenberg.purpledisc.ui.components.TrackRow
import dev.scharkenberg.purpledisc.ui.components.rememberLoad
import dev.scharkenberg.purpledisc.ui.components.Load
import dev.scharkenberg.purpledisc.ui.components.WashedBar
import dev.scharkenberg.purpledisc.ui.components.WashedHeader
import dev.scharkenberg.purpledisc.ui.components.rememberWash
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import dev.scharkenberg.purpledisc.ui.components.shareLink
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.launch
import dev.scharkenberg.purpledisc.ui.components.FavoriteHeart

/** An artist: round header, top tracks, albums and related artists, from one engine call. */
@Composable
fun ArtistProfileScreen(artistId: String, artistName: String, player: PlayerController, onBack: () -> Unit, onNavigate: (String) -> Unit) {
    val (load, retry) = rememberLoad("artist:$artistId") { Engine.artistProfile(artistId) }
    val list = rememberLazyListState()
    val picture = (load as? Load.Ready)?.value?.artist?.artworkUrl
    val wash = rememberWash(picture)
    Scaffold(topBar = { WashedBar((load as? Load.Ready)?.value?.artist?.name?.ifBlank { null } ?: artistName, list, wash, onBack) }) { padding ->
        LoadView(load, retry, Icons.Filled.Person, stringResource(R.string.artist_load_error), Modifier.padding(padding)) { page ->
            val context = ListenContext("artist_top", artistId)
            // A wide window: the artist holds still on the left, the music scrolls on the right.
            val split = LocalWindowLayout.current.twoPane
            Row(Modifier.fillMaxSize().padding(padding)) {
            if (split) {
                Column(Modifier.weight(0.38f).fillMaxHeight().verticalScroll(rememberScrollState())) { WashedHeader(wash) { ArtistHeader(page, artistName, player, context) } }
            }
            LazyColumn(Modifier.weight(if (split) 0.62f else 1f).fillMaxHeight(), state = list, contentPadding = listEnd()) {
                if (!split) item { WashedHeader(wash) { ArtistHeader(page, artistName, player, context) } }
                if (page.top.isNotEmpty()) {
                    item { SectionHeader(stringResource(R.string.section_top_tracks)) }
                    itemsIndexed(page.top, key = { _, t -> t.id }) { i, t ->
                        TrackRow(t, player, context, onClick = { player.playQueue(page.top, i, context) })
                    }
                }
                if (page.albums.isNotEmpty()) {
                    item { SectionHeader(stringResource(R.string.section_albums)) }
                    item { CardRow(page.albums, { it.id }) { a -> MediaCard(a.name, a.artistLine, a.artworkUrl, { onNavigate(Routes.album(a.id, a.name)) }, favorite = "album" to a.id, menu = CollectionSheetRequest("album", a.id, a.name)) } }
                }
                if (page.related.isNotEmpty()) {
                    item { SectionHeader(stringResource(R.string.section_related_artists)) }
                    item {
                        CardRow(page.related, { it.id }) { a ->
                            val fans = if (a.nbFans > 0) pluralStringResource(R.plurals.n_fans, a.nbFans, a.nbFans) else ""
                            MediaCard(a.name, fans, a.artworkUrl, { onNavigate(Routes.artist(a.id, a.name)) }, round = true, favorite = "artist" to a.id)
                        }
                    }
                }
                item(key = "about") { if (!LocalOfflineMode.current) ArtistAboutSection(page.artist.id) }
            }
            }
        }
    }
}

@Composable
private fun ArtistHeader(page: ArtistPage, fallbackName: String, player: PlayerController, context: ListenContext) {
    val a = page.artist
    val scope = rememberCoroutineScope()
    val offlineMode = LocalOfflineMode.current
    var more by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(Space.l), horizontalAlignment = Alignment.CenterHorizontally) {
        Artwork(a.artworkUrl, Modifier.size(Size.cover).shadow(Size.coverShadow, CircleShape), shape = CircleShape, shown = Size.cover)
        Spacer(Modifier.height(Space.l))
        Text(a.name.ifBlank { fallbackName }, style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
        if (a.nbFans > 0) {
            Text(pluralStringResource(R.plurals.n_fans, a.nbFans, a.nbFans), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (page.top.isNotEmpty()) {
            Spacer(Modifier.height(Space.l))
            // Play and Shuffle as one pair, then ⋮, which holds the favorite and the radio: no row
            // of their own.
            Row(Modifier.fillMaxWidth().height(androidx.compose.foundation.layout.IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(Space.s), verticalAlignment = Alignment.CenterVertically) {
                AppButton(onClick = { player.playQueue(page.top, 0, context, shuffle = false) }, modifier = Modifier.weight(1f).fillMaxHeight()) {
                    ButtonIcon(Icons.Filled.PlayArrow)
                    ButtonLabel(stringResource(R.string.action_play))
                }
                AppButton(tonal = true, onClick = { player.playQueue(page.top, page.top.indices.random(), context, shuffle = true) }, modifier = Modifier.weight(1f).fillMaxHeight()) {
                    ButtonIcon(Icons.Filled.Shuffle)
                    ButtonLabel(stringResource(R.string.btn_shuffle))
                }
                MoreButton { more = true }
            }
        } else {
            MoreButton { more = true }
        }
    }
    if (more) {
        val ctx = LocalContext.current
        ActionSheet(onDismiss = { more = false }) { close ->
            if (!offlineMode) {
                val favs by dev.scharkenberg.purpledisc.data.Favorites.ids.collectAsState()
                val fav = dev.scharkenberg.purpledisc.data.Favorites.key("artist", a.id) in favs
                SheetItem(if (fav) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder, stringResource(if (fav) R.string.menu_remove_favorite else R.string.menu_add_favorite)) {
                    close { scope.launch { dev.scharkenberg.purpledisc.data.Favorites.toggle("artist", a.id) } }
                }
                SheetItem(Icons.Filled.Radio, stringResource(R.string.action_start_radio)) { close { player.startArtistRadio(a.id) } }
            }
            SheetItem(Icons.Filled.Share, stringResource(R.string.menu_share)) { close { shareLink(ctx, "artist", a.id) } }
            if (!offlineMode) {
                SheetItem(Icons.Filled.Block, stringResource(R.string.ban_artist)) {
                    close {
                        scope.launch {
                            val done = Engine.setRecommendationBan("artist", a.id, true)
                            android.widget.Toast.makeText(ctx, ctx.getString(if (done) R.string.ban_done else R.string.load_failed), android.widget.Toast.LENGTH_SHORT).show()
                        }
                    }
                }
            }
        }
    }
}

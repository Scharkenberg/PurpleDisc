package dev.scharkenberg.purpledisc.tv

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LibraryMusic
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.annotation.StringRes
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.Routes
import dev.scharkenberg.purpledisc.ui.components.LogoMark
import dev.scharkenberg.purpledisc.ui.theme.DeezerPurple
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.Role

/** The destinations shown in the left rail, each a navigation route of its own. */
enum class TvNav(@StringRes val labelRes: Int, val icon: ImageVector, val route: String) {
    Home(R.string.nav_home, Icons.Filled.Home, Routes.HOME),
    Search(R.string.search_title, Icons.Filled.Search, Routes.SEARCH),
    Library(R.string.nav_library, Icons.Filled.LibraryMusic, Routes.LIBRARY),
    History(R.string.history_title, Icons.Filled.History, Routes.HISTORY),
    Queue(R.string.queue_title, Icons.AutoMirrored.Filled.QueueMusic, Routes.QUEUE),
    // The phone's Settings page stays reachable at Routes.SETTINGS, as "More settings".
    Settings(R.string.settings_title, Icons.Filled.Settings, "tv_settings"),
}

/**
 * The navigation pane at the left, as on Windows: the app's mark over the tabs' icons, opening to
 * show their names while it holds the focus, over the page. A bar marks the page's own tab.
 */
@Composable
fun TvNavRail(
    selected: TvNav,
    onSelect: (TvNav) -> Unit,
    playingId: String?,
    modifier: Modifier = Modifier,
) {
    var expanded by remember { mutableStateOf(false) }
    // Stepping into the rail lands on the page's own tab, not on the item nearest the focus.
    val requesters = remember { TvNav.entries.associateWith { FocusRequester() } }
    // Expanded, it lies over the page (which keeps its width) wide enough for every label.
    val width by animateDpAsState(if (expanded) TvSpace.railOpen else TvSpace.rail, label = "railWidth")

    Column(
        modifier
            .fillMaxHeight()
            .width(width)
            .background(TvPalette.Surface)
            // hasFocus is true while any child holds focus, so the rail expands
            // on entry and collapses the moment focus returns to the content.
            .onFocusChanged { expanded = it.hasFocus }
            .focusProperties { onEnter = { requesters.getValue(selected).requestFocus() } }
            .focusGroup()
            .padding(top = TvSpace.safeV, bottom = TvSpace.safeV, start = 16.dp, end = 12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(Modifier.height(48.dp).padding(start = 14.dp), verticalAlignment = Alignment.CenterVertically) {
            LogoMark(playingId, Modifier.size(28.dp))
            AnimatedVisibility(visible = expanded, enter = fadeIn(), exit = fadeOut()) {
                Text(
                    stringResource(R.string.app_name),
                    style = MaterialTheme.typography.titleMedium,
                    color = TvPalette.Text,
                    maxLines = 1,
                    modifier = Modifier.padding(start = 14.dp),
                )
            }
        }
        Spacer(Modifier.height(8.dp))
        TvNav.entries.forEach { item ->
            TvNavItem(
                item = item,
                selected = item == selected,
                expanded = expanded,
                onClick = { onSelect(item) },
                focusRequester = requesters.getValue(item),
            )
        }
    }
}

@Composable
private fun TvNavItem(
    item: TvNav,
    selected: Boolean,
    expanded: Boolean,
    onClick: () -> Unit,
    focusRequester: FocusRequester,
) {
    var focused by remember { mutableStateOf(false) }
    val label = stringResource(item.labelRes)
    val fg = when {
        focused -> Color.White
        selected -> DeezerPurple
        else -> TvPalette.TextDim
    }

    Row(
        Modifier
            .fillMaxWidth()
            .height(48.dp)
            .clip(TvShape.card)
            .background(if (focused) TvPalette.Highest else Color.Transparent)
            .focusRequester(focusRequester)
            .onFocusChanged { focused = it.isFocused }
            // The tab's name (the text shows only while the rail is open) and whether it is the page's.
            .semantics(mergeDescendants = true) { contentDescription = label; this.selected = selected; role = Role.Tab }
            .clickable(interactionSource = null, indication = null, onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // The page's tab, marked even while the rail is closed.
        Box(
            Modifier
                .width(3.dp).height(20.dp)
                .clip(TvShape.small)
                .background(if (selected) DeezerPurple else Color.Transparent),
        )
        Spacer(Modifier.width(11.dp))
        Icon(item.icon, contentDescription = null, tint = fg, modifier = Modifier.size(28.dp))
        AnimatedVisibility(
            visible = expanded,
            enter = fadeIn() + expandHorizontally(),
            exit = fadeOut() + shrinkHorizontally(),
        ) {
            Text(
                stringResource(item.labelRes),
                style = MaterialTheme.typography.titleMedium,
                color = if (focused) Color.White else if (selected) TvPalette.Text else TvPalette.TextDim,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(start = 16.dp, end = 12.dp),
            )
        }
    }
}

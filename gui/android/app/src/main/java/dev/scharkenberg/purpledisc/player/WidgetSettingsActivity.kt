package dev.scharkenberg.purpledisc.player

import android.appwidget.AppWidgetManager
import android.content.Intent
import android.content.res.Configuration
import android.os.Bundle
import android.widget.FrameLayout
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.ui.components.AppChip
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import dev.scharkenberg.purpledisc.ui.screens.PageBar
import dev.scharkenberg.purpledisc.ui.screens.Setting
import dev.scharkenberg.purpledisc.ui.theme.PurpleDiscTheme
import dev.scharkenberg.purpledisc.ui.theme.Space
/**
 * A placed widget's settings: the text's size and what it shows, with the widget itself drawn
 * above them as it will look (the same RemoteViews the home screen gets). Each change is saved
 * and drawn on the home screen at once; the launcher opens this page from the widget's menu
 * (android:configure, reconfigurable), and placing a widget does not ask for it.
 */
class WidgetSettingsActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(SystemBarStyle.auto(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT))
        super.onCreate(savedInstanceState)
        val id = intent?.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID) ?: AppWidgetManager.INVALID_APPWIDGET_ID
        // Only a placed widget of this app has settings here.
        val provider = AppWidgetManager.getInstance(this).getAppWidgetInfo(id)?.provider
        if (id == AppWidgetManager.INVALID_APPWIDGET_ID || provider?.className != PlayerWidget::class.java.name) {
            finish()
            return
        }
        // Leaving the page any way keeps the widget: a launcher that opens the page on placing it
        // would otherwise remove a widget whose page was left with Back.
        setResult(RESULT_OK, Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, id))
        val prefs = Prefs(this)
        val (shown, cover) = PlayerWidget.current(this)
        val size = PlayerWidget.portraitSize(this, id)
        setContent {
            val dark = when (prefs.theme) { 1 -> false; 2 -> true; else -> isSystemInDarkTheme() }
            PurpleDiscTheme(dynamicColor = prefs.materialYou, dark = dark) {
                var style by remember { mutableStateOf(WidgetStyles.get(this, id)) }
                WidgetSettings(
                    style = style,
                    preview = { WidgetPreview(size, shown, cover, style) },
                    onChange = { s ->
                        style = s
                        WidgetStyles.set(this, id, s)
                        PlayerWidget.restyle(this, id)
                    },
                    onDone = ::finish,
                )
            }
        }
    }
}

// The widget as the home screen draws it, scaled down when wider than the page; taps on it do
// nothing here.
@Composable
private fun WidgetPreview(size: android.util.SizeF, shown: WidgetShown, cover: android.graphics.Bitmap?, style: WidgetStyle) {
    // The widget follows the system's day or night, not the app's theme.
    val night = LocalConfiguration.current.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
    BoxWithConstraints(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        val scale = minOf(1f, maxWidth.value / size.width)
        Box(
            Modifier.size((size.width * scale).dp, (size.height * scale).dp),
            contentAlignment = Alignment.Center,
        ) {
            AndroidView(
                factory = { FrameLayout(it) },
                update = { frame ->
                    frame.removeAllViews()
                    val views = WidgetViews.one(frame.context, size, shown, cover, night, style)
                    frame.addView(views.apply(frame.context, frame))
                },
                modifier = Modifier
                    .requiredSize(size.width.dp, size.height.dp)
                    .graphicsLayer { scaleX = scale; scaleY = scale },
            )
            Box(Modifier.matchParentSize().pointerInput(Unit) { awaitPointerEventScope { while (true) awaitPointerEvent().changes.forEach { it.consume() } } })
        }
    }
}

// The app's own Settings, in their parts: the page bar, section headers, choice chips and
// switch rows.
@Composable
private fun WidgetSettings(style: WidgetStyle, preview: @Composable () -> Unit, onChange: (WidgetStyle) -> Unit, onDone: () -> Unit) {
    Scaffold(
        topBar = {
            PageBar(stringResource(R.string.widget_settings_title), onDone) {
                TextButton(onClick = { onChange(WidgetStyle()) }, enabled = style != WidgetStyle()) { Text(stringResource(R.string.widget_reset)) }
            }
        },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()).navigationBarsPadding()) {
            Box(
                Modifier
                    .padding(horizontal = Space.l, vertical = Space.s)
                    .fillMaxWidth()
                    .clip(MaterialTheme.shapes.large)
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                    .padding(Space.l),
                contentAlignment = Alignment.Center,
            ) { preview() }

            SectionHeader(stringResource(R.string.widget_text_size))
            val sizes = listOf(R.string.widget_text_small, R.string.widget_text_default, R.string.widget_text_large, R.string.widget_text_largest)
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                sizes.forEachIndexed { i, name ->
                    AppChip(selected = style.text == i, onClick = { onChange(style.copy(text = i)) }, label = { Text(stringResource(name), maxLines = 1, softWrap = false) })
                }
            }

            SectionHeader(stringResource(R.string.widget_show))
            Part(R.string.widget_show_cover, style.cover) { onChange(style.copy(cover = it)) }
            Part(R.string.widget_show_artist, style.artist) { onChange(style.copy(artist = it)) }
            Part(R.string.widget_show_wash, style.wash) { onChange(style.copy(wash = it)) }
            Part(R.string.widget_show_heart, style.heart) { onChange(style.copy(heart = it)) }
            Part(R.string.widget_show_steps, style.steps) { onChange(style.copy(steps = it)) }
            Part(R.string.widget_show_shuffle, style.shuffle) { onChange(style.copy(shuffle = it)) }
            Part(R.string.widget_show_repeat, style.repeat) { onChange(style.copy(repeat = it)) }
            Part(R.string.widget_show_ban, style.ban) { onChange(style.copy(ban = it)) }
            Part(R.string.widget_show_radio, style.radio) { onChange(style.copy(radio = it)) }
            Text(
                stringResource(R.string.widget_show_hint),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = Space.l, vertical = Space.m),
            )
        }
    }
}

// A part of the widget and whether it shows, as the app's switch rows.
@Composable
private fun Part(name: Int, on: Boolean, onChange: (Boolean) -> Unit) {
    Setting(stringResource(name), onClick = { onChange(!on) }) {
        Switch(checked = on, onCheckedChange = null)
    }
}
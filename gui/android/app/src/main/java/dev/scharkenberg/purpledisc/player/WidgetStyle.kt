package dev.scharkenberg.purpledisc.player

import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Context
import java.io.File

/**
 * How one placed widget looks, from its settings page (WidgetSettingsActivity): the text's size
 * and what it shows. Whatever is left out, the layout closes up around the rest; Play/Pause and
 * the title always stay. A new widget is lean, as the owner chose: the cover, the
 * artist, the cover's color, the heart, Previous and Next; shuffle, repeat, Don't recommend and
 * the song's radio until chosen. Reset on the settings page goes back to these.
 */
data class WidgetStyle(
    /** 0 small, 1 default, 2 large, 3 largest: a title and artist size pair (WidgetViews). */
    val text: Int = 1,
    val cover: Boolean = true,
    val artist: Boolean = true,
    /** The cover's color over the card. */
    val wash: Boolean = true,
    val heart: Boolean = true,
    val ban: Boolean = false,
    val radio: Boolean = false,
    /** Previous and Next. */
    val steps: Boolean = true,
    val shuffle: Boolean = false,
    val repeat: Boolean = false,
) {
    fun encode(): String = listOf(text, cover, artist, wash, heart, ban, radio, steps, shuffle, repeat)
        .joinToString(",") { if (it is Boolean) (if (it) "1" else "0") else it.toString() }

    companion object {
        const val TEXT_SIZES = 4

        /** Everything shown: what a widget placed before the lean defaults keeps. */
        val FULL = WidgetStyle(ban = true, radio = true, shuffle = true, repeat = true)

        fun decode(s: String?): WidgetStyle {
            val p = s?.split(',') ?: return WidgetStyle()
            val d = WidgetStyle()
            fun b(i: Int, default: Boolean) = p.getOrNull(i)?.let { it == "1" } ?: default
            return WidgetStyle(
                (p.getOrNull(0)?.toIntOrNull() ?: d.text).coerceIn(0, TEXT_SIZES - 1),
                b(1, d.cover), b(2, d.artist), b(3, d.wash), b(4, d.heart), b(5, d.ban), b(6, d.radio),
                b(7, d.steps), b(8, d.shuffle), b(9, d.repeat),
            )
        }
    }
}

/**
 * Each placed widget's style, in widget/styles (one "id=style" line each). Two processes use it:
 * the app's writes it (the settings page) and the widget's own reads it (PlayerWidget), so it is
 * a plain file read again whenever it changed, not preferences, which each process caches.
 */
object WidgetStyles {
    private var read = Long.MIN_VALUE
    private var styles: Map<Int, WidgetStyle> = emptyMap()

    private fun file(context: Context) = File(File(context.noBackupFilesDir, "widget"), "styles")

    @Synchronized
    private fun all(context: Context): Map<Int, WidgetStyle> {
        val f = file(context)
        val lean = File(f.parentFile, "lean")
        if (!lean.exists()) {
            if (!f.exists()) migrate(context)
            keepPlaced(context)
            lean.parentFile?.mkdirs()
            lean.createNewFile()
        }
        val at = if (f.exists()) f.lastModified() else 0L
        if (at != read) {
            read = at
            styles = all0(context)
        }
        return styles
    }

    fun get(context: Context, id: Int): WidgetStyle = all(context)[id] ?: WidgetStyle()

    fun set(context: Context, id: Int, style: WidgetStyle) = save(context, all(context) + (id to style))

    /** A widget removed from the home screen takes its style with it. */
    fun remove(context: Context, ids: IntArray) = save(context, all(context) - ids.toSet())

    // Once, when the lean defaults arrive with an update: every widget already placed without a
    // saved style keeps showing everything, as it did. A first install has none to keep.
    private fun keepPlaced(context: Context) {
        val pkg = runCatching { context.packageManager.getPackageInfo(context.packageName, 0) }.getOrNull() ?: return
        if (pkg.firstInstallTime == pkg.lastUpdateTime) return
        val placed = AppWidgetManager.getInstance(context).getAppWidgetIds(ComponentName(context, PlayerWidget::class.java))
        val saved = all0(context)
        val keep = placed.filter { it !in saved }.associateWith { WidgetStyle.FULL }
        if (keep.isNotEmpty()) save(context, saved + keep)
    }

    // The file as it is, without the one-time steps.
    private fun all0(context: Context): Map<Int, WidgetStyle> {
        val f = file(context)
        if (!f.exists()) return emptyMap()
        return runCatching {
            f.readLines().mapNotNull { line ->
                val (id, s) = line.split('=', limit = 2).takeIf { it.size == 2 } ?: return@mapNotNull null
                id.toIntOrNull()?.let { it to WidgetStyle.decode(s) }
            }.toMap()
        }.getOrDefault(emptyMap())
    }

    // Styles kept in preferences by the first builds of the settings page move to the file once.
    private fun migrate(context: Context) {
        val prefs = context.getSharedPreferences("widget_styles", Context.MODE_PRIVATE)
        val old = prefs.all.mapNotNull { (k, v) -> k.toIntOrNull()?.let { it to WidgetStyle.decode(v as? String) } }.toMap()
        if (old.isEmpty()) return
        save(context, old)
        prefs.edit().clear().apply()
    }

    @Synchronized
    private fun save(context: Context, map: Map<Int, WidgetStyle>) {
        val f = file(context).apply { parentFile?.mkdirs() }
        val tmp = File(f.parentFile, "styles.tmp")
        tmp.writeText(map.entries.joinToString("") { "${it.key}=${it.value.encode()}\n" })
        tmp.renameTo(f)
        styles = map
        read = f.lastModified()
    }
}
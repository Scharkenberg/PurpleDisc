package dev.scharkenberg.purpledisc.player

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.graphics.Bitmap
import android.os.Build
import android.util.DisplayMetrics
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import dev.scharkenberg.purpledisc.MainActivity
import dev.scharkenberg.purpledisc.R

/**
 * What the home-screen widget shows, kept on disk so it is drawn after a reboot or with the
 * process dead without starting the engine (WidgetStore).
 *
 * [washDark] and [washLight] are the cover's color already mixed to the strength the engine
 * allows over the dark and the light surface (ARGB, alpha = strength); 0 for none.
 * [liked] is null where the item has no heart (an episode, a station between songs);
 * [repeat] is 0 off, 1 all, 2 one; [canBan] and [canRadio] say whether the item is a track
 * that Don't recommend and the song's radio take.
 */
data class WidgetShown(
    val signedIn: Boolean,
    val title: String = "",
    val artist: String = "",
    val coverKey: String = "",
    val washDark: Int = 0,
    val washLight: Int = 0,
    val playing: Boolean = false,
    val liked: Boolean? = null,
    val shuffle: Boolean = false,
    val repeat: Int = 0,
    val canBan: Boolean = false,
    val canRadio: Boolean = false,
) {
    /** Something was played: its title shows, Play goes on with the saved queue. */
    val hasTrack: Boolean get() = signedIn && title.isNotBlank()
}

/**
 * The widget's RemoteViews for every size, built from [WidgetShown] alone (and the cover). The
 * widget never shows a position or anything else that moves: a progress bar, a clock or an
 * animation would need it drawn again and again, and a widget drawn only on a change costs
 * nothing between changes. The wider or taller it is, the more controls it shows.
 */
object WidgetViews {
    const val ACTION_PREV = "dev.scharkenberg.purpledisc.widget.PREV"
    const val ACTION_TOGGLE = "dev.scharkenberg.purpledisc.widget.TOGGLE"
    const val ACTION_NEXT = "dev.scharkenberg.purpledisc.widget.NEXT"
    const val ACTION_HEART = "dev.scharkenberg.purpledisc.widget.HEART"
    const val ACTION_SHUFFLE = "dev.scharkenberg.purpledisc.widget.SHUFFLE"
    const val ACTION_REPEAT = "dev.scharkenberg.purpledisc.widget.REPEAT"
    const val ACTION_BAN = "dev.scharkenberg.purpledisc.widget.BAN"
    const val ACTION_RADIO = "dev.scharkenberg.purpledisc.widget.RADIO"
    /** The cover or the text: Now Playing (MainActivity takes it as a shortcut). */
    const val OPEN_NOW_PLAYING = "dev.scharkenberg.purpledisc.NOW_PLAYING"

    /**
     * The layout for a widget of [w] × [h] dp, and whether it shows its extra glyphs (in the
     * one-row bar Previous and Next, in the larger ones Don't recommend and the song's radio). The layout is picked here for each size the
     * launcher reports, never by the system: given layouts by their least size, Android takes
     * the one nearest the widget's size, not the largest that fits, so a 5×3 widget got the
     * one-row bar. What [style] leaves out frees its room for the rest: each glyph counts
     * 48 dp, the cover its edge, and the title keeps some 100 dp (90 in the wide one).
     */
    fun pick(w: Float, h: Float, style: WidgetStyle = WidgetStyle()): Pair<Int, Boolean> {
        if (h < 100f) {
            if (w < 180f) return R.layout.widget_narrow to false
            val cover = if (style.cover) coverDp(R.layout.widget_player, h) + 12f else 0f
            val steps = if (style.steps) 96f else 0f
            // padding 16, Play 48, the title 100
            return if (style.heart && w >= 164f + cover + steps + 48f) {
                R.layout.widget_bar_wide to false
            } else {
                R.layout.widget_player to (w >= 164f + cover + 96f)
            }
        }
        if (w < 220f) return R.layout.widget_square to false
        val glyphs = 48f * listOf(style.heart, style.ban, style.radio).count { it }
        // Beside the cover the heart, Don't recommend and the radio, the padding 36.
        val large = if (style.cover) coverDp(R.layout.widget_large, h) else 0f
        if (h >= 165f && w >= 36f + large + maxOf(glyphs, 100f)) return R.layout.widget_large to true
        // The same three beside the title in the top row: padding 20, the title 90.
        val wide = if (style.cover) coverDp(R.layout.widget_wide, h) + 12f else 0f
        return R.layout.widget_wide to (w >= 110f + wide + glyphs)
    }

    // The title and artist of each WidgetStyle.text, each declared in the layouts at its size:
    // a size set from code is drawn smaller than the same size in a layout on some launchers
    // (HyperOS). The layout shows index 1, the default.
    private val TITLES = intArrayOf(R.id.widget_title_0, R.id.widget_title, R.id.widget_title_2, R.id.widget_title_3)
    private val ARTISTS = intArrayOf(R.id.widget_artist_0, R.id.widget_artist, R.id.widget_artist_2, R.id.widget_artist_3)

    /**
     * The cover's edge (dp) in [layout] at [h] dp tall, as the layout draws it (the height its
     * row leaves, up to the layout's cap): what [pick] counts on beside it.
     */
    fun coverDp(layout: Int, h: Float): Float = when (layout) {
        R.layout.widget_player, R.layout.widget_bar_wide -> (h - 16f).coerceIn(40f, 72f)
        R.layout.widget_wide -> (h - 76f).coerceIn(40f, 120f)
        R.layout.widget_large -> (h - 80f).coerceIn(40f, 200f)
        else -> 0f
    }

    // The cover's natural size (dp), above every layout's cap; the layouts shrink it.
    private const val COVER_DP = 240

    // A widget's size before the launcher has reported one (a 3x1 bar).
    private val UNKNOWN = SizeF(250f, 72f)

    // What each layout has beyond the title and Play/Pause.
    private val WITH_COVER = setOf(R.layout.widget_player, R.layout.widget_bar_wide, R.layout.widget_square, R.layout.widget_wide, R.layout.widget_large)
    private val WITH_STEPS = setOf(R.layout.widget_player, R.layout.widget_bar_wide, R.layout.widget_wide, R.layout.widget_large)
    private val WITH_HEART = setOf(R.layout.widget_bar_wide, R.layout.widget_wide, R.layout.widget_large)
    private val WITH_MODES = setOf(R.layout.widget_wide, R.layout.widget_large)
    private val WITH_WASH = setOf(R.layout.widget_narrow, R.layout.widget_player, R.layout.widget_bar_wide, R.layout.widget_wide, R.layout.widget_large)


    /**
     * One placed widget, with [cover] (null: the mark), for the [sizes] (dp) its launcher
     * reported: from Android 12 a layout keyed by each exact size (portrait and landscape),
     * below that the first size's alone.
     */
    fun full(context: Context, shown: WidgetShown, cover: Bitmap?, night: Boolean, sizes: List<SizeF>, style: WidgetStyle = WidgetStyle()): RemoteViews {
        val each = sizes.filter { it.width > 0f && it.height > 0f }.distinct().take(16).ifEmpty { listOf(UNKNOWN) }
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            RemoteViews(each.associateWith { one(context, it, shown, cover, night, style) })
        } else {
            one(context, each.first(), shown, cover, night, style)
        }
    }

    /**
     * Play/pause, the heart and the modes alone, for AppWidgetManager.partiallyUpdateAppWidget:
     * the system merges these actions into the widget it keeps for every size, and a view a
     * size's layout does not have takes none. No text, no cover, no visibility: what the full
     * draw set stays.
     */
    fun partial(context: Context, shown: WidgetShown, night: Boolean): RemoteViews {
        val v = RemoteViews(context.packageName, R.layout.widget_player)
        toggle(v, shown)
        shown.liked?.let { liked ->
            v.setImageViewResource(R.id.widget_heart, if (liked) R.drawable.ic_widget_heart else R.drawable.ic_widget_heart_outline)
            v.setContentDescription(R.id.widget_heart, context.getString(if (liked) R.string.menu_unlike else R.string.cd_like))
        }
        modes(context, v, shown, night)
        return v
    }

    // Shuffle and repeat: purple while on, and repeat's glyph and name by its mode.
    private fun modes(context: Context, v: RemoteViews, shown: WidgetShown, night: Boolean) {
        tint(context, v, R.id.widget_shuffle, shown.shuffle, night)
        tint(context, v, R.id.widget_repeat, shown.repeat != 0, night)
        v.setImageViewResource(R.id.widget_repeat, if (shown.repeat == 2) R.drawable.ic_widget_repeat_one else R.drawable.ic_widget_repeat)
        v.setContentDescription(R.id.widget_repeat, context.getString(when (shown.repeat) { 1 -> R.string.cd_repeat_all; 2 -> R.string.cd_repeat_one; else -> R.string.cd_repeat_off }))
    }

    /** The views for a widget of [size] (dp) in [style]. */
    fun one(context: Context, size: SizeF, shown: WidgetShown, cover: Bitmap?, night: Boolean, style: WidgetStyle = WidgetStyle()): RemoteViews {
        val (layout, more) = pick(size.width, size.height, style)
        val v = RemoteViews(context.packageName, layout)
        val title = when {
            !shown.signedIn -> context.getString(R.string.widget_sign_in)
            shown.title.isBlank() -> context.getString(R.string.shortcut_flow)
            else -> shown.title
        }
        val i = style.text.coerceIn(0, WidgetStyle.TEXT_SIZES - 1)
        val titleId = TITLES[i]
        val artistId = ARTISTS[i]
        // Every visibility is set both ways: a launcher applies an update onto the views it already
        // shows when the layout is the same, so a part shown or hidden before keeps that state
        // unless the update says otherwise.
        val artistShown = shown.artist.isNotBlank() && style.artist
        for (k in TITLES.indices) {
            v.setViewVisibility(TITLES[k], if (k == i) View.VISIBLE else View.GONE)
            v.setViewVisibility(ARTISTS[k], if (k == i && artistShown) View.VISIBLE else View.GONE)
        }
        v.setTextViewText(titleId, title)
        v.setTextViewText(artistId, shown.artist)
        if (layout in WITH_COVER) v.setViewVisibility(R.id.widget_cover, if (style.cover) View.VISIBLE else View.GONE)
        if (layout == R.layout.widget_square) {
            v.setViewVisibility(R.id.widget_scrim, if (style.cover) View.VISIBLE else View.GONE)
            // White on the cover, the card's text colors without it.
            textColors(context, v, titleId, artistId, onCover = style.cover)
        }
        if (layout in WITH_COVER && style.cover) {
            if (cover != null && shown.hasTrack) {
                // The layout shrinks the cover to its row (adjustViewBounds): it must be at least as
                // large as any row, whatever its pixels and the screen's density.
                cover.density = (cover.width * DisplayMetrics.DENSITY_DEFAULT / COVER_DP).coerceAtLeast(1)
                v.setImageViewBitmap(R.id.widget_cover, cover)
            } else {
                v.setImageViewResource(R.id.widget_cover, R.drawable.widget_mark)
            }
            v.setOnClickPendingIntent(R.id.widget_cover, open(context, if (shown.hasTrack) OPEN_NOW_PLAYING else null))
        }
        if (layout in WITH_WASH) {
            v.setViewVisibility(R.id.widget_wash, if (style.wash) View.VISIBLE else View.GONE)
            if (style.wash) wash(v, shown, night)
        }
        toggle(v, shown)
        // Signed out every tap opens the app, where the sign-in is.
        v.setOnClickPendingIntent(R.id.widget_toggle, if (shown.signedIn) action(context, ACTION_TOGGLE) else open(context, null))
        v.setOnClickPendingIntent(android.R.id.background, open(context, if (shown.hasTrack) OPEN_NOW_PLAYING else null))
        // The rest only when there is a track to act on; Play then sits at the end.
        val track = if (shown.hasTrack) View.VISIBLE else View.GONE
        if (layout in WITH_STEPS) {
            val steps = if (!style.steps || layout == R.layout.widget_player && !more) View.GONE else track
            v.setViewVisibility(R.id.widget_prev, steps)
            v.setViewVisibility(R.id.widget_next, steps)
            v.setOnClickPendingIntent(R.id.widget_prev, action(context, ACTION_PREV))
            v.setOnClickPendingIntent(R.id.widget_next, action(context, ACTION_NEXT))
        }
        if (layout in WITH_HEART) {
            val heart = shown.liked
            v.setViewVisibility(R.id.widget_heart, if (heart == null || !shown.hasTrack || !style.heart) View.GONE else View.VISIBLE)
            v.setImageViewResource(R.id.widget_heart, if (heart == true) R.drawable.ic_widget_heart else R.drawable.ic_widget_heart_outline)
            v.setContentDescription(R.id.widget_heart, context.getString(if (heart == true) R.string.menu_unlike else R.string.cd_like))
            v.setOnClickPendingIntent(R.id.widget_heart, action(context, ACTION_HEART))
        }
        if (layout in WITH_MODES) {
            v.setViewVisibility(R.id.widget_shuffle, if (style.shuffle) track else View.GONE)
            v.setViewVisibility(R.id.widget_repeat, if (style.repeat) track else View.GONE)
            modes(context, v, shown, night)
            v.setOnClickPendingIntent(R.id.widget_shuffle, action(context, ACTION_SHUFFLE))
            v.setOnClickPendingIntent(R.id.widget_repeat, action(context, ACTION_REPEAT))
        }
        if (layout in WITH_MODES) {
            v.setViewVisibility(R.id.widget_ban, if (more && style.ban && shown.hasTrack && shown.canBan) View.VISIBLE else View.GONE)
            v.setViewVisibility(R.id.widget_radio, if (more && style.radio && shown.hasTrack && shown.canRadio) View.VISIBLE else View.GONE)
            v.setOnClickPendingIntent(R.id.widget_ban, action(context, ACTION_BAN))
            v.setOnClickPendingIntent(R.id.widget_radio, action(context, ACTION_RADIO))
        }
        return v
    }

    // The square's title and artist, drawn white on the cover, in the card's text colors.
    private fun textColors(context: Context, v: RemoteViews, title: Int, artist: Int, onCover: Boolean) {
        if (onCover) {
            v.setTextColor(title, 0xFFFFFFFF.toInt())
            v.setTextColor(artist, 0xE6FFFFFF.toInt())
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val text = WidgetColors.text(context)
            val text2 = WidgetColors.textSecondary(context)
            v.setColorStateList(title, "setTextColor", ColorStateList.valueOf(text.light), ColorStateList.valueOf(text.dark))
            v.setColorStateList(artist, "setTextColor", ColorStateList.valueOf(text2.light), ColorStateList.valueOf(text2.dark))
        }
    }

    private fun toggle(v: RemoteViews, shown: WidgetShown) {
        v.setImageViewResource(R.id.widget_toggle, if (shown.playing) R.drawable.ic_widget_pause else R.drawable.ic_widget_play)
    }

    // A mode button in the text's color, or the purple while the mode is on.
    private fun tint(context: Context, v: RemoteViews, id: Int, on: Boolean, night: Boolean) {
        val c = if (on) WidgetColors.purple(context) else WidgetColors.text(context)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            v.setColorStateList(id, "setImageTintList", ColorStateList.valueOf(c.light), ColorStateList.valueOf(c.dark))
        } else {
            v.setInt(id, "setColorFilter", c.of(night))
        }
    }

    // The cover's color over the surface from the cover's side, by the system's day or night.
    // The tint (src_in) keeps the gradient's fade and takes the color's alpha as the strength.
    private fun wash(v: RemoteViews, shown: WidgetShown, night: Boolean) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            v.setColorStateList(R.id.widget_wash, "setImageTintList", ColorStateList.valueOf(shown.washLight), ColorStateList.valueOf(shown.washDark))
        } else {
            // No remote tint list before Android 12: the color opaque, the strength as the image's alpha.
            val c = if (night) shown.washDark else shown.washLight
            v.setInt(R.id.widget_wash, "setColorFilter", c or 0xFF000000.toInt())
            v.setInt(R.id.widget_wash, "setImageAlpha", c ushr 24)
        }
    }

    private fun action(context: Context, action: String): PendingIntent =
        PendingIntent.getBroadcast(context, action.hashCode(), Intent(context, WidgetTaps::class.java).setAction(action), PendingIntent.FLAG_IMMUTABLE)

    private fun open(context: Context, action: String?): PendingIntent {
        val i = Intent(context, MainActivity::class.java).setAction(action ?: Intent.ACTION_MAIN)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        return PendingIntent.getActivity(context, (action ?: "open").hashCode(), i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }
}

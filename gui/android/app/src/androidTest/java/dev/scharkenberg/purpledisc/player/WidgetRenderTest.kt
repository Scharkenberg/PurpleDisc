package dev.scharkenberg.purpledisc.player

import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Outline
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.os.Parcel
import android.util.SizeF
import android.view.View
import android.widget.FrameLayout
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import java.util.Locale

/**
 * The widget drawn off-screen, without a launcher: each size's RemoteViews applied into a
 * view of that size and written as a PNG (files/widget-renders on the device, then
 * docs/research/widget/), and the bytes each kind of update sends.
 */
@RunWith(AndroidJUnit4::class)
class WidgetRenderTest {
    private val context: Context = InstrumentationRegistry.getInstrumentation().targetContext
    private val out = File(context.getExternalFilesDir(null), "widget-renders").apply { mkdirs() }

    // Launchers' usual cell sizes (dp); WidgetViews.pick chooses each one's layout.
    private val sizes = listOf(
        "2x1" to (170 to 64),
        "3x1" to (250 to 72),
        "4x1" to (340 to 72),
        "5x1" to (400 to 72),
        "2x2" to (160 to 160),
        "4x2" to (300 to 140),
        "5x3" to (380 to 147),
        "hyperos-5x3" to (420 to 162), // what the Xiaomi launcher reports for its 5x3
        "4x3" to (300 to 220),
        "5x4" to (380 to 300),
    )

    // A made-up cover: a diagonal gradient with two discs, no artwork of anyone's.
    private fun cover(edge: Int, a: Int, b: Int): Bitmap = Bitmap.createBitmap(edge, edge, Bitmap.Config.ARGB_8888).apply {
        val c = Canvas(this)
        c.drawRect(0f, 0f, edge.toFloat(), edge.toFloat(), Paint().apply { shader = LinearGradient(0f, 0f, edge.toFloat(), edge.toFloat(), a, b, Shader.TileMode.CLAMP) })
        c.drawCircle(edge * 0.62f, edge * 0.42f, edge * 0.26f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.argb(150, 255, 236, 200) })
        c.drawCircle(edge * 0.3f, edge * 0.72f, edge * 0.14f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.argb(110, 20, 10, 30) })
    }

    private val orange = cover(400, 0xFFE0702A.toInt(), 0xFF5A1E3C.toInt())
    private val teal = cover(400, 0xFF1F8A8A.toInt(), 0xFF0E2A3A.toInt())

    private data class Case(val name: String, val shown: WidgetShown, val cover: Bitmap?, val nights: List<Boolean>, val rtl: Boolean = false)

    private val cases = listOf(
        Case("playing", WidgetShown(true, "Midnight Harbour", "The Lantern Choir", "c1", 0x4DE0702A, 0x33E0702A, playing = true, liked = true, shuffle = true, repeat = 2, canBan = true, canRadio = true), orange, listOf(true, false)),
        Case("paused-long-title", WidgetShown(true, "A Very Long Title That Will Not Fit On One Line Of The Widget (Extended Mix)", "An Artist With A Long Name, Another One, And A Third", "c2", 0x401F8A8A, 0x2E1F8A8A, playing = false, liked = false, canBan = true, canRadio = true), teal, listOf(true, false)),
        Case("rtl", WidgetShown(true, "שיר ארוך מאוד על הים והלילה", "להקת הפנסים", "c3", 0x4DE0702A, 0x33E0702A, playing = true, liked = false, repeat = 1, canBan = true, canRadio = true), orange, listOf(true), rtl = true),
        Case("no-cover", WidgetShown(true, "Field Recording 7", "Unknown Artist", "track:7", playing = false, liked = null), null, listOf(true, false)),
        Case("nothing-played", WidgetShown(true), null, listOf(true, false)),
        Case("signed-out", WidgetShown(false), null, listOf(true, false)),
    )

    private fun themed(night: Boolean, rtl: Boolean, fontScale: Float = 1f): Context {
        val config = Configuration(context.resources.configuration)
        config.fontScale = fontScale
        config.uiMode = (config.uiMode and Configuration.UI_MODE_NIGHT_MASK.inv()) or (if (night) Configuration.UI_MODE_NIGHT_YES else Configuration.UI_MODE_NIGHT_NO)
        if (rtl) config.setLocale(Locale.forLanguageTag("iw")) else config.setLocale(Locale.US)
        return context.createConfigurationContext(config)
    }

    @Test
    fun rendersEverySizeAndState() {
        val density = context.resources.displayMetrics.density
        InstrumentationRegistry.getInstrumentation().runOnMainSync {
            for (case in cases) for (night in case.nights) for ((size, dp) in sizes) {
                val ctx = themed(night, case.rtl)
                val w = (dp.first * density).toInt()
                val h = (dp.second * density).toInt()
                // The page behind the widget: a plain wallpaper tone so the corners show.
                val host = FrameLayout(ctx).apply {
                    setBackgroundColor(if (night) 0xFF2B2B30.toInt() else 0xFFD9D9DE.toInt())
                    layoutDirection = if (case.rtl) View.LAYOUT_DIRECTION_RTL else View.LAYOUT_DIRECTION_LTR
                }
                val pad = (12 * density).toInt()
                val views = WidgetViews.one(ctx, SizeF(dp.first.toFloat(), dp.second.toFloat()), case.shown, case.cover, night)
                val v = views.apply(ctx, host)
                host.addView(v, FrameLayout.LayoutParams(w, h).apply { setMargins(pad, pad, pad, pad) })
                host.measure(View.MeasureSpec.makeMeasureSpec(w + 2 * pad, View.MeasureSpec.EXACTLY), View.MeasureSpec.makeMeasureSpec(h + 2 * pad, View.MeasureSpec.EXACTLY))
                host.layout(0, 0, w + 2 * pad, h + 2 * pad)
                val bmp = Bitmap.createBitmap(w + 2 * pad, h + 2 * pad, Bitmap.Config.ARGB_8888)
                val canvas = Canvas(bmp)
                canvas.drawColor(if (night) 0xFF2B2B30.toInt() else 0xFFD9D9DE.toInt())
                // A launcher draws in hardware, where the card's clipToOutline rounds the cover's
                // corners too; drawing in software ignores outlines, so the card's own outline
                // (its background's corners) is clipped here.
                val outline = Outline()
                v.background?.apply { setBounds(0, 0, w, h); getOutline(outline) }
                canvas.save()
                canvas.translate(pad.toFloat(), pad.toFloat())
                val radius = outline.radius.takeIf { it > 0 } ?: 0f
                canvas.clipPath(Path().apply { addRoundRect(RectF(0f, 0f, w.toFloat(), h.toFloat()), radius, radius, Path.Direction.CW) })
                v.draw(canvas)
                canvas.restore()
                File(out, "$size-${case.name}-${if (night) "dark" else "light"}.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
            }
        }
        assertTrue(out.list()!!.size >= cases.sumOf { it.nights.size } * sizes.size)
    }

    // A launcher draws the widget at another size than it reports (HyperOS: 420 x 162 reported,
    // about 420 x 150 drawn), and the system font may be larger: the layout is picked from the
    // reported size and drawn at the other, at font sizes 1.0 and 1.3.
    @Test
    fun rendersAtTheLauncherDrawnSize() {
        val density = context.resources.displayMetrics.density
        val drawn = listOf(
            Triple("hyperos-5x3", 420f to 162f, 420 to 150),
            Triple("bar-short", 250f to 72f, 250 to 58),
            Triple("wide-tall", 300f to 140f, 300 to 160),
        )
        InstrumentationRegistry.getInstrumentation().runOnMainSync {
            for ((name, reported, dp) in drawn) for (scale in listOf(1f, 1.3f)) for (case in cases.take(2)) {
                val ctx = themed(true, false, scale)
                val w = (dp.first * density).toInt()
                val h = (dp.second * density).toInt()
                val host = FrameLayout(ctx).apply { setBackgroundColor(0xFF2B2B30.toInt()) }
                val pad = (12 * density).toInt()
                val v = WidgetViews.one(ctx, SizeF(reported.first, reported.second), case.shown, case.cover, true).apply(ctx, host)
                host.addView(v, FrameLayout.LayoutParams(w, h).apply { setMargins(pad, pad, pad, pad) })
                host.measure(View.MeasureSpec.makeMeasureSpec(w + 2 * pad, View.MeasureSpec.EXACTLY), View.MeasureSpec.makeMeasureSpec(h + 2 * pad, View.MeasureSpec.EXACTLY))
                host.layout(0, 0, w + 2 * pad, h + 2 * pad)
                val bmp = Bitmap.createBitmap(w + 2 * pad, h + 2 * pad, Bitmap.Config.ARGB_8888)
                val canvas = Canvas(bmp)
                canvas.drawColor(0xFF2B2B30.toInt())
                canvas.translate(pad.toFloat(), pad.toFloat())
                v.draw(canvas)
                File(out, "drawn-$name-font$scale-${case.name}.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
            }
        }
    }

    // Settings: parts left out and other text sizes; the rest closes up.
    @Test
    fun rendersStyles() {
        val density = context.resources.displayMetrics.density
        val styles = listOf(
            "nocover-largest" to WidgetStyle(text = 3, cover = false),
            "full" to WidgetStyle.FULL,
            "small" to WidgetStyle(text = 0),
            "minimal" to WidgetStyle(cover = false, artist = false, wash = false, heart = false, steps = false, shuffle = false, repeat = false, ban = false, radio = false),
            "large-noheart" to WidgetStyle(text = 2, heart = false),
        )
        val sizes = listOf("5x3" to SizeF(420f, 150f), "3x1" to SizeF(250f, 72f), "4x1" to SizeF(340f, 72f), "2x2" to SizeF(160f, 160f), "5x4" to SizeF(380f, 300f))
        InstrumentationRegistry.getInstrumentation().runOnMainSync {
            for ((name, style) in styles) for ((sname, size) in sizes) for (night in listOf(true, false)) {
                val ctx = themed(night, false)
                val w = (size.width * density).toInt()
                val h = (size.height * density).toInt()
                val host = FrameLayout(ctx)
                val pad = (12 * density).toInt()
                val case = cases[0]
                val v = WidgetViews.one(ctx, size, case.shown, case.cover, night, style).apply(ctx, host)
                host.addView(v, FrameLayout.LayoutParams(w, h).apply { setMargins(pad, pad, pad, pad) })
                host.measure(View.MeasureSpec.makeMeasureSpec(w + 2 * pad, View.MeasureSpec.EXACTLY), View.MeasureSpec.makeMeasureSpec(h + 2 * pad, View.MeasureSpec.EXACTLY))
                host.layout(0, 0, w + 2 * pad, h + 2 * pad)
                val bmp = Bitmap.createBitmap(w + 2 * pad, h + 2 * pad, Bitmap.Config.ARGB_8888)
                val canvas = Canvas(bmp)
                canvas.drawColor(if (night) 0xFF2B2B30.toInt() else 0xFFD9D9DE.toInt())
                canvas.translate(pad.toFloat(), pad.toFloat())
                v.draw(canvas)
                File(out, "style-$name-$sname-${if (night) "dark" else "light"}.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
            }
        }
        assertTrue(WidgetStyle.decode(WidgetStyle(text = 2, ban = false).encode()) == WidgetStyle(text = 2, ban = false))
        assertTrue(WidgetStyle.decode(null) == WidgetStyle())
        // A style saved before the lean defaults (every part on) stays as it was.
        assertTrue(WidgetStyle.decode("1,1,1,1,1,1,1,1,1,1") == WidgetStyle.FULL)
        assertTrue(!WidgetStyle().shuffle && !WidgetStyle().repeat && !WidgetStyle().ban && !WidgetStyle().radio && WidgetStyle().steps && WidgetStyle().heart)
    }
    // What one update hands the launcher: the RemoteViews' parcel, and whether a bitmap rides
    // with it (bitmaps travel as shared memory, a file descriptor in the parcel).
    private fun sent(v: android.widget.RemoteViews): Pair<Int, Boolean> {
        val p = Parcel.obtain()
        try {
            v.writeToParcel(p, 0)
            return p.dataSize() to p.hasFileDescriptors()
        } finally {
            p.recycle()
        }
    }

    @Test
    fun updateBytes() {
        val shown = WidgetShown(true, "Midnight Harbour", "The Lantern Choir", "c1", 0x4DE0702A, 0x33E0702A, playing = true, liked = true)
        val portraitAndLandscape = listOf(SizeF(380f, 147f), SizeF(760f, 120f))
        val (withCover, fds) = sent(WidgetViews.full(context, shown, orange, true, portraitAndLandscape))
        val (noCover, _) = sent(WidgetViews.full(context, shown.copy(playing = false), null, true, portraitAndLandscape))
        val (partial, partialFds) = sent(WidgetViews.partial(context, shown.copy(playing = false), true))
        assertTrue("the cover rides as shared memory", fds)
        assertTrue("a partial update carries no bitmap", !partialFds)
        File(out, "bytes.txt").writeText(
            "full, one widget, portrait and landscape: $withCover bytes in the parcel + the cover ${orange.width}x${orange.height} (${orange.allocationByteCount} bytes); without a cover $noCover bytes\n" +
                "partial (play/pause, heart, modes): $partial bytes, no bitmap\n",
        )
    }
}
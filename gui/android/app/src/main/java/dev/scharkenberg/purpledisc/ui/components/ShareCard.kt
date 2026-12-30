package dev.scharkenberg.purpledisc.ui.components

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.text.TextPaint
import android.text.TextUtils
import androidx.core.content.res.ResourcesCompat
import androidx.core.graphics.ColorUtils
import androidx.core.graphics.scale
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Track
import dev.scharkenberg.purpledisc.engine.kind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

// The card: 4:5, as messaging apps and stories show a picture whole.
private const val W = 1080
private const val H = 1350
private const val PAD = 96f
private const val COVER = W - 2 * PAD
private const val QR = 200

/** Shares [t] as a picture: its cover on the cover's own colour, title, artist and a QR code to its page. */
suspend fun shareCard(context: Context, t: Track) {
    val link = Engine.itemShareURL(t.kind, t.id)
    val cover = Engine.fetch(t.artworkUrl.replace(Regex("/\\d+x\\d+-"), "/1000x1000-"))
    val qr = Engine.qrPng(link, QR)
    val png = withContext(Dispatchers.Default) { drawCard(context, t, cover, qr) }
    shareFile(context, "purple-disc-${t.id}.png", "image/png", png, link)
}

private fun drawCard(context: Context, t: Track, coverBytes: ByteArray?, qrBytes: ByteArray?): ByteArray {
    val out = Bitmap.createBitmap(W, H, Bitmap.Config.ARGB_8888)
    val c = Canvas(out)
    val cover = coverBytes?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }
    // The cover's average colour, darkened so white text reads on it.
    val tint = cover?.scale(1, 1)?.getPixel(0, 0) ?: Color.rgb(0x6B, 0x3F, 0xA0)
    val top = ColorUtils.blendARGB(tint, Color.BLACK, 0.35f)
    val bottom = ColorUtils.blendARGB(tint, Color.BLACK, 0.8f)
    c.drawPaint(Paint().apply { shader = LinearGradient(0f, 0f, 0f, H.toFloat(), top, bottom, Shader.TileMode.CLAMP) })

    val box = RectF(PAD, PAD, PAD + COVER, PAD + COVER)
    if (cover != null) {
        c.save()
        c.clipPath(Path().apply { addRoundRect(box, 32f, 32f, Path.Direction.CW) })
        c.drawBitmap(cover, null, box, Paint(Paint.FILTER_BITMAP_FLAG))
        c.restore()
    }

    val semibold = ResourcesCompat.getFont(context, R.font.inter_semibold)
    val regular = ResourcesCompat.getFont(context, R.font.inter_regular)
    val qrLeft = W - PAD - QR
    val textWidth = qrLeft - PAD - 40f
    val title = TextPaint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE; textSize = 60f; typeface = semibold }
    val artist = TextPaint(Paint.ANTI_ALIAS_FLAG).apply { color = ColorUtils.setAlphaComponent(Color.WHITE, 0xB3); textSize = 44f; typeface = regular }
    val textTop = box.bottom + 96f
    c.drawText(TextUtils.ellipsize(t.name, title, textWidth, TextUtils.TruncateAt.END).toString(), PAD, textTop, title)
    c.drawText(TextUtils.ellipsize(t.artistLine, artist, textWidth, TextUtils.TruncateAt.END).toString(), PAD, textTop + 64f, artist)
    val mark = TextPaint(Paint.ANTI_ALIAS_FLAG).apply { color = ColorUtils.setAlphaComponent(Color.WHITE, 0x80); textSize = 32f; typeface = regular }
    c.drawText(context.getString(R.string.app_name), PAD, H - PAD + 8f, mark)

    qrBytes?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }?.let { qr ->
        val qrTop = H - PAD - QR
        val back = RectF(qrLeft - 16f, qrTop - 16f, qrLeft + QR + 16f, qrTop + QR + 16f)
        c.drawRoundRect(back, 24f, 24f, Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE })
        c.drawBitmap(qr, null, RectF(qrLeft, qrTop, qrLeft + QR, qrTop + QR), null)
    }
    return ByteArrayOutputStream().use { s -> out.compress(Bitmap.CompressFormat.PNG, 100, s); s.toByteArray() }
}

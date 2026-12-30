package dev.scharkenberg.purpledisc.player

import android.graphics.Bitmap
import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.util.BitmapLoader
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import dev.scharkenberg.purpledisc.engine.Engine
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import java.io.IOException

/**
 * The covers of the notification, the lock screen and the car, through the engine. Media3's own
 * loader would open a second HTTP stack and download each cover again, which the widget and the
 * cover's color (Engine.coverWash) have just fetched through the engine and its picture cache:
 * here the cover comes from that cache, on the engine's connections, and is decoded at the
 * size a notification shows rather than in full.
 */
@OptIn(UnstableApi::class)
internal class EngineBitmapLoader(private val scope: CoroutineScope) : BitmapLoader {

    override fun supportsMimeType(mimeType: String): Boolean = Util.isBitmapFactorySupportedMimeType(mimeType)

    override fun decodeBitmap(data: ByteArray): ListenableFuture<Bitmap> = load { data }

    override fun loadBitmap(uri: Uri): ListenableFuture<Bitmap> = load { Engine.fetch(uri.toString()) }

    private fun load(bytes: suspend () -> ByteArray?): ListenableFuture<Bitmap> {
        val f = SettableFuture.create<Bitmap>()
        scope.launch(Dispatchers.Default) {
            try {
                val b = bytes()?.let { PlayerWidget.decode(it, EDGE_PX) }
                if (b != null) f.set(b) else f.setException(IOException("no cover"))
            } catch (e: Exception) {
                f.setException(e)
            }
        }
        return f
    }

    private companion object {
        // The largest a media notification or the lock screen draws a cover.
        const val EDGE_PX = 512
    }
}

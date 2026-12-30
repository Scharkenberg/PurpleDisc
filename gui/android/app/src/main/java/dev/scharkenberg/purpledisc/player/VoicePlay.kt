package dev.scharkenberg.purpledisc.player

import android.app.SearchManager
import android.content.Context
import android.content.Intent
import android.provider.MediaStore
import androidx.media3.common.MediaItem
import dev.scharkenberg.purpledisc.PurpleDiscApplication
import kotlinx.coroutines.launch

/**
 * "Play <something> on Purple Disc" from the Assistant (phone and TV): the request's words are
 * searched and played as a car's voice request is (AutoLibrary.play); no words plays Flow.
 */
object VoicePlay {
    /** Plays the request [intent] carries, if it is one; true when it was. */
    fun handle(context: Context, intent: Intent?): Boolean {
        if (intent?.action != MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH) return false
        val query = intent.getStringExtra(SearchManager.QUERY).orEmpty()
        val app = context.applicationContext as PurpleDiscApplication
        app.appScope.launch {
            if (!Resumption.signIn(app, app.player)) return@launch
            val request = MediaItem.RequestMetadata.Builder().setSearchQuery(query).build()
            AutoLibrary(app, app.player).play(listOf(MediaItem.Builder().setRequestMetadata(request).build()))
        }
        return true
    }
}

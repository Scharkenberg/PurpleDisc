package dev.scharkenberg.purpledisc.engine

import android.icu.text.Transliterator
import android.os.Build
import androidx.annotation.RequiresApi

/**
 * The system's ICU, for lyrics in scripts the engine does not spell in Latin letters itself
 * (Chinese, Arabic, Hebrew, the Indic scripts, Thai). Android has it from 10 on; before that
 * such lines show without a Latin spelling.
 */
@RequiresApi(Build.VERSION_CODES.Q)
class SystemTransliterator : pdmobile.Transliterator {
    private val kept = HashMap<String, Transliterator?>()

    @Synchronized
    override fun latin(text: String, id: String): String {
        if (id !in kept) kept[id] = runCatching { Transliterator.getInstance(id) }.getOrNull()
        val t = kept[id] ?: return ""
        return runCatching { t.transliterate(text) }.getOrDefault("")
    }
}

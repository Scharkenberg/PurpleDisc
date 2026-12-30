package dev.scharkenberg.purpledisc.player

import android.content.Context
import android.content.res.Configuration
import dev.scharkenberg.purpledisc.R

/**
 * The widget's colors, read from its color resources (values/colors.xml, values-night/colors.xml),
 * their one source: the layouts use them by name, the code that tints at runtime and measures
 * the cover's wash reads them here. Each is the light and the dark value (ARGB).
 */
internal object WidgetColors {
    class Pair(val light: Int, val dark: Int) {
        fun of(night: Boolean) = if (night) dark else light
    }

    @Volatile private var read: Array<Pair>? = null

    private fun all(context: Context): Array<Pair> = read ?: run {
        fun at(night: Boolean): Context {
            val c = Configuration(context.resources.configuration)
            c.uiMode = (c.uiMode and Configuration.UI_MODE_NIGHT_MASK.inv()) or
                (if (night) Configuration.UI_MODE_NIGHT_YES else Configuration.UI_MODE_NIGHT_NO)
            return context.createConfigurationContext(c)
        }
        val light = at(false)
        val dark = at(true)
        fun pair(id: Int) = Pair(light.getColor(id), dark.getColor(id))
        arrayOf(pair(R.color.widget_surface), pair(R.color.widget_text), pair(R.color.widget_text_secondary), pair(R.color.mark))
            .also { read = it }
    }

    fun surface(context: Context) = all(context)[0]
    fun text(context: Context) = all(context)[1]
    fun textSecondary(context: Context) = all(context)[2]
    /** The mark's purple: Play/Pause's circle and a mode that is on. */
    fun purple(context: Context) = all(context)[3]
}

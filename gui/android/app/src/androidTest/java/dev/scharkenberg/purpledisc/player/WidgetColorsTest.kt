package dev.scharkenberg.purpledisc.player

import androidx.compose.ui.graphics.toArgb
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import dev.scharkenberg.purpledisc.ui.theme.BrandDark
import dev.scharkenberg.purpledisc.ui.theme.BrandLight
import dev.scharkenberg.purpledisc.ui.theme.MarkPurple
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith

/** The widget's colors (its color resources, read by WidgetColors) are the app theme's. */
@RunWith(AndroidJUnit4::class)
class WidgetColorsTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun widgetColorsAreTheTheme() {
        fun check(name: String, pair: WidgetColors.Pair, light: Int, dark: Int) {
            assertEquals("$name light", Integer.toHexString(light), Integer.toHexString(pair.light))
            assertEquals("$name dark", Integer.toHexString(dark), Integer.toHexString(pair.dark))
        }
        check("surface", WidgetColors.surface(context), BrandLight.surfaceContainerLow.toArgb(), BrandDark.surfaceContainerLow.toArgb())
        check("text", WidgetColors.text(context), BrandLight.onSurface.toArgb(), BrandDark.onSurface.toArgb())
        check("text2", WidgetColors.textSecondary(context), BrandLight.onSurfaceVariant.toArgb(), BrandDark.onSurfaceVariant.toArgb())
        check("purple", WidgetColors.purple(context), MarkPurple.toArgb(), MarkPurple.toArgb())
    }
}
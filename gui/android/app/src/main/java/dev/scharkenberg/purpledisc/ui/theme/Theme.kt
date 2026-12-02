package dev.scharkenberg.purpledisc.ui.theme

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import dev.scharkenberg.purpledisc.R

// Deezer brand purple: the TV app's accent and the seed of the brand schemes below.
val DeezerPurple = Color(0xFFA238FF)

// Behind Now Playing until the cover's own color is read.
val CoverFallback = Color(0xFF2A2433)

private val BrandLight = lightColorScheme(
    primary = Color(0xFF7F12D6),
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFFF1DBFF),
    onPrimaryContainer = Color(0xFF2E004E),
    secondaryContainer = Color(0xFFEDDDF6),
    onSecondaryContainer = Color(0xFF241A2C),
    tertiary = Color(0xFFA0307E),
    onTertiary = Color(0xFFFFFFFF),
    tertiaryContainer = Color(0xFFFFD7F0),
    onTertiaryContainer = Color(0xFF3D0030),
    background = Color(0xFFFCF8FF),
    onBackground = Color(0xFF1C1623),
    surface = Color(0xFFFCF8FF),
    onSurface = Color(0xFF1C1623),
    surfaceVariant = Color(0xFFE9DDF3),
    onSurfaceVariant = Color(0xFF4B4058),
    surfaceContainerLowest = Color(0xFFFFFFFF),
    surfaceContainerLow = Color(0xFFF6EFFC),
    surfaceContainer = Color(0xFFEFE6F8),
    surfaceContainerHigh = Color(0xFFE8DCF3),
    surfaceContainerHighest = Color(0xFFE0D2EE),
    outlineVariant = Color(0xFFCDBFDB),
    error = Color(0xFFBA1A1A),
    onError = Color(0xFFFFFFFF),
    errorContainer = Color(0xFFFFDAD6),
    onErrorContainer = Color(0xFF410002),
)

private val BrandDark = darkColorScheme(
    primary = Color(0xFFDFB7FF),
    onPrimary = Color(0xFF4B0080),
    primaryContainer = DeezerPurple,
    onPrimaryContainer = Color(0xFFFFFFFF),
    secondaryContainer = Color(0xFF4D3F57),
    onSecondaryContainer = Color(0xFFEDDDF6),
    tertiary = Color(0xFFFFAEE3),
    onTertiary = Color(0xFF5E0F4D),
    tertiaryContainer = Color(0xFFB8298F),
    onTertiaryContainer = Color(0xFFFFD7F0),
    background = Color(0xFF110C16),
    onBackground = Color(0xFFEBE1F2),
    surface = Color(0xFF110C16),
    onSurface = Color(0xFFEBE1F2),
    surfaceVariant = Color(0xFF4A3D58),
    onSurfaceVariant = Color(0xFFD0C2DC),
    surfaceContainerLowest = Color(0xFF0B070F),
    surfaceContainerLow = Color(0xFF1A1321),
    surfaceContainer = Color(0xFF211929),
    surfaceContainerHigh = Color(0xFF2B2235),
    surfaceContainerHighest = Color(0xFF362C42),
    outlineVariant = Color(0xFF4A3D58),
    error = Color(0xFFFFB4AB),
    onError = Color(0xFF690005),
    errorContainer = Color(0xFF93000A),
    onErrorContainer = Color(0xFFFFDAD6),
)

// Inter, the variable font the build copies to res/font from assets/fonts (OFL,
// assets/fonts/Inter-OFL.txt; weights 400 to 800, scripts/build-inter.py): from Android 8 each
// weight a named point on its weight axis.
// Android 7's font loader cannot open the variable file (Minikin: addFont failed): it takes the
// static Regular and SemiBold, so Medium draws as Regular and Bold or ExtraBold as SemiBold.
private val Inter = if (Build.VERSION.SDK_INT >= 26) {
    FontFamily(
        listOf(400, 500, 600, 700, 800).map { w ->
            Font(R.font.inter, FontWeight(w), FontStyle.Normal, variationSettings = FontVariation.Settings(FontVariation.weight(w)))
        },
    )
} else {
    FontFamily(Font(R.font.inter_regular, FontWeight.Normal), Font(R.font.inter_semibold, FontWeight.SemiBold))
}

// The type scale in Inter: headings semibold and a little tighter, titles semibold; the rest drop
// Material's tracking, which is set for Roboto and reads loose in Inter. Sizes (sp, with their line
// heights) from display to label: the small steps sit closer to the body than Material's, as on
// Windows (body 15, caption 13).
private class Scale(
    val display: IntArray, val headline: IntArray, val title: IntArray, val body: IntArray, val label: IntArray,
)

private val PhoneScale = Scale(
    display = intArrayOf(57, 45, 36), headline = intArrayOf(32, 28, 24), title = intArrayOf(22, 17, 15),
    body = intArrayOf(16, 15, 13), label = intArrayOf(14, 13, 12),
)

// Read from across a room: every step larger, the small ones most.
private val TvScale = Scale(
    display = intArrayOf(52, 44, 38), headline = intArrayOf(34, 30, 26), title = intArrayOf(22, 20, 18),
    body = intArrayOf(18, 17, 16), label = intArrayOf(17, 16, 15),
)

private fun typographyOf(s: Scale) = Typography().run {
    fun TextStyle.inter(size: Int, weight: FontWeight = fontWeight ?: FontWeight.Normal, tighter: Boolean = false) =
        copy(
            fontFamily = Inter,
            fontWeight = weight,
            fontSize = size.sp,
            // Body and label lines at 1.35, headings tighter.
            lineHeight = (if (tighter) size * 1.2f else size * 1.35f).sp,
            letterSpacing = if (tighter) (-0.02).em else 0.sp,
        )
    Typography(
        displayLarge = displayLarge.inter(s.display[0], FontWeight.SemiBold, tighter = true),
        displayMedium = displayMedium.inter(s.display[1], FontWeight.SemiBold, tighter = true),
        displaySmall = displaySmall.inter(s.display[2], FontWeight.SemiBold, tighter = true),
        headlineLarge = headlineLarge.inter(s.headline[0], FontWeight.SemiBold, tighter = true),
        headlineMedium = headlineMedium.inter(s.headline[1], FontWeight.SemiBold, tighter = true),
        headlineSmall = headlineSmall.inter(s.headline[2], FontWeight.SemiBold, tighter = true),
        titleLarge = titleLarge.inter(s.title[0], FontWeight.SemiBold),
        titleMedium = titleMedium.inter(s.title[1], FontWeight.SemiBold),
        titleSmall = titleSmall.inter(s.title[2], FontWeight.SemiBold),
        bodyLarge = bodyLarge.inter(s.body[0]),
        bodyMedium = bodyMedium.inter(s.body[1]),
        bodySmall = bodySmall.inter(s.body[2]),
        labelLarge = labelLarge.inter(s.label[0], FontWeight.SemiBold),
        labelMedium = labelMedium.inter(s.label[1], FontWeight.Medium),
        labelSmall = labelSmall.inter(s.label[2], FontWeight.Medium),
    )
}

private val AppTypography = typographyOf(PhoneScale)
private val TvTypography = typographyOf(TvScale)

// Corners as every app has them (6, 8, 12): the shapes the app had, with the two outside that
// set (Material's extraSmall 4 and large 16) brought to 6 and 12, and sheets and dialogs 12.
private val AppShapes = Shapes(
    extraSmall = RoundedCornerShape(6.dp),
    small = RoundedCornerShape(8.dp),
    medium = RoundedCornerShape(12.dp),
    large = RoundedCornerShape(12.dp),
    extraLarge = RoundedCornerShape(12.dp),
)

/** Whether dynamic color (Material You) is possible on this device (API 31+). */
val materialYouSupported: Boolean get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S

/**
 * The look the Settings change, provided from the Activity: dynamic color and its switch, and the
 * theme (0 as the system, 1 light, 2 dark) with its choice.
 */
data class MaterialYouState(
    val enabled: Boolean = true,
    val set: (Boolean) -> Unit = {},
    val theme: Int = 0,
    val setTheme: (Int) -> Unit = {},
)

val LocalMaterialYou = staticCompositionLocalOf { MaterialYouState() }

/**
 * The app theme: light or dark as the system is (or always dark, for TV), with the system's
 * dynamic colors when [dynamicColor] is on and the device has them, else the brand schemes.
 */
@Composable
fun PurpleDiscTheme(
    dynamicColor: Boolean = true,
    dark: Boolean = isSystemInDarkTheme(),
    // The television's larger type scale.
    tv: Boolean = false,
    content: @Composable () -> Unit,
) {
    val context = LocalContext.current
    // Built once per choice: a new scheme object would redraw every screen (MaterialTheme
    // provides it as a static local). A wallpaper change recreates the activity, and with it this.
    val colorScheme = remember(dynamicColor, dark) {
        when {
            dynamicColor && materialYouSupported -> if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
            dark -> BrandDark
            else -> BrandLight
        }
    }
    MaterialTheme(
        colorScheme = colorScheme,
        // Material's expressive motion: springs with a little bounce.
        motionScheme = MotionScheme.expressive(),
        typography = if (tv) TvTypography else AppTypography,
        shapes = AppShapes,
        content = content,
    )
}

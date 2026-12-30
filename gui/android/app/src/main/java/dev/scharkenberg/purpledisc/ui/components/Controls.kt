package dev.scharkenberg.purpledisc.ui.components

import androidx.compose.material3.Text
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.ProvideTextStyle
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.ui.theme.Space

// The app's buttons and chips: Material's, with rounded rectangles instead of pills and one flat
// color of the scheme each, so they follow Material You and the brand scheme alike.

internal const val DISABLED_ALPHA = 0.38f

/** A button's label on one line however long the language makes it ("Zufallswiedergabe"): the
 * type steps down to fit, never wraps or breaks a word. */
@Composable
fun ButtonLabel(text: String) {
    val style = androidx.compose.material3.LocalTextStyle.current
    Text(
        text, maxLines = 1, softWrap = false,
        autoSize = androidx.compose.foundation.text.TextAutoSize.StepBased(minFontSize = 10.sp, maxFontSize = style.fontSize),
    )
}

/** A filled button in the primary color; [tonal]: a quiet fill, for the second of two. */
@Composable
fun AppButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    tonal: Boolean = false,
    content: @Composable RowScope.() -> Unit,
) {
    val c = MaterialTheme.colorScheme
    Surface(
        onClick = onClick,
        modifier = modifier.tvFocusRing(MaterialTheme.shapes.medium).alpha(if (enabled) 1f else DISABLED_ALPHA).semantics { role = Role.Button },
        enabled = enabled,
        shape = MaterialTheme.shapes.medium,
        color = if (tonal) c.surfaceContainerHighest else c.primary,
        contentColor = if (tonal) c.onSurface else c.onPrimary,
    ) {
        Row(
            Modifier
                .defaultMinSize(minWidth = ButtonDefaults.MinWidth, minHeight = ButtonDefaults.MinHeight)
                .padding(ButtonDefaults.ContentPadding),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ProvideTextStyle(MaterialTheme.typography.labelLarge) { content() }
        }
    }
}

/** An outlined button. */
@Composable
fun FramedButton(onClick: () -> Unit, modifier: Modifier = Modifier, content: @Composable RowScope.() -> Unit) {
    OutlinedButton(
        onClick = onClick,
        modifier = modifier,
        shape = MaterialTheme.shapes.medium,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        content = content,
    )
}

/** A button's leading icon, at Material's icon size. */
@Composable
fun ButtonIcon(icon: ImageVector) {
    Icon(icon, contentDescription = null, modifier = Modifier.padding(end = Space.s).size(ButtonDefaults.IconSize))
}

/** A filter chip: a quiet fill; the text's color as its fill when selected, which stands out on any page. */
@Composable
fun AppChip(
    selected: Boolean,
    onClick: () -> Unit,
    label: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    leadingIcon: (@Composable () -> Unit)? = null,
) {
    val c = MaterialTheme.colorScheme
    Surface(
        selected = selected,
        onClick = onClick,
        modifier = modifier.tvFocusRing(MaterialTheme.shapes.small).alpha(if (enabled) 1f else DISABLED_ALPHA).semantics { role = Role.Checkbox },
        enabled = enabled,
        shape = MaterialTheme.shapes.small,
        color = if (selected) c.onSurface else c.surfaceContainerHigh,
        contentColor = if (selected) c.surface else c.onSurface,
    ) {
        Row(
            Modifier
                .heightIn(min = FilterChipDefaults.Height)
                .padding(start = if (leadingIcon != null) Space.s else Space.l, end = Space.l),
            horizontalArrangement = Arrangement.spacedBy(Space.s),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            leadingIcon?.invoke()
            ProvideTextStyle(MaterialTheme.typography.labelLarge, label)
        }
    }
}

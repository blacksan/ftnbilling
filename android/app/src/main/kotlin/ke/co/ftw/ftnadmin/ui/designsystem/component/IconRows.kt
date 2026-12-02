package ke.co.ftw.ftnadmin.ui.designsystem.component

import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Alpha of the soft tinted circle behind a duotone icon (mock-up `tealbg` etc.: the tone at ~14 %). */
const val ICON_TINT_ALPHA = 0.14f

/** A duotone icon in [color] on a soft circle of the same colour at [ICON_TINT_ALPHA]; decorative. */
@Composable
fun TintedIcon(icon: ImageVector, color: Color, modifier: Modifier = Modifier, size: Dp = 46.dp, iconSize: Dp = 24.dp) {
    Box(modifier.size(size).background(color.copy(alpha = ICON_TINT_ALPHA), CircleShape), contentAlignment = Alignment.Center) {
        Icon(icon, contentDescription = null, tint = color, modifier = Modifier.size(iconSize))
    }
}

/** Tone of an [IconRow]: the brand teal, the error red (destructive actions) or the gold warning. */
enum class RowTone { Primary, Error, Warning }

@Composable
fun RowTone.color(): Color = when (this) {
    RowTone.Primary -> MaterialTheme.colorScheme.primary
    RowTone.Error -> MaterialTheme.colorScheme.error
    RowTone.Warning -> ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme.extended.warning
}

/**
 * A row of a grouped card (More screen): tinted icon circle, title (in the error colour for a destructive row), subtitle,
 * chevron. The whole row is one button of at least 66 dp.
 */
@Composable
fun IconRow(
    icon: ImageVector,
    title: String,
    subtitle: String,
    onClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    tone: RowTone = RowTone.Primary,
    enabled: Boolean = true,
    /** Replaces the chevron (a value, a spinner, a button); rows without [onClick] show no chevron. */
    trailing: (@Composable () -> Unit)? = null,
    /** Lines of [subtitle] before it is cut; pass [Int.MAX_VALUE] for text that must be read whole (an error). */
    subtitleMaxLines: Int = 2,
) {
    val c = tone.color()
    // A row without a click is still read as one item (title, subtitle and value together).
    val click = if (onClick != null) Modifier.clickable(enabled = enabled, role = Role.Button, onClick = onClick) else Modifier.semantics(mergeDescendants = true) {}
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 66.dp)
            .then(click)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        TintedIcon(icon, c)
        Column(Modifier.weight(1f)) {
            Text(
                title,
                style = MaterialTheme.typography.titleMedium,
                color = if (tone == RowTone.Error) c else MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = subtitleMaxLines, overflow = TextOverflow.Ellipsis)
            }
        }
        when {
            trailing != null -> trailing()
            onClick != null -> Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

/** A card holding [IconRow]s separated by hairlines. */
@Composable
fun RowGroup(modifier: Modifier = Modifier, rows: List<@Composable () -> Unit>) {
    OdinCard(modifier.fillMaxWidth(), colors = tileColors()) {
        rows.forEachIndexed { i, row ->
            if (i > 0) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
            row()
        }
    }
}

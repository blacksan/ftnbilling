package ke.co.ftw.ftnadmin.ui.designsystem.component

import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.background
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp

/** A checkbox whose whole row (48 dp tall at least) toggles, with one focus stop and the label as its name. */
@Composable
fun CheckRow(checked: Boolean, onChange: (Boolean) -> Unit, label: String, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Row(
        modifier.fillMaxWidth().heightIn(min = 48.dp)
            .toggleable(value = checked, enabled = enabled, role = Role.Checkbox, onValueChange = onChange)
            .padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked = checked, onCheckedChange = null, enabled = enabled)
        Spacer(Modifier.width(12.dp))
        Text(label, style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onSurface, modifier = Modifier.weight(1f))
    }
}

/**
 * A switch whose whole row toggles (one focus stop); the label wraps and the switch stays at the end. With [icon] it is an
 * [IconRow]-style row (tinted circle, title, [subtitle]) for grouped cards such as Settings.
 */
@Composable
fun SwitchRow(
    checked: Boolean,
    onChange: (Boolean) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    subtitle: String? = null,
    icon: androidx.compose.ui.graphics.vector.ImageVector? = null,
) {
    Row(
        modifier.fillMaxWidth().heightIn(min = if (icon != null) 66.dp else 48.dp)
            .toggleable(value = checked, enabled = enabled, role = Role.Switch, onValueChange = onChange)
            .padding(horizontal = if (icon != null) 16.dp else 4.dp, vertical = if (icon != null) 10.dp else 0.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) {
            TintedIcon(icon, MaterialTheme.colorScheme.primary)
            Spacer(Modifier.width(14.dp))
        }
        androidx.compose.foundation.layout.Column(Modifier.weight(1f)) {
            Text(
                label,
                style = if (icon != null) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurface,
            )
            if (!subtitle.isNullOrBlank()) {
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Spacer(Modifier.width(12.dp))
        Switch(checked = checked, onCheckedChange = null, enabled = enabled)
    }
}

/** A radio row whose whole row selects. Put several in a Column with `Modifier.selectableGroup()`. */
@Composable
fun RadioRow(selected: Boolean, onSelect: () -> Unit, modifier: Modifier = Modifier, content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit) {
    Row(
        modifier.fillMaxWidth().heightIn(min = 48.dp)
            .selectable(selected = selected, role = Role.RadioButton, onClick = onSelect)
            .padding(horizontal = 4.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RadioButton(selected = selected, onClick = null)
        Spacer(Modifier.width(12.dp))
        content()
    }
}

/** A status dot centred on the first line of text beside it, whatever the font scale (the line height scales with it). */
@Composable
fun FirstLineDot(color: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier, style: androidx.compose.ui.text.TextStyle = MaterialTheme.typography.bodyMedium) {
    val h = with(androidx.compose.ui.platform.LocalDensity.current) { style.lineHeight.toDp() }
    androidx.compose.foundation.layout.Box(modifier.heightIn(min = h).height(h), contentAlignment = Alignment.Center) {
        androidx.compose.material3.Surface(Modifier.size(12.dp), shape = androidx.compose.foundation.shape.CircleShape, color = color) {}
    }
}

/**
 * One-of-n switch of the Odin design (Home's Today / Money / Network, a card's range): the options as pills, the selected
 * one filled with primary, the change animated with the theme's motion scheme. Every option is a tab (Role.Tab, one stop
 * each, "n of m" from the selectable group) at least 48 dp tall; the visible pill sits inside that touch area. [track] draws
 * the inset well behind the options (for a switch inside a card); [compact] uses the smaller label.
 */
@OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun SegmentedPills(
    options: List<String>,
    selected: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
    track: Boolean = false,
    compact: Boolean = false,
) {
    val s = MaterialTheme.colorScheme
    val effects = MaterialTheme.motionScheme.defaultEffectsSpec<androidx.compose.ui.graphics.Color>()
    val shape = androidx.compose.foundation.shape.CircleShape
    val well = if (track) {
        Modifier.clip(shape).background(ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme.extended.inset).padding(horizontal = 4.dp)
    } else {
        Modifier
    }
    Row(modifier.selectableGroup().then(well), verticalAlignment = Alignment.CenterVertically) {
        options.forEachIndexed { i, label ->
            val on = i == selected
            val fill by androidx.compose.animation.animateColorAsState(if (on) s.primary else s.primary.copy(alpha = 0f), effects, label = "segment")
            val ink by androidx.compose.animation.animateColorAsState(if (on) s.onPrimary else s.onSurfaceVariant, effects, label = "segmentText")
            androidx.compose.foundation.layout.Box(
                Modifier
                    .heightIn(min = 48.dp)
                    .clip(shape)
                    .selectable(selected = on, role = Role.Tab, onClick = { onSelect(i) }),
                contentAlignment = Alignment.Center,
            ) {
                androidx.compose.foundation.layout.Box(
                    Modifier.background(fill, shape).padding(horizontal = if (compact) 12.dp else 16.dp, vertical = 6.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        label,
                        style = if (compact) MaterialTheme.typography.labelMedium else MaterialTheme.typography.labelLarge,
                        color = ink,
                        maxLines = 1,
                        softWrap = false,
                    )
                }
            }
        }
    }
}

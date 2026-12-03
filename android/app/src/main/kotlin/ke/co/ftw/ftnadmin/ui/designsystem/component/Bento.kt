package ke.co.ftw.ftnadmin.ui.designsystem.component

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

/*
 * Pieces of the Home "bento" cards (android/design mock-ups V3): the card header, the big figure, the inset chart well and
 * the share and meter bars. Cards themselves are [OdinCard], so their edges stay the app's.
 */

/**
 * Header of a dashboard card: a small tinted duotone [icon], the overline [title] (a heading for TalkBack; it wraps to a
 * second line instead of being cut), and an optional [trailing] piece (a status pill, a range switch, a total) that moves
 * under the title when the row is too narrow (360 dp at a large font size). [compact] is the dense header of the Home cards:
 * a 24 dp icon, a 12 sp title and a 24 dp minimum row.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun CardHeader(
    title: String,
    icon: ImageVector,
    tint: Color,
    modifier: Modifier = Modifier,
    compact: Boolean = false,
    trailing: (@Composable () -> Unit)? = null,
) {
    val row = if (compact) 24.dp else 40.dp
    FlowRow(
        modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(Modifier.heightIn(min = row), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(if (compact) 8.dp else 10.dp)) {
            if (compact) TintedIcon(icon, tint, size = 24.dp, iconSize = 14.dp) else TintedIcon(icon, tint, size = 32.dp, iconSize = 18.dp)
            OverlineLabel(title, Modifier.semantics { heading() }, maxLines = 2, compact = compact)
        }
        if (trailing != null) {
            Box(Modifier.heightIn(min = row), contentAlignment = Alignment.CenterStart) { trailing() }
        }
    }
}

/**
 * The big number of a card on one baseline with its small words: an optional [prefix] ("KES"), the [value] in [style] and
 * [color], then the [unit] ("Mbps down", "of 27"), which wraps rather than squeezing the number.
 */
@Composable
fun BigFigure(
    value: String,
    modifier: Modifier = Modifier,
    unit: String? = null,
    prefix: String? = null,
    color: Color = MaterialTheme.colorScheme.onSurface,
    style: TextStyle = MaterialTheme.typography.displaySmall,
) {
    val small = MaterialTheme.typography.labelLarge
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(modifier, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        if (prefix != null) Text(prefix, Modifier.alignByBaseline(), style = small, color = muted, maxLines = 1, softWrap = false)
        Text(value, Modifier.alignByBaseline(), style = style, color = color, maxLines = 1, softWrap = false)
        if (!unit.isNullOrBlank()) Text(unit, Modifier.alignByBaseline(), style = small, color = muted, maxLines = 2)
    }
}

/** A recessed well inside a card for a chart or a strip: the theme's inset tone with the field corner radius ([compact]: tighter padding). */
@Composable
fun InsetPanel(modifier: Modifier = Modifier, compact: Boolean = false, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.extraSmall)
            .background(AppTheme.extended.inset)
            .padding(horizontal = if (compact) 8.dp else 12.dp, vertical = if (compact) 6.dp else 10.dp),
        content = content,
    )
}

/** Opacity of the n-th slice of a [ShareBar] and of its legend swatch: the first slice solid, then fainter. */
fun shareAlpha(index: Int): Float = when (index) {
    0 -> 1f
    1 -> 0.6f
    2 -> 0.32f
    else -> 0.18f
}

/** One bar split into slices in proportion to [weights], all in [color] at [shareAlpha]; decorative (the legend carries the numbers). */
@Composable
fun ShareBar(weights: List<Float>, color: Color, modifier: Modifier = Modifier) {
    val shown = weights.filter { it > 0f }
    if (shown.isEmpty()) return
    Row(modifier.fillMaxWidth().height(12.dp).clip(CircleShape), horizontalArrangement = Arrangement.spacedBy(3.dp)) {
        shown.forEachIndexed { i, w ->
            Box(Modifier.weight(w).fillMaxHeight().background(color.copy(alpha = shareAlpha(i))))
        }
    }
}

/** The small square key of a [ShareBar] slice. */
@Composable
fun ShareSwatch(index: Int, color: Color, modifier: Modifier = Modifier) {
    Box(modifier.size(10.dp).background(color.copy(alpha = shareAlpha(index)), RoundedCornerShape(3.dp)))
}

/** A thin meter: [fraction] (0..1) of the track filled with [color]; decorative (the row's text carries the number). */
@Composable
fun MeterBar(fraction: Float, color: Color, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().height(8.dp).clip(CircleShape).background(MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f))) {
        val f = fraction.coerceIn(0f, 1f)
        if (f > 0f) Box(Modifier.fillMaxWidth(f).fillMaxHeight().clip(CircleShape).background(color))
    }
}

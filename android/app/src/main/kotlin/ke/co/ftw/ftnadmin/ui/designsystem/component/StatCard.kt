package ke.co.ftw.ftnadmin.ui.designsystem.component

import ke.co.ftw.ftnadmin.ui.designsystem.chart.Sparkline
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

/**
 * Tone of a stat tile. Tiles are neutral cards; the tone only colours the number (Feature = the gold brand accent for the
 * headline money figure, Warn and Bad = status) and the sparkline.
 */
enum class CardTone { Feature, Brand, Info, Teal, Good, Warn, Bad, Neutral }

/** Colour of the tile's number. */
@Composable
private fun CardTone.valueColor(): Color {
    val s = MaterialTheme.colorScheme
    return when (this) {
        CardTone.Feature -> s.secondary
        CardTone.Warn -> AppTheme.extended.warning
        CardTone.Bad -> s.error
        else -> s.onSurface
    }
}

/** Colour of the tile's sparkline. */
@Composable
private fun CardTone.accent(): Color {
    val s = MaterialTheme.colorScheme
    val x = AppTheme.extended
    return when (this) {
        CardTone.Good -> x.success
        CardTone.Warn -> x.warning
        CardTone.Bad -> s.error
        CardTone.Info -> s.tertiary
        CardTone.Feature -> s.secondary
        CardTone.Brand, CardTone.Teal, CardTone.Neutral -> s.primary
    }
}

/** Card colours shared by the tiles and the Home cards: the mock-up's `s1` card tone, no outline. */
@Composable
fun tileColors() = CardDefaults.cardColors(
    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
    contentColor = MaterialTheme.colorScheme.onSurface,
)

/**
 * Stat tile: 24 dp card, an 11 sp upper-case label, a large semibold tabular number with a small unit, an optional sub line and
 * sparkline. The number and unit sit in a [FlowRow] so a large font scale wraps the unit instead of squeezing text.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun StatCard(
    label: String,
    value: String,
    modifier: Modifier = Modifier,
    unit: String = "",
    sub: String = "",
    tone: CardTone = CardTone.Neutral,
    spark: List<Double> = emptyList(),
    onClick: (() -> Unit)? = null,
    /** Lines the label may take before it ends in an ellipsis; raise it for sentences. */
    labelMaxLines: Int = 1,
) {
    val desc = listOf(label, "$value $unit".trim(), sub).filter { it.isNotBlank() }.joinToString(", ")
    val accent = tone.accent()
    val valueColor = tone.valueColor()
    val body: @Composable () -> Unit = {
        Column(Modifier.padding(16.dp).fillMaxWidth()) {
            OverlineLabel(label, maxLines = labelMaxLines)
            Spacer(Modifier.height(8.dp))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalArrangement = Arrangement.Bottom) {
                // The number shrinks (26 sp down to 14 sp) to fit its card instead of losing digits; the card width
                // limits it, so the FlowRow wraps the unit under it first.
                Text(
                    value,
                    style = MaterialTheme.typography.headlineMedium,
                    color = valueColor,
                    maxLines = 1,
                    softWrap = false,
                    autoSize = TextAutoSize.StepBased(minFontSize = 14.sp, maxFontSize = MaterialTheme.typography.headlineMedium.fontSize),
                )
                if (unit.isNotBlank()) {
                    Text(
                        unit,
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier.padding(bottom = 3.dp),
                    )
                }
            }
            if (sub.isNotBlank()) {
                Text(
                    sub,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 6.dp),
                )
            }
            if (spark.size >= 2) {
                Spacer(Modifier.height(8.dp))
                Sparkline(spark, color = accent, height = 32.dp)
            }
        }
    }
    val m = modifier.semantics(mergeDescendants = true) { contentDescription = desc }
    if (onClick != null) {
        OdinCard(onClick = onClick, modifier = m, colors = tileColors()) { body() }
    } else {
        OdinCard(modifier = m, colors = tileColors()) { body() }
    }
}

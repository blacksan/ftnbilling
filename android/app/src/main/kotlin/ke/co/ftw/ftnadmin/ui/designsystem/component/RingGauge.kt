package ke.co.ftw.ftnadmin.ui.designsystem.component

import ke.co.ftw.ftnadmin.ui.designsystem.chart.Sparkline
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Ring gauge for a percentage: a faint full track and a rounded arc from the top, clockwise. [percent] is clamped to 0..100. */
@Composable
fun RingGauge(
    percent: Double,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.primary,
    size: Dp = 76.dp,
    stroke: Dp = 8.dp,
) {
    val track = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)
    val sweep by animateFloatAsState((percent.coerceIn(0.0, 100.0) / 100.0 * 360.0).toFloat(), tween(600), label = "ring")
    Canvas(modifier.size(size)) {
        val w = stroke.toPx()
        val d = this.size.minDimension - w
        val topLeft = Offset(w / 2f, w / 2f)
        drawArc(track, startAngle = 0f, sweepAngle = 360f, useCenter = false, topLeft = topLeft, size = Size(d, d), style = Stroke(w))
        if (sweep > 0f) {
            drawArc(color, startAngle = -90f, sweepAngle = sweep, useCenter = false, topLeft = topLeft, size = Size(d, d), style = Stroke(w, cap = StrokeCap.Round))
        }
    }
}

/**
 * Ring gauge card (mock-up `ring`): the gauge, then an upper-case label over the big number with its unit, an optional sub
 * line and an optional small sparkline of the recent history.
 */
@Composable
fun RingStatCard(
    label: String,
    percent: Double,
    value: String,
    modifier: Modifier = Modifier,
    unit: String = "%",
    sub: String = "",
    color: Color = MaterialTheme.colorScheme.primary,
    spark: List<Double> = emptyList(),
) {
    val desc = listOf(label, "$value $unit".trim(), sub).filter { it.isNotBlank() }.joinToString(", ")
    OdinCard(modifier.semantics(mergeDescendants = true) { contentDescription = desc }, colors = tileColors()) {
        Column(Modifier.padding(16.dp).fillMaxWidth()) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                RingGauge(percent, color = color, size = 72.dp)
                Column(Modifier.weight(1f)) {
                    OverlineLabel(label)
                    Row(verticalAlignment = Alignment.Bottom) {
                        Text(value, style = MaterialTheme.typography.headlineLarge, color = MaterialTheme.colorScheme.onSurface, maxLines = 1)
                        Text(
                            unit,
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            modifier = Modifier.padding(start = 2.dp, bottom = 4.dp),
                        )
                    }
                    if (sub.isNotBlank()) {
                        Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
            if (spark.size >= 2) {
                Spacer(Modifier.height(8.dp))
                Sparkline(spark, color = color, height = 28.dp)
            }
        }
    }
}

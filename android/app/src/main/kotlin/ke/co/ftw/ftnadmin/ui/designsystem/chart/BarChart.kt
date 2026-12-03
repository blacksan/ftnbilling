package ke.co.ftw.ftnadmin.ui.designsystem.chart

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Opacity of the bars before the current one (the last bar is solid), as in the mock-ups. */
private const val PAST_BAR_ALPHA = 0.62f

/**
 * Vertical bars in [color], oldest first: the last (current) bar solid, the others at 62 %; a zero value still shows a
 * 3 dp stub so an empty day reads as a day. Optional [average] (same length) is drawn as a line over the bars in the ink
 * colour. With [axis] the Y axis runs from 0 to a nice maximum ([speedAxis]) with labelled gridlines and the [unit] over
 * it; [xLabels] (same length, blank for none) go under the bars. A footer row can name the [startLabel], the average line
 * ([averageLabel]) and the [endLabel]. TalkBack reads [summary] only.
 */
@Composable
fun BarChart(
    values: List<Double>,
    color: Color,
    summary: String,
    modifier: Modifier = Modifier,
    plotHeight: Dp = 120.dp,
    average: List<Double>? = null,
    axis: Boolean = false,
    unit: String? = null,
    xLabels: List<String> = emptyList(),
    startLabel: String? = null,
    endLabel: String? = null,
    averageLabel: String? = null,
) {
    if (values.isEmpty()) return
    val ink = MaterialTheme.colorScheme.onSurface
    val grid = ink.copy(alpha = 0.08f)
    val labelStyle: TextStyle = MaterialTheme.typography.labelSmall.copy(
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        letterSpacing = MaterialTheme.typography.bodySmall.letterSpacing,
    )
    val measurer = rememberTextMeasurer()
    val density = LocalDensity.current
    val lineH = with(density) { labelStyle.lineHeight.toDp() }
    val top = (values + average.orEmpty()).maxOrNull() ?: 0.0
    val scale = speedAxis(top)
    val labels = xLabels.takeIf { it.size == values.size && it.any { l -> l.isNotBlank() } }
    val canvasH = plotHeight + (if (axis) lineH / 2 else 0.dp) + (if (labels != null) lineH + 4.dp else 0.dp)

    Column(modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = summary }) {
        if (axis && unit != null) Text(unit, style = labelStyle)
        Canvas(Modifier.fillMaxWidth().height(canvasH)) {
            val tickLayouts = if (axis) scale.ticks.map { measurer.measure(formatTick(it), labelStyle) } else emptyList()
            val gutter = if (axis) tickLayouts.maxOf { it.size.width }.toFloat() + 6.dp.toPx() else 0f
            val plotTop = if (axis) lineH.toPx() / 2f else 0f
            val plotH = plotHeight.toPx()
            val bottom = plotTop + plotH
            val left = gutter
            val w = size.width - left
            val n = values.size
            val gap = (if (n > 20) 3.dp else 6.dp).toPx()
            val bw = ((w - gap * (n - 1)) / n).coerceAtLeast(1f)
            fun y(v: Double) = bottom - (v / scale.max).toFloat().coerceIn(0f, 1f) * plotH
            fun cx(i: Int) = left + i * (bw + gap) + bw / 2f

            if (axis) {
                scale.ticks.forEachIndexed { i, t ->
                    val yy = y(t)
                    drawLine(grid, Offset(left, yy), Offset(size.width, yy), strokeWidth = 1.dp.toPx())
                    val l = tickLayouts[i]
                    drawText(l, topLeft = Offset(gutter - 6.dp.toPx() - l.size.width, yy - l.size.height / 2f))
                }
            }
            val stub = 3.dp.toPx()
            val r = minOf(bw / 2f, 6.dp.toPx())
            values.forEachIndexed { i, v ->
                val h = maxOf(stub, bottom - y(v))
                val x = left + i * (bw + gap)
                drawRoundRect(
                    color.copy(alpha = if (i == n - 1) 1f else PAST_BAR_ALPHA),
                    topLeft = Offset(x, bottom - h),
                    size = Size(bw, h),
                    cornerRadius = CornerRadius(r, r),
                )
            }
            if (average != null && average.size == n && n > 1) {
                val p = Path().apply {
                    moveTo(cx(0), y(average[0]))
                    for (i in 1 until n) lineTo(cx(i), y(average[i]))
                }
                drawPath(p, ink.copy(alpha = 0.85f), style = Stroke(2.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
            }
            labels?.forEachIndexed { i, label ->
                if (label.isBlank()) return@forEachIndexed
                val l = measurer.measure(label, labelStyle)
                val lx = (cx(i) - l.size.width / 2f).coerceIn(0f, (size.width - l.size.width).coerceAtLeast(0f))
                drawText(l, topLeft = Offset(lx, bottom + 4.dp.toPx()))
            }
        }
        if (startLabel != null || endLabel != null || averageLabel != null) {
            Row(
                Modifier.fillMaxWidth().padding(top = 6.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(startLabel.orEmpty(), style = labelStyle)
                if (averageLabel != null) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Canvas(Modifier.size(width = 18.dp, height = 8.dp)) {
                            drawLine(
                                ink.copy(alpha = 0.85f),
                                Offset(1.dp.toPx(), size.height / 2f),
                                Offset(size.width - 1.dp.toPx(), size.height / 2f),
                                strokeWidth = 2.dp.toPx(),
                                cap = StrokeCap.Round,
                            )
                        }
                        Text(averageLabel, style = labelStyle)
                    }
                }
                Text(endLabel.orEmpty(), style = labelStyle)
            }
        }
    }
}

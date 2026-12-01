package ke.co.ftw.ftnadmin.ui.common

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
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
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
import java.time.Instant
import java.time.ZoneId

/** Dotted stroke (round 1 dp dashes, 5 dp apart): solid vs dotted tells series apart without colour. */
private fun dotted(density: Float) = PathEffect.dashPathEffect(floatArrayOf(1f * density, 5f * density))

/**
 * One series of an [AxisLineChart]. [fill] draws the soft area under it; [dotted] draws it dotted (no fill); [stepped]
 * draws horizontal-then-vertical steps instead of a curve. [label] names it in the legend.
 */
data class ChartLine(
    val values: List<Double>,
    val color: Color,
    val label: String? = null,
    val fill: Boolean = false,
    val dotted: Boolean = false,
    val stepped: Boolean = false,
)

/**
 * Line chart with labelled axes: Y from 0 to a nice maximum ([speedAxis]; or 0..[fixedMax]) with 3-4 gridlines, tick labels
 * and the [unit] over the axis; X in 24-hour HH:mm (or relative time when the samples have no timestamps). The first line
 * gets an end dot. A legend names the lines that have a label. TalkBack reads [summary] only.
 */
@Composable
fun AxisLineChart(
    lines: List<ChartLine>,
    unit: String,
    summary: String,
    modifier: Modifier = Modifier,
    times: List<Instant?> = emptyList(),
    stepS: Int? = null,
    plotHeight: Dp = 72.dp,
    fixedMax: Double? = null,
) {
    val main = lines.firstOrNull()?.values.orEmpty()
    if (main.size < 2) return
    val shown = lines.filter { it.values.size >= 2 }
    val axis = if (fixedMax != null) SpeedAxis(fixedMax, niceStep(fixedMax / 2.0)) else speedAxis(shown.flatMap { it.values }.maxOrNull() ?: 0.0)
    val ticks = remember(main.size, times, stepS) { seriesTicks(main.size, times, stepS, ZoneId.systemDefault()) }

    val grid = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)
    val labelStyle: TextStyle = MaterialTheme.typography.labelSmall.copy(
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        letterSpacing = MaterialTheme.typography.bodySmall.letterSpacing,
    )
    val measurer = rememberTextMeasurer()
    val density = LocalDensity.current
    val lineH = with(density) { labelStyle.lineHeight.toDp() }

    Column(modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = summary }) {
        Text(unit, style = labelStyle)
        // Room above the plot for half a label (the top tick is centred on its gridline) and below for the time labels.
        Canvas(Modifier.fillMaxWidth().height(plotHeight + lineH + lineH / 2 + 4.dp)) {
            val tickLayouts = axis.ticks.map { measurer.measure(formatTick(it), labelStyle) }
            val gutter = tickLayouts.maxOf { it.size.width }.toFloat() + 6.dp.toPx()
            val top = lineH.toPx() / 2f
            val plotH = plotHeight.toPx()
            val bottom = top + plotH
            val dot = 4.dp.toPx()
            val left = gutter
            val right = size.width - dot
            val w = right - left
            fun y(v: Double) = bottom - (v / axis.max).toFloat().coerceIn(0f, 1f) * plotH
            fun x(i: Int, n: Int) = left + w * i / (n - 1)

            axis.ticks.forEachIndexed { i, t ->
                val yy = y(t)
                drawLine(grid, Offset(left, yy), Offset(size.width, yy), strokeWidth = 1.dp.toPx())
                val l = tickLayouts[i]
                drawText(l, topLeft = Offset(gutter - 6.dp.toPx() - l.size.width, yy - l.size.height / 2f))
            }

            fun path(v: List<Double>, stepped: Boolean): Path = Path().apply {
                moveTo(x(0, v.size), y(v[0]))
                for (i in 1 until v.size) {
                    if (stepped) {
                        lineTo(x(i, v.size), y(v[i - 1]))
                        lineTo(x(i, v.size), y(v[i]))
                    } else {
                        val mx = (x(i - 1, v.size) + x(i, v.size)) / 2f
                        cubicTo(mx, y(v[i - 1]), mx, y(v[i]), x(i, v.size), y(v[i]))
                    }
                }
            }
            shown.forEach { line ->
                val p = path(line.values, line.stepped)
                if (line.fill && !line.dotted) {
                    val area = Path().apply {
                        addPath(p)
                        lineTo(x(line.values.size - 1, line.values.size), bottom)
                        lineTo(left, bottom)
                        close()
                    }
                    drawPath(area, line.color.copy(alpha = 0.13f))
                }
                val stroke = if (line.dotted) {
                    Stroke(2.dp.toPx(), cap = StrokeCap.Round, pathEffect = dotted(density.density))
                } else {
                    Stroke(2.5.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
                }
                drawPath(p, line.color, style = stroke)
            }
            drawCircle(shown.first().color, radius = dot, center = Offset(right, y(main.last())))

            // Time labels: first left-aligned, last right-aligned, middle centred, so none is clipped at the edges.
            ticks.forEach { t ->
                val l = measurer.measure(t.label, labelStyle)
                val cx = x(t.index, main.size)
                val lx = when (t.index) {
                    0 -> left
                    main.size - 1 -> size.width - l.size.width
                    else -> cx - l.size.width / 2f
                }.coerceIn(0f, (size.width - l.size.width).coerceAtLeast(0f))
                drawText(l, topLeft = Offset(lx, bottom + 4.dp.toPx()))
            }
        }
        val legend = shown.filter { it.label != null }
        if (legend.size > 1) {
            Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                legend.forEach { LegendItem(it.label.orEmpty(), it.color, it.dotted, labelStyle) }
            }
        }
    }
}

/**
 * Throughput chart: download (solid primary with a soft fill) and upload (dotted secondary/gold, no fill) in Mbps, with a
 * legend and a TalkBack summary of the current values. [downBps] and [upBps] are bits per second, as the server sends them.
 */
@Composable
fun ThroughputChart(
    downBps: List<Long>,
    upBps: List<Long>,
    modifier: Modifier = Modifier,
    times: List<Instant?> = emptyList(),
    stepS: Int? = null,
    plotHeight: Dp = 72.dp,
) {
    if (downBps.size < 2) return
    val down = downBps.map(::bpsToMbps)
    val up = upBps.map(::bpsToMbps).takeIf { it.size >= 2 }.orEmpty()
    val s = MaterialTheme.colorScheme
    val summary = buildString {
        append("Throughput chart. Download now ${formatMbps(down.last())} Mbps")
        if (up.isNotEmpty()) append(", upload now ${formatMbps(up.last())} Mbps")
        append(", peak ${formatMbps((down + up).max())} Mbps.")
    }
    AxisLineChart(
        lines = listOfNotNull(
            ChartLine(down, s.primary, label = "Download", fill = true),
            up.takeIf { it.isNotEmpty() }?.let { ChartLine(it, s.secondary, label = "Upload", dotted = true) },
        ),
        unit = "Mbps",
        summary = summary,
        modifier = modifier,
        times = times,
        stepS = stepS,
        plotHeight = plotHeight,
    )
}

@Composable
private fun LegendItem(label: String, color: Color, dottedLine: Boolean, style: TextStyle) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        val d = LocalDensity.current.density
        Canvas(Modifier.size(width = 18.dp, height = 8.dp)) {
            val yy = size.height / 2f
            drawLine(
                color,
                Offset(1.dp.toPx(), yy),
                Offset(size.width - 1.dp.toPx(), yy),
                strokeWidth = if (dottedLine) 2.dp.toPx() else 2.5.dp.toPx(),
                cap = StrokeCap.Round,
                pathEffect = if (dottedLine) dotted(d) else null,
            )
        }
        Text(label, style = style)
    }
}

/** Latency chart in ms (solid primary line with a soft fill) over the points' own timestamps. */
@Composable
fun LatencyChart(points: List<LatencyPoint>, modifier: Modifier = Modifier, plotHeight: Dp = 64.dp) {
    if (points.size < 2) return
    val ms = points.map { it.ms }
    AxisLineChart(
        lines = listOf(ChartLine(ms, MaterialTheme.colorScheme.primary, fill = true)),
        unit = "ms",
        summary = "Latency chart. Now ${String.format(java.util.Locale.US, "%.0f", ms.last())} ms, peak ${String.format(java.util.Locale.US, "%.0f", ms.max())} ms.",
        modifier = modifier,
        times = points.map { it.t },
        plotHeight = plotHeight,
    )
}

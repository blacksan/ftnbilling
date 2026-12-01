package ke.co.ftw.ftnadmin.ui.common

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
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

/** Dotted stroke of the upload series (round 1 dp dashes, 5 dp apart): solid vs dotted tells the series apart without colour. */
private fun dotted(density: Float) = PathEffect.dashPathEffect(floatArrayOf(1f * density, 5f * density))

/**
 * Throughput chart with labelled axes: Y in Mbps from 0 to a nice maximum with 3-4 gridlines, X in clock time (or relative
 * time when the samples have no timestamps). Download is the solid primary line with a soft fill; upload is a dotted
 * secondary (gold) line without fill. A legend names both series. TalkBack reads one summary of the current values.
 *
 * [downBps] and [upBps] are in bits per second, as the server sends them. [times] are the samples' timestamps when known
 * (same length as [downBps]); otherwise [stepS] gives relative labels ("-10m", "now").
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
    val axis = speedAxis((down + up).maxOrNull() ?: 0.0)
    val ticks = remember(downBps.size, times, stepS) { seriesTicks(down.size, times, stepS, ZoneId.systemDefault()) }

    val s = MaterialTheme.colorScheme
    val downColor = s.primary
    val upColor = s.secondary
    val grid = s.onSurface.copy(alpha = 0.08f)
    val labelStyle: TextStyle = MaterialTheme.typography.labelSmall.copy(color = s.onSurfaceVariant, letterSpacing = MaterialTheme.typography.bodySmall.letterSpacing)
    val measurer = rememberTextMeasurer()
    val density = LocalDensity.current
    val lineH = with(density) { labelStyle.lineHeight.toDp() }

    val summary = buildString {
        append("Throughput chart. Download now ${formatMbps(down.last())} Mbps")
        if (up.isNotEmpty()) append(", upload now ${formatMbps(up.last())} Mbps")
        append(", peak ${formatMbps((down + up).max())} Mbps")
        if (ticks.size >= 2) append(", from ${ticks.first().label} to ${ticks.last().label}")
        append(".")
    }

    Column(modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = summary }) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text("Mbps", style = labelStyle, modifier = Modifier.weight(1f))
            LegendItem("Download", downColor, dottedLine = false, style = labelStyle)
            if (up.isNotEmpty()) LegendItem("Upload", upColor, dottedLine = true, style = labelStyle)
        }
        // Room above the plot for half a label (the top tick is centred on its gridline) and below for the time labels.
        Canvas(Modifier.fillMaxWidth().height(plotHeight + lineH + lineH / 2 + 4.dp)) {
            val tickLayouts = axis.ticks.map { measurer.measure(formatTick(it), labelStyle) }
            val gutter = (tickLayouts.maxOf { it.size.width }).toFloat() + 6.dp.toPx()
            val top = lineH.toPx() / 2f
            val plotH = plotHeight.toPx()
            val bottom = top + plotH
            val dot = 4.dp.toPx()
            val left = gutter
            val right = size.width - dot
            val w = right - left
            fun y(v: Double) = bottom - (v / axis.max).toFloat() * plotH
            fun x(i: Int, n: Int) = left + w * i / (n - 1)

            axis.ticks.forEachIndexed { i, t ->
                val yy = y(t)
                drawLine(grid, Offset(left, yy), Offset(size.width, yy), strokeWidth = 1.dp.toPx())
                val l = tickLayouts[i]
                drawText(l, topLeft = Offset(gutter - 6.dp.toPx() - l.size.width, yy - l.size.height / 2f))
            }

            fun curve(v: List<Double>): Path = Path().apply {
                moveTo(x(0, v.size), y(v[0]))
                for (i in 1 until v.size) {
                    val mx = (x(i - 1, v.size) + x(i, v.size)) / 2f
                    cubicTo(mx, y(v[i - 1]), mx, y(v[i]), x(i, v.size), y(v[i]))
                }
            }
            val downPath = curve(down)
            val area = Path().apply {
                addPath(downPath)
                lineTo(right, bottom)
                lineTo(left, bottom)
                close()
            }
            drawPath(area, downColor.copy(alpha = 0.13f))
            drawPath(downPath, downColor, style = Stroke(2.5.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
            if (up.isNotEmpty()) {
                drawPath(curve(up), upColor, style = Stroke(2.dp.toPx(), cap = StrokeCap.Round, pathEffect = dotted(density.density)))
            }
            drawCircle(downColor, radius = dot, center = Offset(right, y(down.last())))

            // Time labels: first left-aligned, last right-aligned, middle centred, so none is clipped at the edges.
            ticks.forEach { t ->
                val l = measurer.measure(t.label, labelStyle)
                val cx = x(t.index, down.size)
                val lx = when (t.index) {
                    0 -> left
                    down.size - 1 -> size.width - l.size.width
                    else -> cx - l.size.width / 2f
                }.coerceIn(0f, (size.width - l.size.width).coerceAtLeast(0f))
                drawText(l, topLeft = Offset(lx, bottom + 4.dp.toPx()))
            }
        }
    }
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

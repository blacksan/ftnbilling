package ke.co.ftw.ftnadmin.ui.designsystem.chart

import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.core.util.formatMbps
import ke.co.ftw.ftnadmin.ui.designsystem.component.color
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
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
 *
 * With a timestamp for every point, points sit at their time (not evenly by index), and with [gapS] the line breaks where
 * two neighbours are more than 1.5 x [gapS] seconds apart, so missing samples show as a gap.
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
    gapS: Long? = null,
    timePattern: String = CLOCK_PATTERN,
    /** Zone of the time labels: [SERVER_ZONE] for server buckets, the device zone for live series. */
    zone: ZoneId = ZoneId.systemDefault(),
    /** With timestamps, where the time axis ends: stepped lines carry their last value to here (the last bucket's end). */
    endAt: Instant? = null,
) {
    val main = lines.firstOrNull()?.values.orEmpty()
    val at: List<Instant>? = times.takeIf { it.size == main.size && it.all { t -> t != null } }?.map { it!! }
    // Index ranges drawn as one stroke: split where the time step is larger than 1.5 buckets.
    val segments: List<IntRange> = run {
        if (at == null || gapS == null) return@run listOf(main.indices)
        val out = ArrayList<IntRange>()
        var start = 0
        for (i in 1 until at.size) {
            if (at[i].epochSecond - at[i - 1].epochSecond > gapS * 3 / 2) {
                out += start until i
                start = i
            }
        }
        out += start until at.size
        out
    }
    if (main.size < 2) return
    val shown = lines.filter { it.values.size >= 2 }
    val axis = if (fixedMax != null) SpeedAxis(fixedMax, niceStep(fixedMax / 2.0)) else speedAxis(shown.flatMap { it.values }.maxOrNull() ?: 0.0)
    val ticks = remember(main.size, times, stepS, timePattern, zone) { seriesTicks(main.size, times, stepS, zone, timePattern) }
    val endS = at?.let { a -> endAt?.epochSecond?.takeIf { it > a.last().epochSecond } }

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
            val span = at?.let { ((endS ?: it.last().epochSecond) - it.first().epochSecond).toFloat() }?.takeIf { it > 0f }
            fun x(i: Int, n: Int): Float =
                if (at != null && span != null) left + w * ((at[i].epochSecond - at.first().epochSecond) / span) else left + w * i / (n - 1)

            axis.ticks.forEachIndexed { i, t ->
                val yy = y(t)
                drawLine(grid, Offset(left, yy), Offset(size.width, yy), strokeWidth = 1.dp.toPx())
                val l = tickLayouts[i]
                drawText(l, topLeft = Offset(gutter - 6.dp.toPx() - l.size.width, yy - l.size.height / 2f))
            }

            // A stepped line holds each value to the next point; the last one is held to the axis end ([endAt]).
            fun extends(line: ChartLine, seg: IntRange) = line.stepped && endS != null && seg.last == line.values.lastIndex
            fun segEndX(line: ChartLine, seg: IntRange) = if (extends(line, seg)) right else x(seg.last, line.values.size)

            fun path(line: ChartLine, seg: IntRange): Path = Path().apply {
                val v = line.values
                moveTo(x(seg.first, v.size), y(v[seg.first]))
                for (i in (seg.first + 1)..seg.last) {
                    if (line.stepped) {
                        lineTo(x(i, v.size), y(v[i - 1]))
                        lineTo(x(i, v.size), y(v[i]))
                    } else {
                        val mx = (x(i - 1, v.size) + x(i, v.size)) / 2f
                        cubicTo(mx, y(v[i - 1]), mx, y(v[i]), x(i, v.size), y(v[i]))
                    }
                }
                if (extends(line, seg)) lineTo(right, y(v[seg.last]))
            }
            shown.forEach { line ->
                val stroke = if (line.dotted) {
                    Stroke(2.dp.toPx(), cap = StrokeCap.Round, pathEffect = dotted(density.density))
                } else {
                    Stroke(2.5.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
                }
                // Segments apply to lines sharing the main line's points (same length); others draw whole.
                val segs = if (line.values.size == main.size) segments else listOf(line.values.indices)
                segs.filter { !it.isEmpty() }.forEach { seg ->
                    val p = path(line, seg)
                    val drawn = seg.last > seg.first || extends(line, seg)
                    if (line.fill && !line.dotted && drawn) {
                        val area = Path().apply {
                            addPath(p)
                            lineTo(segEndX(line, seg), bottom)
                            lineTo(x(seg.first, line.values.size), bottom)
                            close()
                        }
                        drawPath(area, line.color.copy(alpha = 0.13f))
                    }
                    if (drawn) drawPath(p, line.color, style = stroke) else drawCircle(line.color, 1.5.dp.toPx(), Offset(x(seg.first, line.values.size), y(line.values[seg.first])))
                }
            }
            drawCircle(shown.first().color, radius = dot, center = Offset(segEndX(shown.first(), main.indices), y(main.last())))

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
    gapS: Long? = null,
    zone: ZoneId = ZoneId.systemDefault(),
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
            ChartLine(down, s.primary, label = stringResource(R.string.ui_download), fill = true),
            up.takeIf { it.isNotEmpty() }?.let { ChartLine(it, s.secondary, label = stringResource(R.string.ui_upload), dotted = true) },
        ),
        unit = "Mbps",
        summary = summary,
        modifier = modifier,
        times = times,
        stepS = stepS,
        plotHeight = plotHeight,
        gapS = gapS,
        zone = zone,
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
fun LatencyChart(
    times: List<Instant>,
    ms: List<Double>,
    modifier: Modifier = Modifier,
    plotHeight: Dp = 64.dp,
    gapS: Long? = null,
    zone: ZoneId = SERVER_ZONE,
) {
    if (ms.size < 2) return
    AxisLineChart(
        lines = listOf(ChartLine(ms, MaterialTheme.colorScheme.primary, fill = true)),
        unit = "ms",
        summary = "Latency chart. Now ${String.format(java.util.Locale.US, "%.0f", ms.last())} ms, peak ${String.format(java.util.Locale.US, "%.0f", ms.max())} ms.",
        modifier = modifier,
        times = times,
        plotHeight = plotHeight,
        gapS = gapS,
        zone = zone,
    )
}

/**
 * Uptime chart: percent of probes answered per bucket as a stepped line in the success colour with a soft fill, 0-100 %.
 * Buckets with no probe are left out of [times] and [pct] and show as gaps.
 */
@Composable
fun UptimeChart(
    times: List<Instant>,
    pct: List<Double>,
    bucketS: Long,
    modifier: Modifier = Modifier,
    overallPct: Double? = null,
    end: Instant? = null,
    plotHeight: Dp = 72.dp,
) {
    if (pct.isEmpty()) return
    val summary = buildString {
        append("Uptime chart, ${pct.size} points. ")
        overallPct?.let { append("Overall ${String.format(java.util.Locale.US, "%.1f", it)} percent. ") }
        append("Lowest ${String.format(java.util.Locale.US, "%.0f", pct.min())} percent.")
    }
    AxisLineChart(
        lines = listOf(ChartLine(pct, ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme.extended.success, fill = true, stepped = true)),
        unit = "%",
        summary = summary,
        modifier = modifier,
        times = times,
        plotHeight = plotHeight,
        fixedMax = 100.0,
        gapS = bucketS,
        timePattern = timePatternFor(bucketS),
        zone = SERVER_ZONE,
        endAt = end,
    )
}

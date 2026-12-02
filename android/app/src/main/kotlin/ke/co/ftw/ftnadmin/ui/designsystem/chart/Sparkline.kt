package ke.co.ftw.ftnadmin.ui.designsystem.chart

import ke.co.ftw.ftnadmin.ui.designsystem.component.color
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * Smooth line chart (mock-up `curve`): a 2.5 dp curve through the points with a faint area fill under it and a dot on the
 * last point. [second] adds a dotted comparison line (e.g. upload under download) on the same scale. [grid] draws three faint
 * guide lines. Draws nothing for fewer than two points.
 */
@Composable
fun Sparkline(
    values: List<Double>,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.primary,
    height: Dp = 48.dp,
    fill: Boolean = true,
    second: List<Double> = emptyList(),
    secondColor: Color = MaterialTheme.colorScheme.secondary,
    grid: Boolean = false,
) {
    val gridColor = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)
    Canvas(modifier.fillMaxWidth().height(height)) {
        if (values.size < 2) return@Canvas
        val all = if (second.size >= 2) values + second else values
        val max = all.max()
        // Throughput-style series start from zero, so a flat line sits low instead of in the middle.
        val min = minOf(0.0, all.min())
        val span = ((max - min) * 1.1).takeIf { it > 0 } ?: 1.0
        val top = 6.dp.toPx()
        val bottom = 4.dp.toPx()
        val dot = 4.dp.toPx()
        val usable = size.height - top - bottom
        val right = size.width - dot
        fun points(v: List<Double>): List<Offset> = v.mapIndexed { i, x ->
            Offset(right * i / (v.size - 1), top + usable - (((x - min) / span).toFloat() * usable))
        }
        if (grid) {
            listOf(0.25f, 0.5f, 0.75f).forEach { f ->
                drawLine(gridColor, Offset(0f, size.height * f), Offset(size.width, size.height * f), strokeWidth = 1.dp.toPx())
            }
        }
        val p = points(values)
        val line = smoothPath(p)
        if (fill) {
            val area = Path().apply {
                addPath(line)
                lineTo(p.last().x, size.height)
                lineTo(p.first().x, size.height)
                close()
            }
            drawPath(area, color.copy(alpha = 0.13f))
        }
        drawPath(line, color, style = Stroke(width = 2.5.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
        if (second.size >= 2) {
            val dash = PathEffect.dashPathEffect(floatArrayOf(1.dp.toPx(), 5.dp.toPx()))
            drawPath(smoothPath(points(second)), secondColor, style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round, pathEffect = dash))
        }
        drawEndDot(p.last(), color, dot)
    }
}

/** Cubic curve through the points with horizontal tangents at each point, as in the mock-up generator. */
private fun smoothPath(p: List<Offset>): Path = Path().apply {
    moveTo(p.first().x, p.first().y)
    for (i in 1 until p.size) {
        val a = p[i - 1]
        val b = p[i]
        val mx = (a.x + b.x) / 2f
        cubicTo(mx, a.y, mx, b.y, b.x, b.y)
    }
}

private fun DrawScope.drawEndDot(at: Offset, color: Color, radius: Float) {
    drawCircle(color, radius = radius, center = at)
}

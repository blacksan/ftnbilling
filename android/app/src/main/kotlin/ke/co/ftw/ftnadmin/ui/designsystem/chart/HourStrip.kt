package ke.co.ftw.ftnadmin.ui.designsystem.chart

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

/**
 * Uptime by hour: one cell per hour, oldest first. true = every probe answered (tall, success colour), false = a router
 * did not answer in that hour (shorter, error colour, so height tells them apart without colour), null = no probe yet
 * (a low neutral stub). Labels under the strip: [startLabel], [middleLabel], [endLabel]. TalkBack reads [summary].
 */
@Composable
fun HourStrip(
    hours: List<Boolean?>,
    summary: String,
    modifier: Modifier = Modifier,
    startLabel: String = "00:00",
    middleLabel: String = "",
    endLabel: String = "23:00",
) {
    if (hours.isEmpty()) return
    val good = AppTheme.extended.success
    val bad = MaterialTheme.colorScheme.error
    val none = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.12f)
    val shape = RoundedCornerShape(4.dp)
    val label = MaterialTheme.typography.labelSmall
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Column(modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = summary }) {
        Row(Modifier.fillMaxWidth().height(24.dp), horizontalArrangement = Arrangement.spacedBy(3.dp), verticalAlignment = Alignment.Bottom) {
            hours.forEach { up ->
                val (h, c) = when (up) {
                    true -> 24.dp to good
                    false -> 13.dp to bad
                    null -> 6.dp to none
                }
                Box(Modifier.weight(1f).height(h).background(c, shape))
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 5.dp), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(startLabel, style = label, color = muted)
            Text(middleLabel, style = label, color = muted)
            Text(endLabel, style = label, color = muted)
        }
    }
}

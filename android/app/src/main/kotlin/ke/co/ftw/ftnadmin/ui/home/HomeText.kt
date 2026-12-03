package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import java.util.Locale

/**
 * Whether the two tiles (houses, ending soon) go one under the other instead of side by side: on a phone (not [wide]) at a
 * large font size, where two tiles side by side would squeeze their figures.
 */
fun stackTiles(wide: Boolean, fontScale: Float): Boolean = !wide && fontScale >= LARGE_FONT_SCALE

/** "▲ 3,500" / "▼ 1,500" / "0": the change from [before] to [now], with the arrow saying which way. */
fun deltaText(now: Long, before: Long): String {
    val d = now - before
    return when {
        d > 0 -> String.format(Locale.US, "▲ %,d", d)
        d < 0 -> String.format(Locale.US, "▼ %,d", -d)
        else -> "0"
    }
}

/** The routers and latency figures of the Network card: routers up of the routers in scope, the share up today and the latency. */
data class NetworkSummary(val up: Int, val total: Int, val sharePct: Double?, val latencyMs: Double?)

/**
 * Today's availability history when the server has it (routers up now, the overall share up), otherwise the routers up now
 * and the share of them; the latency is the day's average, or the current reading when there is no average. Null when unknown.
 */
fun networkSummary(p: NetworkPerf): NetworkSummary {
    val h = p.uptime
    return NetworkSummary(
        up = h?.upNow ?: p.up,
        total = h?.total ?: p.visible,
        sharePct = h?.overallPct ?: p.takeIf { it.visible > 0 }?.upPercent,
        latencyMs = p.aggregate.averageLatencyMs ?: p.nowLatencyMs,
    )
}

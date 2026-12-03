package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.domain.Payment
import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import ke.co.ftw.ftnadmin.domain.network.ThroughputPoint
import java.time.Instant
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
data class NetworkSummary(val up: Int, val total: Int, val sharePct: Double?, val latencyMs: Double?, val peak: PeakDownload?)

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
        peak = peakDownload(p.aggregate.throughput),
    )
}

/** The busiest point of today's download: its speed in Mbps and when it happened. */
data class PeakDownload(val mbps: Double, val at: Instant)

/** The highest download of the day so far; null for an empty series or one that never moved (no "peak 0 Mbps"). */
fun peakDownload(points: List<ThroughputPoint>): PeakDownload? =
    points.maxByOrNull { it.downBps }?.takeIf { it.downBps > 0 }?.let { PeakDownload(bpsToMbps(it.downBps), it.t) }

/** Houses that are not online now (active minus online); null when that would be negative (the two figures disagree). */
fun offlineHouses(active: Int, online: Int): Int? = (active - online).takeIf { it >= 0 }

/** Today's payments that arrived but were not matched to a house: how many and their total in KES. */
data class Unmatched(val count: Int, val kes: Long)

fun unmatchedToday(today: List<Payment>): Unmatched =
    today.filter { it.isUnmatched }.let { u -> Unmatched(u.size, u.sumOf { it.amountKes }) }

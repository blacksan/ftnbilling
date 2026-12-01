package ke.co.ftw.ftnadmin.ui.common

import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.data.routers.Availability
import java.time.Instant

/**
 * Uptime history ready to draw: the buckets that were probed (an unprobed bucket, null from the server, is left out so the
 * chart shows a gap), with the headline figures of the answer.
 */
data class UptimeHistory(
    val period: String,
    val bucketS: Long,
    val times: List<Instant>,
    val pct: List<Double>,
    val overallPct: Double?,
    val upNow: Int,
    val total: Int,
)

/** The history in an availability answer, or null when there is none to draw (monitor off, or no bucket probed). */
fun Availability.toHistory(): UptimeHistory? {
    if (!monitor) return null
    val pts = t.indices.mapNotNull { i ->
        val at = parseInstant(t[i]) ?: return@mapNotNull null
        val v = pct.getOrNull(i) ?: return@mapNotNull null
        at to v.coerceIn(0.0, 100.0)
    }
    if (pts.isEmpty()) return null
    return UptimeHistory(period, bucketS.takeIf { it > 0 } ?: BUCKET_S, pts.map { it.first }, pts.map { it.second }, overallPct, upNow, total)
}

/** A server without the availability API (before docs/api/v10-availability.md) answers 404. */
fun Throwable.isMissingEndpoint(): Boolean = (this as? ApiError)?.status == 404

/** Router page uptime periods (the server's `period` values) and their chip labels. */
val UPTIME_PERIODS = listOf("today" to "Today", "7d" to "7 days", "30d" to "30 days")

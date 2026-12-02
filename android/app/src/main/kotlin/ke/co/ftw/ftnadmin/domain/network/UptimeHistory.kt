package ke.co.ftw.ftnadmin.domain.network

import ke.co.ftw.ftnadmin.ui.common.parseInstant
import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.core.network.ErrorCode
import ke.co.ftw.ftnadmin.data.routers.Availability
import java.time.Instant

/**
 * Uptime history ready to draw: the buckets that were probed (an unprobed bucket, null from the server, is left out so the
 * chart shows a gap), with the headline figures of the answer. [pct] may be empty: the monitor runs but nothing has been
 * probed yet ("No samples yet"). [end] is where the last step ends: the end of the last bucket, but not past the
 * window's `to` (now).
 */
data class UptimeHistory(
    val period: String,
    val bucketS: Long,
    val times: List<Instant>,
    val pct: List<Double>,
    val overallPct: Double?,
    val upNow: Int,
    val total: Int,
    val end: Instant? = null,
)

/** The history in an availability answer, or null when the server has none (fleet monitor off). */
fun Availability.toHistory(): UptimeHistory? {
    if (!monitor) return null
    val bucket = bucketS.takeIf { it > 0 } ?: BUCKET_S
    val pts = t.indices.mapNotNull { i ->
        val at = parseInstant(t[i]) ?: return@mapNotNull null
        val v = pct.getOrNull(i) ?: return@mapNotNull null
        at to v.coerceIn(0.0, 100.0)
    }
    val end = pts.lastOrNull()?.first?.plusSeconds(bucket)?.let { e -> parseInstant(to)?.takeIf { it < e } ?: e }
    return UptimeHistory(period, bucket, pts.map { it.first }, pts.map { it.second }, overallPct, upNow, total, end)
}

/**
 * True when the server has no availability API yet: a 404 that is not the API's own "no such router". A server from
 * before docs/api/v10-availability.md answers unknown calls with its catch-all ("No such call.", code not_found) or, behind
 * a proxy, a bare 404 without the JSON envelope; an unknown router is a not_found with another message, a real error.
 */
fun Throwable.isMissingEndpoint(): Boolean {
    val e = this as? ApiError ?: return false
    if (e.status != 404) return false
    return e.code != ErrorCode.NOT_FOUND || e.message == NO_SUCH_CALL
}

/** The server's catch-all message for an unknown `/api/v1/` call (internal/web/api.go). */
const val NO_SUCH_CALL = "No such call."

/** Router page uptime periods (the server's `period` values) and their chip labels. */
val UPTIME_PERIODS = listOf("today" to "Today", "7d" to "7 days", "30d" to "30 days")

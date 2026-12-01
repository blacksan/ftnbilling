package ke.co.ftw.ftnadmin.ui.common

import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.Site
import java.time.Instant
import java.util.Locale

/**
 * Pure helpers for the Home "Network performance" cards (JVM-tested in NetworkAggregateTest): per-router QoE series are
 * aligned on 5-minute buckets and summed (throughput) or averaged (latency); routers that are offline or whose request
 * failed are left out and counted for the "N/M routers in aggregate" note.
 */

/** The server's QoE resolution for the day view: 5-minute buckets. */
const val BUCKET_S = 300L

/** One router's QoE series as the server sends it; any value may be null (a bucket without a sample). */
data class RouterSeries(
    val times: List<Instant?>,
    val down: List<Long?>,
    val up: List<Long?>,
    val rtt: List<Double?>,
)

fun Qoe.toSeries(): RouterSeries = RouterSeries(series.t.map(::parseInstant), series.downBps, series.upBps, series.rttMs)

data class ThroughputPoint(val t: Instant, val downBps: Long, val upBps: Long)

data class LatencyPoint(val t: Instant, val ms: Double)

/** Aggregated series in time order. */
data class NetworkAggregate(val throughput: List<ThroughputPoint>, val latency: List<LatencyPoint>) {
    val times: List<Instant> get() = throughput.map { it.t }
    val latencyTimes: List<Instant> get() = latency.map { it.t }
}

/** Start of the [stepS]-second bucket that holds [t]. */
fun bucketStart(t: Instant, stepS: Long = BUCKET_S): Instant = Instant.ofEpochSecond(Math.floorDiv(t.epochSecond, stepS) * stepS)

/**
 * Aligns the routers' samples on [stepS] buckets. Throughput: the sum of the routers that have a download sample in the
 * bucket (their upload added alongside); a bucket where no router has one is left out rather than drawn as zero.
 * Latency: the mean of the routers that have a round-trip sample in the bucket.
 */
fun aggregate(series: List<RouterSeries>, stepS: Long = BUCKET_S): NetworkAggregate {
    val down = sortedMapOf<Instant, Long>()
    val up = HashMap<Instant, Long>()
    val rttSum = sortedMapOf<Instant, Double>()
    val rttN = HashMap<Instant, Int>()
    for (s in series) {
        s.times.forEachIndexed { i, t ->
            if (t == null) return@forEachIndexed
            val b = bucketStart(t, stepS)
            s.down.getOrNull(i)?.let { d ->
                down[b] = (down[b] ?: 0L) + d
                up[b] = (up[b] ?: 0L) + (s.up.getOrNull(i) ?: 0L)
            }
            s.rtt.getOrNull(i)?.let { r ->
                rttSum[b] = (rttSum[b] ?: 0.0) + r
                rttN[b] = (rttN[b] ?: 0) + 1
            }
        }
    }
    return NetworkAggregate(
        throughput = down.map { (t, d) -> ThroughputPoint(t, d, up[t] ?: 0L) },
        latency = rttSum.map { (t, sum) -> LatencyPoint(t, sum / (rttN[t] ?: 1)) },
    )
}

/** The routers the aggregate asks for: online ones only, so an unreachable router is never polled and never times out. */
fun reachableRouters(scope: List<Site>): List<Site> = scope.filter { it.online }

/** Percent of [total] routers that are [up]; 0 when there are none. */
fun percentUp(up: Int, total: Int): Double = if (total <= 0) 0.0 else up * 100.0 / total

/** How many routers fed an aggregate out of how many the user can see. */
data class Inclusion(val included: Int, val visible: Int) {
    /** "3/4 routers in aggregate" when some are left out; null when every router contributes (or there are none). */
    val note: String? get() = if (visible == 0 || included >= visible) null else "$included/$visible routers in aggregate"

    /** What TalkBack reads for the note. */
    val description: String get() = "Warning: $included of $visible routers included"

    /** No router could be asked or answered: the cards show "No routers reachable" instead of a chart. */
    val none: Boolean get() = visible > 0 && included == 0
}

/** Collapsed Revenue header: "KES 4,500 today"; empty before the numbers load. */
fun revenueSummary(todayKes: Long?): String = todayKes?.let { "${formatKes(it)} today" }.orEmpty()

/** Collapsed Network performance header: "105 Mbps · 18 ms", with whichever part is known. */
fun networkSummary(downBps: Long?, latencyMs: Double?): String = listOfNotNull(
    downBps?.let { "${formatMbps(bpsToMbps(it))} Mbps" },
    latencyMs?.let { "${String.format(Locale.US, "%.0f", it)} ms" },
).joinToString(" · ")

/** The routers Home covers: every router the user can see, or only the one picked in the top-bar switcher. */
fun homeScope(all: List<Site>, selection: String?): List<Site> = if (selection == null) all else all.filter { it.key == selection }

/** Everything the three Network performance cards show. */
data class NetworkPerf(
    /** Routers in scope, and how many are up now (offline routers count as down: the point of the uptime card). */
    val visible: Int,
    val up: Int,
    /** Routers whose QoE answered, out of [visible]. */
    val inclusion: Inclusion,
    val aggregate: NetworkAggregate,
    /** Current download/upload: the sum of the contributing routers' WAN now; null when none contributed. */
    val nowDownBps: Long?,
    val nowUpBps: Long?,
    /** Latest aggregated latency sample, else the mean of the routers' period averages; null without ping data. */
    val nowLatencyMs: Double?,
) {
    val upPercent: Double get() = percentUp(up, visible)
}

/**
 * Builds [NetworkPerf] from the routers in [scope] and the QoE [answers] keyed by router key. A router missing from
 * [answers] (offline, so not asked, or its request failed this refresh) is left out of the throughput and latency
 * aggregate and lowers the inclusion count; the uptime numbers still count every router in scope.
 */
fun networkPerf(scope: List<Site>, answers: Map<String, Qoe>): NetworkPerf {
    val qs = scope.mapNotNull { answers[it.key] }
    val agg = aggregate(qs.map { it.toSeries() })
    val periodLatency = qs.mapNotNull { it.latencyMs }.takeIf { it.isNotEmpty() }?.average()
    return NetworkPerf(
        visible = scope.size,
        up = scope.count { it.online },
        inclusion = Inclusion(qs.size, scope.size),
        aggregate = agg,
        nowDownBps = if (qs.isEmpty()) null else qs.sumOf { it.wan.downBps },
        nowUpBps = if (qs.isEmpty()) null else qs.sumOf { it.wan.upBps },
        nowLatencyMs = agg.latency.lastOrNull()?.ms ?: periodLatency,
    )
}

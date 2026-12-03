package ke.co.ftw.ftnadmin.domain.network

import ke.co.ftw.ftnadmin.core.util.parseInstant
import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.core.util.formatMbps
import ke.co.ftw.ftnadmin.data.routers.NetworkSeries
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.Site
import java.time.Instant
import java.util.Locale

/**
 * Pure helpers for the Home "Network performance" cards (JVM-tested in NetworkAggregateTest): each router's QoE series for
 * today (the server's `period=24h`, which is the day so far since midnight EAT) is aligned on 5-minute buckets and summed
 * (throughput) or averaged (latency); routers that are offline, whose request failed or that sent no data are left out and
 * counted for the "N/M routers in aggregate" note.
 */

/** The server's QoE resolution for today (since midnight EAT): 5-minute buckets. */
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

    /** Mean latency over the buckets so far; null when there is no ping sample. */
    val averageLatencyMs: Double? get() = latency.takeIf { it.isNotEmpty() }?.map { it.ms }?.average()
}

/** Start of the [stepS]-second bucket that holds [t]. */
fun bucketStart(t: Instant, stepS: Long = BUCKET_S): Instant = Instant.ofEpochSecond(Math.floorDiv(t.epochSecond, stepS) * stepS)

/**
 * Aligns the routers' samples on [stepS] buckets, leaving out the bucket still being filled (it ends after [now]).
 * Throughput: the sum of the routers that have download data, only in buckets where every one of them has a sample (a
 * bucket where one is missing is skipped, so the chart shows a gap rather than a dip). Latency: the mean of the routers
 * that have ping data, under the same every-router rule.
 */
fun aggregate(series: List<RouterSeries>, now: Instant? = null, stepS: Long = BUCKET_S): NetworkAggregate {
    fun finished(b: Instant) = now == null || b.epochSecond + stepS <= now.epochSecond
    val downs = ArrayList<Map<Instant, Pair<Long, Long>>>()
    val rtts = ArrayList<Map<Instant, Double>>()
    for (s in series) {
        val d = HashMap<Instant, Pair<Long, Long>>()
        val r = HashMap<Instant, Double>()
        s.times.forEachIndexed { i, t ->
            if (t == null) return@forEachIndexed
            val b = bucketStart(t, stepS)
            if (!finished(b)) return@forEachIndexed
            s.down.getOrNull(i)?.let { v -> d[b] = v to (s.up.getOrNull(i) ?: 0L) }
            s.rtt.getOrNull(i)?.let { v -> r[b] = v }
        }
        if (d.isNotEmpty()) downs += d
        if (r.isNotEmpty()) rtts += r
    }
    val tBuckets = downs.map { it.keys }.reduceOrNull { acc, k -> acc intersect k }.orEmpty().sorted()
    val lBuckets = rtts.map { it.keys }.reduceOrNull { acc, k -> acc intersect k }.orEmpty().sorted()
    return NetworkAggregate(
        throughput = tBuckets.map { b -> ThroughputPoint(b, downs.sumOf { it.getValue(b).first }, downs.sumOf { it.getValue(b).second }) },
        latency = lBuckets.map { b -> LatencyPoint(b, rtts.sumOf { it.getValue(b) } / rtts.size) },
    )
}

/** True when a router's QoE answer carries anything: a sample in its series, or a current WAN reading. */
fun Qoe.hasData(): Boolean =
    series.downBps.any { it != null } || series.rttMs.any { it != null } || wan.downBps != null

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
    /** Current latency (the server's `now`); null, shown as "-", when there is no current reading. */
    val nowLatencyMs: Double?,
    /** Share of routers up through today, from `GET /availability`; null when the server has none (or no such API yet). */
    val uptime: UptimeHistory? = null,
) {
    val upPercent: Double get() = percentUp(up, visible)
}

/**
 * Builds [NetworkPerf] from the routers in [scope] and the QoE [answers] keyed by router key. A router missing from
 * [answers] (offline, so not asked, or its request failed this refresh) or whose answer has no data at all is left out of
 * the throughput and latency aggregate and lowers the inclusion count; the uptime numbers still count every router in
 * scope. [now] drops the bucket still being filled.
 */
fun networkPerf(scope: List<Site>, answers: Map<String, Qoe>, now: Instant? = null): NetworkPerf {
    val qs = scope.mapNotNull { answers[it.key] }.filter { it.hasData() }
    val agg = aggregate(qs.map { it.toSeries() }, now)
    val downs = qs.mapNotNull { it.wan.downBps }
    val ups = qs.mapNotNull { it.wan.upBps }
    return NetworkPerf(
        visible = scope.size,
        up = scope.count { it.online },
        inclusion = Inclusion(qs.size, scope.size),
        aggregate = agg,
        // Only routers with a current reading add to "now"; none means no figure rather than a made-up 0.
        nowDownBps = downs.takeIf { it.isNotEmpty() }?.sum(),
        nowUpBps = ups.takeIf { it.isNotEmpty() }?.sum(),
        // QoE has no current latency reading: "-" rather than an older bucket or the period average (as with the series).
        nowLatencyMs = null,
    )
}

/**
 * [NetworkPerf] from the server's network series (`GET /network/series`): the throughput and latency curves are the
 * server's per-bucket sums and averages, a null bucket is left out so the chart shows a gap, and the inclusion note is
 * the server's routers included out of routers total. A throughput bucket still filling at the server's `to` is left
 * out (latency is an average, so its bucket stays). Up and visible still count the routers in [scope]. "Now" is only the
 * server's current reading: null (shown as "-") when there is none, never an older bucket.
 */
fun networkPerf(scope: List<Site>, series: NetworkSeries): NetworkPerf {
    val times = series.t.map(::parseInstant)
    val bucket = series.bucketS.takeIf { it > 0 } ?: BUCKET_S
    // The server's `to` (now on the server, not the phone clock): a bucket that ends after it is still filling. Its
    // rate is bytes so far over the whole bucket length, so it would draw a false dip; the throughput curve leaves it out.
    val end = parseInstant(series.to)
    val throughput = times.indices.mapNotNull { i ->
        val at = times[i] ?: return@mapNotNull null
        if (end != null && at.plusSeconds(bucket) > end) return@mapNotNull null
        val down = series.downBps.getOrNull(i) ?: return@mapNotNull null
        ThroughputPoint(at, down, series.upBps.getOrNull(i) ?: 0L)
    }
    val latency = times.indices.mapNotNull { i ->
        val at = times[i] ?: return@mapNotNull null
        val ms = series.latencyMs.getOrNull(i) ?: return@mapNotNull null
        LatencyPoint(at, ms)
    }
    return NetworkPerf(
        visible = scope.size,
        up = scope.count { it.online },
        inclusion = Inclusion(series.routersIncluded, series.routersTotal),
        aggregate = NetworkAggregate(throughput, latency),
        nowDownBps = series.now.downBps,
        nowUpBps = series.now.upBps,
        nowLatencyMs = series.now.latencyMs,
    )
}

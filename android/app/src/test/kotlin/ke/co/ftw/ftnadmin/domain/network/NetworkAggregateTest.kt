package ke.co.ftw.ftnadmin.domain.network

import ke.co.ftw.ftnadmin.data.routers.NetworkSeries
import ke.co.ftw.ftnadmin.data.routers.NetworkSeriesNow
import ke.co.ftw.ftnadmin.data.routers.RouterSystem
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.QoeSeries
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.SiteAccounts
import ke.co.ftw.ftnadmin.domain.WanStats
import ke.co.ftw.ftnadmin.domain.network.Inclusion
import ke.co.ftw.ftnadmin.domain.network.RouterSeries
import ke.co.ftw.ftnadmin.domain.network.aggregate
import ke.co.ftw.ftnadmin.domain.network.bucketStart
import ke.co.ftw.ftnadmin.domain.network.homeScope
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import ke.co.ftw.ftnadmin.ui.home.networkSummary
import ke.co.ftw.ftnadmin.domain.network.percentUp
import ke.co.ftw.ftnadmin.domain.network.reachableRouters
import ke.co.ftw.ftnadmin.ui.home.revenueSummary
import ke.co.ftw.ftnadmin.ui.customers.CUSTOMER_FILTERS
import ke.co.ftw.ftnadmin.ui.network.routerFootLine
import ke.co.ftw.ftnadmin.ui.network.routerModelLine
import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Home "Network performance" aggregation, the N/M inclusion note, the collapsed summaries and the Customers filter list. */
class NetworkAggregateTest {
    private val t0 = Instant.parse("2026-12-02T15:00:00Z")
    private fun at(min: Long) = t0.plusSeconds(min * 60)

    private fun qoe(times: List<Instant>, down: List<Long?>, up: List<Long?>, rtt: List<Double?>, nowDown: Long? = null, nowUp: Long? = null, lat: Double? = null) =
        Qoe(latencyMs = lat, wan = WanStats(downBps = nowDown, upBps = nowUp), series = QoeSeries(times.map { it.toString() }, down, up, rtt))

    @Test fun bucketsAlignOnFiveMinutes() {
        assertEquals(at(0), bucketStart(at(0)))
        assertEquals(at(0), bucketStart(at(4).plusSeconds(59)))
        assertEquals(at(5), bucketStart(at(5)))
    }

    @Test fun throughputIsSummedAndLatencyAveragedOnlyWhereEveryRouterHasASample() {
        val a = RouterSeries(listOf(at(0), at(5), at(10)), listOf(10, 20, 30), listOf(1, 2, 3), listOf(10.0, 20.0, null))
        // Router b samples a minute later in each bucket (the same buckets) and misses the 5-minute download sample.
        val b = RouterSeries(listOf(at(1), at(6), at(11)), listOf(100, null, 300), listOf(10, null, 30), listOf(30.0, 40.0, 50.0))
        val agg = aggregate(listOf(a, b))
        // Bucket 5 is skipped (b has no download there), not drawn as a dip to a's 20.
        assertEquals(listOf(at(0), at(10)), agg.times)
        assertEquals(listOf(110L, 330L), agg.throughput.map { it.downBps })
        assertEquals(listOf(11L, 33L), agg.throughput.map { it.upBps })
        // Latency: bucket 10 is skipped (a has no ping there).
        assertEquals(listOf(at(0), at(5)), agg.latencyTimes)
        assertEquals(listOf(20.0, 30.0), agg.latency.map { it.ms })
    }

    @Test fun theBucketStillBeingFilledIsLeftOut() {
        val a = RouterSeries(listOf(at(0), at(5), at(10)), listOf(10, 20, 30), listOf(1, 2, 3), listOf(1.0, 2.0, 3.0))
        // At 15:12 the 15:10 bucket runs to 15:15: unfinished.
        val agg = aggregate(listOf(a), now = at(12))
        assertEquals(listOf(at(0), at(5)), agg.times)
        assertEquals(listOf(at(0), at(5)), agg.latencyTimes)
        // At 15:15 it is complete.
        assertEquals(3, aggregate(listOf(a), now = at(15)).throughput.size)
    }

    @Test fun aBucketWithoutAnyDownloadSampleIsLeftOutNotDrawnAsZero() {
        val a = RouterSeries(listOf(at(0), at(5), at(10)), listOf(10, null, 30), listOf(1, null, 3), listOf(null, null, null))
        val agg = aggregate(listOf(a))
        assertEquals(listOf(at(0), at(10)), agg.times)
        assertTrue(agg.latency.isEmpty())
        // Null timestamps are skipped too.
        assertTrue(aggregate(listOf(RouterSeries(listOf(null), listOf(5), listOf(1), listOf(1.0)))).throughput.isEmpty())
    }

    @Test fun inclusionNoteOnlyWhenRoutersAreLeftOut() {
        assertNull(Inclusion(4, 4).note)
        assertNull(Inclusion(0, 0).note)
        assertEquals("3/4 routers in aggregate", Inclusion(3, 4).note)
        assertEquals("Warning: 3 of 4 routers included", Inclusion(3, 4).description)
        assertTrue(Inclusion(0, 2).none)
        assertFalse(Inclusion(0, 0).none)
        assertFalse(Inclusion(1, 2).none)
    }

    @Test fun offlineRoutersAreNotAskedAndAFailedRouterDropsOutButStillCountsForUptime() {
        val sites = listOf(
            Site(id = "a", name = "A", online = true),
            Site(id = "b", name = "B", online = true),
            Site(id = "c", name = "C", online = false),
            Site(id = "d", name = "D", online = true),
            Site(id = "e", name = "E", online = true),
        )
        assertEquals(listOf("a", "b", "d", "e"), reachableRouters(sites).map { it.key })
        val times = listOf(at(0), at(5))
        // "b" was asked but its request failed: only a and d answered.
        val answers = mapOf(
            "a" to qoe(times, listOf(10_000_000, 20_000_000), listOf(1_000_000, 2_000_000), listOf(10.0, 20.0), nowDown = 20_000_000, nowUp = 2_000_000),
            "d" to qoe(times, listOf(5_000_000, 5_000_000), listOf(500_000, 500_000), listOf(30.0, 40.0), nowDown = 5_000_000, nowUp = 500_000),
            // "e" answered but has no samples and no WAN reading: it does not count as included.
            "e" to qoe(times, listOf(null, null), listOf(null, null), listOf(null, null)),
        )
        val p = networkPerf(sites, answers)
        assertEquals(Inclusion(2, 5), p.inclusion)
        assertEquals("2/5 routers in aggregate", p.inclusion.note)
        assertEquals(listOf(15_000_000L, 25_000_000L), p.aggregate.throughput.map { it.downBps })
        assertEquals(25_000_000L, p.nowDownBps)
        assertEquals(2_500_000L, p.nowUpBps)
        assertNull("QoE has no current latency reading", p.nowLatencyMs)
        assertEquals(30.0, p.aggregate.latency.last().ms, 1e-9) // the latest aggregated sample: (20 + 40) / 2
        // Uptime counts every router in scope, the offline one as down.
        assertEquals(5, p.visible)
        assertEquals(4, p.up)
        assertEquals(80.0, p.upPercent, 1e-9)
    }

    @Test fun noRouterReachableMeansNoAggregate() {
        val sites = listOf(Site(id = "a", online = false), Site(id = "b", online = false))
        val p = networkPerf(sites, emptyMap())
        assertTrue(p.inclusion.none)
        assertNull(p.nowDownBps)
        assertNull(p.nowLatencyMs)
        assertTrue(p.aggregate.throughput.isEmpty())
        assertEquals(0, p.up)
    }

    @Test fun latencyNowIsUnknownWithoutACurrentReading() {
        val p = networkPerf(listOf(Site(id = "a", online = true)), mapOf("a" to qoe(emptyList(), emptyList(), emptyList(), emptyList(), nowDown = 0, lat = 17.5)))
        assertNull("not the period average", p.nowLatencyMs)
        assertEquals("a real 0 reading counts as now", 0L, p.nowDownBps)
    }

    @Test fun routersWithoutACurrentWanReadingAreNotSummedAsZero() {
        val times = listOf(at(0), at(5))
        val sites = listOf(Site(id = "a", online = true), Site(id = "b", online = true))
        val p = networkPerf(
            sites,
            mapOf(
                "a" to qoe(times, listOf(1, 2), listOf(1, 1), listOf(null, null), nowDown = 7, nowUp = 3),
                "b" to qoe(times, listOf(1, 2), listOf(1, 1), listOf(null, null)),
            ),
        )
        assertEquals(Inclusion(2, 2), p.inclusion)
        assertEquals(7L, p.nowDownBps)
        assertEquals(3L, p.nowUpBps)
        assertNull(networkPerf(listOf(sites[1]), mapOf("b" to qoe(times, listOf(1, 2), listOf(1, 1), listOf(null, null)))).nowDownBps)
    }

    @Test fun scopeIsEveryRouterOrThePickedOne() {
        val sites = listOf(Site(id = "a"), Site(id = "b"))
        assertEquals(2, homeScope(sites, null).size)
        assertEquals(listOf("b"), homeScope(sites, "b").map { it.key })
        assertTrue(homeScope(sites, "gone").isEmpty())
    }

    @Test fun percentUpHandlesNoRouters() {
        assertEquals(0.0, percentUp(0, 0), 0.0)
        assertEquals(50.0, percentUp(1, 2), 1e-9)
    }

    @Test fun collapsedSummaries() {
        assertEquals("KES 4,500 today", revenueSummary(4_500))
        assertEquals("", revenueSummary(null))
        assertEquals("105 Mbps · 18 ms", networkSummary(105_000_000, 18.2))
        assertEquals("8.4 Mbps", networkSummary(8_400_000, null))
        assertEquals("18 ms", networkSummary(null, 18.0))
        assertEquals("", networkSummary(null, null))
    }

    @Test fun customerFiltersAreExactlyAllActiveExpiredNew() {
        assertEquals(listOf("All", "Active", "Expired", "New"), CUSTOMER_FILTERS.map { it.label })
        assertEquals(listOf(null, "active", "expired", "new"), CUSTOMER_FILTERS.map { it.state })
        assertTrue(CUSTOMER_FILTERS.none { it.state == "suspended" })
    }

    @Test fun routerCardLines() {
        assertEquals("RB5009 · RouterOS 7.16", routerModelLine(RouterSystem(board = "RB5009", version = "7.16")))
        assertEquals("hEX S", routerModelLine(RouterSystem(model = "hEX S")))
        assertEquals("", routerModelLine(RouterSystem()))
        val site = Site(id = "a", online = true, accounts = SiteAccounts(total = 22))
        assertEquals("22 houses", routerFootLine(site, null))
        val live = ke.co.ftw.ftnadmin.data.routers.RouterLive(system = RouterSystem(uptimeS = 2 * 86_400 + 3 * 3600))
        assertEquals("22 houses · up 2d 3h", routerFootLine(site, live))
        assertEquals("1 house", routerFootLine(Site(id = "b", online = false, accounts = SiteAccounts(total = 1)), live))
    }

    @Test fun theSeriesLeavesOutTheThroughputBucketStillFillingAtTheServersTo() {
        val series = NetworkSeries(
            period = "today", bucketS = 300, to = "2026-12-02T15:12:00Z",
            t = listOf("2026-12-02T15:00:00Z", "2026-12-02T15:05:00Z", "2026-12-02T15:10:00Z"),
            downBps = listOf(40_000_000, 50_000_000, 9_000_000),
            upBps = listOf(4_000_000, 5_000_000, 900_000),
            latencyMs = listOf(18.0, 19.0, 21.0),
            routersTotal = 2, routersIncluded = 2,
            now = NetworkSeriesNow(downBps = 55_000_000, upBps = 6_000_000, latencyMs = null),
        )
        val p = networkPerf(listOf(Site(id = "a", online = true), Site(id = "b", online = true)), series)
        // 15:10 + 300 s ends at 15:15, after the server's 15:12: still filling, so no false dip at the end.
        assertEquals(listOf(40_000_000L, 50_000_000L), p.aggregate.throughput.map { it.downBps })
        // Latency is an average, so the filling bucket stays.
        assertEquals(listOf(18.0, 19.0, 21.0), p.aggregate.latency.map { it.ms })
        // "Now" is the server's reading only: no current latency is "-", not the last bucket.
        assertEquals(55_000_000L, p.nowDownBps)
        assertNull(p.nowLatencyMs)
        assertNull(p.inclusion.note)
    }

    @Test fun aBucketEndingExactlyAtTheServersToIsComplete() {
        val series = NetworkSeries(
            bucketS = 300, to = "2026-12-02T15:10:00Z",
            t = listOf("2026-12-02T15:00:00Z", "2026-12-02T15:05:00Z"),
            downBps = listOf(1, 2), upBps = listOf(1, 1), latencyMs = listOf(null, null),
            routersTotal = 1, routersIncluded = 1,
        )
        assertEquals(2, networkPerf(listOf(Site(id = "a", online = true)), series).aggregate.throughput.size)
    }
}

package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.domain.Payment
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.network.ThroughputPoint
import java.time.Instant
import ke.co.ftw.ftnadmin.domain.network.UptimeHistory
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeTextTest {
    @Test fun tilesStackOnlyOnAPhoneAtALargeFont() {
        assertFalse(stackTiles(wide = false, fontScale = 1.0f))
        assertFalse(stackTiles(wide = false, fontScale = 1.15f))
        assertTrue(stackTiles(wide = false, fontScale = LARGE_FONT_SCALE))
        assertTrue(stackTiles(wide = false, fontScale = 2.0f))
        assertFalse(stackTiles(wide = true, fontScale = 2.0f))
    }

    @Test fun deltasSayWhichWay() {
        assertEquals("▲ 3,500", deltaText(61_500, 58_000))
        assertEquals("▼ 1,500", deltaText(4_500, 6_000))
        assertEquals("0", deltaText(10, 10))
    }

    private val sites = listOf(Site(id = "a", online = true), Site(id = "b", online = false))

    @Test fun theNetworkSummaryFallsBackToTheRoutersUpNowWithoutHistory() {
        val s = networkSummary(networkPerf(sites, emptyMap()))
        assertEquals(1, s.up)
        assertEquals(2, s.total)
        assertEquals(50.0, s.sharePct!!, 0.001)
        assertNull(s.latencyMs)
        assertNull("no series, no peak clause", s.peak)
    }

    @Test fun theNetworkSummaryPrefersTodaysAvailabilityHistory() {
        val history = UptimeHistory(period = "today", bucketS = 3600, times = emptyList(), pct = emptyList(), overallPct = 99.2, upNow = 2, total = 2)
        val s = networkSummary(networkPerf(sites, emptyMap()).copy(uptime = history, nowLatencyMs = 18.0))
        assertEquals(2, s.up)
        assertEquals(2, s.total)
        assertEquals(99.2, s.sharePct!!, 0.001)
        assertEquals(18.0, s.latencyMs!!, 0.001)
    }

    @Test fun noRoutersMeansNoShare() {
        val s = networkSummary(networkPerf(emptyList(), emptyMap()))
        assertEquals(0, s.total)
        assertNull(s.sharePct)
    }

    private fun point(t: String, down: Long) = ThroughputPoint(Instant.parse(t), down, 1_000_000)

    @Test fun thePeakIsTheHighestDownloadAndWhenItHappened() {
        val p = peakDownload(listOf(point("2026-12-03T06:00:00Z", 40_000_000), point("2026-12-03T11:00:00Z", 92_000_000), point("2026-12-03T12:00:00Z", 70_000_000)))!!
        assertEquals(92.0, p.mbps, 0.001)
        assertEquals(Instant.parse("2026-12-03T11:00:00Z"), p.at)
    }

    @Test fun noPeakForAnEmptyOrFlatSeries() {
        assertNull(peakDownload(emptyList()))
        assertNull(peakDownload(listOf(point("2026-12-03T06:00:00Z", 0), point("2026-12-03T06:05:00Z", 0))))
    }

    @Test fun offlineHousesAreActiveMinusOnlineAndNeverNegative() {
        assertEquals(2, offlineHouses(24, 22))
        assertEquals(0, offlineHouses(24, 24))
        assertNull(offlineHouses(20, 22))
    }

    @Test fun unmatchedPaymentsAreCountedWithTheirTotal() {
        val today = listOf(
            Payment(key = "a", amountKes = 1_500, status = "matched"),
            Payment(key = "b", amountKes = 500, status = "unmatched"),
            Payment(key = "c", amountKes = 250, status = "unmatched"),
        )
        assertEquals(Unmatched(2, 750), unmatchedToday(today))
        assertEquals(Unmatched(0, 0), unmatchedToday(today.take(1)))
        assertEquals(Unmatched(0, 0), unmatchedToday(emptyList()))
    }
}

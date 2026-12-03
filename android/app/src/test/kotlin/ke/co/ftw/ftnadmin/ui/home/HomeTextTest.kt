package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.domain.Site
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
}

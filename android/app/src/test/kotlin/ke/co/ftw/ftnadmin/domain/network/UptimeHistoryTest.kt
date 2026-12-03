package ke.co.ftw.ftnadmin.domain.network

import ke.co.ftw.ftnadmin.testing.MainDispatcherRule
import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.core.network.ApiJson
import ke.co.ftw.ftnadmin.core.network.ErrorCode
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.domain.network.NO_SUCH_CALL
import ke.co.ftw.ftnadmin.ui.designsystem.chart.clockTicks
import ke.co.ftw.ftnadmin.domain.network.isMissingEndpoint
import ke.co.ftw.ftnadmin.ui.designsystem.chart.timePatternFor
import ke.co.ftw.ftnadmin.domain.network.toHistory
import ke.co.ftw.ftnadmin.ui.routers.RouterUptimeViewModel
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/** GET /availability parsing, gaps, the 404 fallback and the router page's uptime view model. */
@OptIn(ExperimentalCoroutinesApi::class)
class UptimeHistoryTest {
    @get:Rule val main = MainDispatcherRule()

    private val fleet = """{"period":"7d","from":"2026-11-25T09:00:00Z","to":"2026-12-02T09:14:03Z","bucket_s":3600,"monitor":true,
        "t":["2026-11-25T09:00:00Z","2026-11-25T10:00:00Z","2026-11-25T11:00:00Z"],"pct":[100,99.17,null],"overall_pct":99.62,
        "up_now":2,"total":3,"routers":[{"id":"s_ab12","name":"Lavington Heights","status":"up","overall_pct":99.95},
        {"id":"s_ef56","name":"New block","status":"unknown","overall_pct":null}]}"""

    @Test fun parsesNullsAndTurnsThemIntoGaps() {
        val a = ApiJson.decodeFromString(Availability.serializer(), fleet)
        assertEquals(3600L, a.bucketS)
        assertEquals(listOf(100.0, 99.17, null), a.pct)
        assertNull(a.routers[1].overallPct)
        assertEquals(2, a.upNow)
        val h = a.toHistory()!!
        assertEquals(listOf(100.0, 99.17), h.pct)
        assertEquals(listOf(Instant.parse("2026-11-25T09:00:00Z"), Instant.parse("2026-11-25T10:00:00Z")), h.times)
        assertEquals(99.62, h.overallPct!!, 0.0)
    }

    @Test fun noHistoryWhenTheMonitorIsOffAndNoSamplesWhenNothingWasProbed() {
        assertNull(Availability(monitor = false, t = listOf("2026-12-02T00:00:00Z"), pct = listOf(100.0)).toHistory())
        // The monitor runs but nothing is probed yet: a history with no points ("No samples yet"), not "not available".
        assertTrue(Availability(monitor = true).toHistory()!!.pct.isEmpty())
        assertTrue(Availability(monitor = true, t = listOf("2026-12-02T00:00:00Z"), pct = listOf(null)).toHistory()!!.pct.isEmpty())
    }

    @Test fun theLastStepEndsAtTheBucketEndButNotPastNow() {
        val a = Availability(
            monitor = true, bucketS = 300, to = "2026-12-02T09:14:03Z",
            t = listOf("2026-12-02T09:05:00Z", "2026-12-02T09:10:00Z"), pct = listOf(100.0, 100.0),
        )
        assertEquals(Instant.parse("2026-12-02T09:14:03Z"), a.toHistory()!!.end)
        val done = a.copy(to = "2026-12-02T10:00:00Z")
        assertEquals(Instant.parse("2026-12-02T09:15:00Z"), done.toHistory()!!.end)
    }

    @Test fun onlyAMissingCallCountsAsAMissingEndpoint() {
        // An older server's catch-all for unknown /api/v1/ calls, and a bare 404 (no JSON envelope, e.g. from a proxy).
        assertTrue(ApiError(404, ErrorCode.NOT_FOUND, NO_SUCH_CALL).isMissingEndpoint())
        assertTrue(ApiError(404, ErrorCode.UNKNOWN, "The server answered with an error (HTTP 404).").isMissingEndpoint())
        // The API's own not_found (an unknown or removed router) is a real error.
        assertFalse(ApiError(404, ErrorCode.NOT_FOUND, "No such router.").isMissingEndpoint())
        assertFalse(ApiError(503, "router_unreachable", "x").isMissingEndpoint())
        assertFalse(IllegalStateException().isMissingEndpoint())
    }

    @Test fun labelsAre24HourForEveryPeriod() {
        assertEquals("HH:mm", timePatternFor(300))
        assertEquals("EEE HH:mm", timePatternFor(3_600))
        assertEquals("d MMM", timePatternFor(86_400))
        val t = listOf(Instant.parse("2026-11-30T19:00:00Z"), Instant.parse("2026-12-01T19:00:00Z"), Instant.parse("2026-12-02T19:00:00Z"))
        val nairobi = ZoneId.of("Africa/Nairobi")
        assertEquals(listOf("Mon 22:00", "Tue 22:00", "Wed 22:00"), clockTicks(t, nairobi, timePatternFor(3_600)).map { it.label })
        assertEquals(listOf("30 Nov", "1 Dec", "2 Dec"), clockTicks(t, nairobi, timePatternFor(86_400)).map { it.label })
    }

    @Test fun routerUptimeFallsBackOn404AndShowsGaps() = runTest(main.dispatcher) {
        var answer: () -> Availability = { throw ApiError(404, ErrorCode.NOT_FOUND, NO_SUCH_CALL) }
        val periods = mutableListOf<String>()
        val vm = main.track(RouterUptimeViewModel("r1") { _, p -> periods += p; answer() })
        runCurrent()
        assertEquals(Loadable.Ready(null), vm.state.value.history)

        answer = {
            Availability(
                period = "today", bucketS = 300, monitor = true,
                t = listOf("2026-12-02T06:00:00Z", "2026-12-02T06:05:00Z", "2026-12-02T06:10:00Z"),
                pct = listOf(100.0, null, 80.0), overallPct = 99.8, upNow = 1, total = 1,
            )
        }
        vm.setPeriod(Period.Week)
        runCurrent()
        val h = (vm.state.value.history as Loadable.Ready).value!!
        assertEquals(listOf(100.0, 80.0), h.pct)
        assertEquals(listOf("today", "7d"), periods)

        // Another failure keeps the chart; with nothing shown it says what failed (no endless spinner).
        answer = { throw ApiError(503, "db_unavailable", "down") }
        vm.refresh()
        runCurrent()
        assertTrue(vm.state.value.history is Loadable.Ready)
        vm.setPeriod(Period.Month)
        runCurrent()
        assertTrue(vm.state.value.history is Loadable.Failed)

        // A removed router (the API's own not_found) is an error too, not "no history".
        answer = { throw ApiError(404, ErrorCode.NOT_FOUND, "No such router.") }
        vm.setPeriod(Period.Today)
        runCurrent()
        assertTrue(vm.state.value.history is Loadable.Failed)
    }

    @Test fun hourStripMarksAnHourDownWhenAnyBucketMissedAProbe() {
        val zone = ZoneId.of("Africa/Nairobi")
        // 00:00 and 00:05 EAT up; 01:00 EAT one bucket at 50 %; 02:00 EAT not probed; 03:00 EAT up.
        val h = UptimeHistory(
            period = "today", bucketS = 300,
            times = listOf("2026-12-01T21:00:00Z", "2026-12-01T21:05:00Z", "2026-12-01T22:00:00Z", "2026-12-01T22:05:00Z", "2026-12-02T00:00:00Z")
                .map(Instant::parse),
            pct = listOf(100.0, 100.0, 100.0, 50.0, 100.0),
            overallPct = 90.0, upNow = 1, total = 2,
        )
        val strip = h.hourStrip(zone)
        assertEquals(24, strip.size)
        assertEquals(HourState.Up, strip[0])
        assertEquals(HourState.Down, strip[1])
        assertEquals(HourState.NoData, strip[2])
        assertEquals(HourState.Up, strip[3])
        assertTrue(strip.drop(4).all { it == HourState.NoData })
    }
}

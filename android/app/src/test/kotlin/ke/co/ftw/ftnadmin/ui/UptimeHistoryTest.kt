package ke.co.ftw.ftnadmin.ui

import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.core.network.ApiJson
import ke.co.ftw.ftnadmin.core.network.ErrorCode
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.ui.common.Loadable
import ke.co.ftw.ftnadmin.ui.common.clockTicks
import ke.co.ftw.ftnadmin.ui.common.isMissingEndpoint
import ke.co.ftw.ftnadmin.ui.common.timePatternFor
import ke.co.ftw.ftnadmin.ui.common.toHistory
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

    @Test fun noHistoryWhenTheMonitorIsOffOrNothingWasProbed() {
        assertNull(Availability(monitor = false, t = listOf("2026-12-02T00:00:00Z"), pct = listOf(100.0)).toHistory())
        assertNull(Availability(monitor = true).toHistory())
        assertNull(Availability(monitor = true, t = listOf("2026-12-02T00:00:00Z"), pct = listOf(null)).toHistory())
    }

    @Test fun missingEndpointIsA404() {
        assertTrue(ApiError(404, ErrorCode.NOT_FOUND, "Not found").isMissingEndpoint())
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
        var answer: () -> Availability = { throw ApiError(404, ErrorCode.NOT_FOUND, "Not found") }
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
        vm.setPeriod("7d")
        runCurrent()
        val h = (vm.state.value.history as Loadable.Ready).value!!
        assertEquals(listOf(100.0, 80.0), h.pct)
        assertEquals(listOf("today", "7d"), periods)

        // Another failure keeps the chart; with nothing shown it says what failed (no endless spinner).
        answer = { throw ApiError(503, "db_unavailable", "down") }
        vm.refresh()
        runCurrent()
        assertTrue(vm.state.value.history is Loadable.Ready)
        vm.setPeriod("30d")
        runCurrent()
        assertTrue(vm.state.value.history is Loadable.Failed)
    }
}

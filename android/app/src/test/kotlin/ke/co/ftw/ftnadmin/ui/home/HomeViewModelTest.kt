package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.testing.MainDispatcherRule
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import ke.co.ftw.ftnadmin.core.prefs.Settings
import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.core.network.ErrorCode
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.OverviewRevenue
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.QoeSeries
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.WanStats
import ke.co.ftw.ftnadmin.domain.network.Inclusion
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.home.HomeSource
import ke.co.ftw.ftnadmin.ui.home.HomeViewModel
import java.io.File
import java.time.Instant
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test

/** Home view model with a fake source: router-list failure, offline routers skipped, one performance run in flight. */
@OptIn(ExperimentalCoroutinesApi::class)
class HomeViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    private val settingsScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var file: File
    private lateinit var settings: Settings
    private val now = Instant.parse("2026-12-02T18:00:00Z")

    @Before fun setUp() {
        file = File.createTempFile("home-vm-settings", ".preferences_pb").also { it.delete() }
        settings = Settings(PreferenceDataStoreFactory.create(scope = settingsScope, produceFile = { file }), settingsScope)
    }

    @After fun tearDown() {
        main.cancelViewModels()
        settingsScope.cancel()
        file.delete()
    }

    private class FakeSource : HomeSource {
        var routerList: List<Site> = emptyList()
        var routersFail = false
        var gate: CompletableDeferred<Unit>? = null
        val qoeCalls = mutableListOf<String>()
        val overviewCalls = mutableListOf<String?>()
        var inFlight = 0
        var maxInFlight = 0

        override suspend fun overview(routerId: String?): Overview {
            overviewCalls += routerId
            return Overview(revenue = OverviewRevenue(todayKes = 4_500))
        }

        override suspend fun qoeToday(routerId: String): Qoe {
            qoeCalls += routerId
            inFlight++
            maxInFlight = maxOf(maxInFlight, inFlight)
            try {
                gate?.await()
            } finally {
                inFlight--
            }
            val t0 = Instant.parse("2026-12-02T15:00:00Z")
            return Qoe(
                wan = WanStats(downBps = 10_000_000, upBps = 1_000_000),
                series = QoeSeries(
                    t = listOf(t0.toString(), t0.plusSeconds(300).toString()),
                    downBps = listOf(1, 2),
                    upBps = listOf(1, 1),
                    rttMs = listOf(10.0, 12.0),
                ),
            )
        }

        override suspend fun routers(): List<Site> {
            if (routersFail) throw IllegalStateException("router list down")
            return routerList
        }

        /** Null: the server has no availability API yet (404). */
        var availability: Availability? = null
        val availabilityCalls = mutableListOf<String?>()

        override suspend fun availabilityToday(routerId: String?): Availability {
            availabilityCalls += routerId
            return availability ?: throw ApiError(404, ErrorCode.NOT_FOUND, ke.co.ftw.ftnadmin.domain.network.NO_SUCH_CALL)
        }
    }

    private fun vm(source: HomeSource, sel: MutableStateFlow<String?> = MutableStateFlow(null)) =
        main.track(HomeViewModel(source, sel, settings, pollMs = 60_000, clock = { now }))

    @Test fun aFailedRouterListShowsAnErrorWithRetryNotASpinner() = runTest(main.dispatcher) {
        val src = FakeSource().apply { routersFail = true }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertTrue("perf is ${vm.state.value.perf}", vm.state.value.perf is Loadable.Failed)
        assertTrue(vm.state.value.overview is Loadable.Ready)

        src.routersFail = false
        src.routerList = listOf(Site(id = "a", online = true))
        vm.retry()
        runCurrent()
        assertTrue(vm.state.value.perf is Loadable.Ready)
        vm.stopPolling()
    }

    @Test fun offlineRoutersAreNotAskedButCountAsDown() = runTest(main.dispatcher) {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true), Site(id = "b", online = false)) }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertEquals(listOf("a"), src.qoeCalls)
        val p = (vm.state.value.perf as Loadable.Ready).value
        assertEquals(Inclusion(1, 2), p.inclusion)
        assertEquals(1, p.up)
        assertEquals(2, p.visible)
        vm.stopPolling()
    }

    @Test fun onlyOnePerformanceRunIsInFlight() = runTest(main.dispatcher) {
        val gate = CompletableDeferred<Unit>()
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true))
            this.gate = gate
        }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertEquals(1, src.inFlight)
        // A pull to refresh while the first run waits cancels it instead of running alongside.
        vm.refresh()
        runCurrent()
        assertEquals(1, src.inFlight)
        gate.complete(Unit)
        runCurrent()
        assertEquals(1, src.maxInFlight)
        assertEquals(0, src.inFlight)
        assertTrue(vm.state.value.perf is Loadable.Ready)
        vm.stopPolling()
    }

    @Test fun aServerWithoutTheAvailabilityApiKeepsTheNowFigures() = runTest(main.dispatcher) {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        val p = (vm.state.value.perf as Loadable.Ready).value
        assertEquals(null, p.uptime)
        assertEquals(1, p.up)
        assertEquals("one availability request per run", listOf<String?>(null), src.availabilityCalls)
        vm.stopPolling()
    }

    @Test fun uptimeHistoryComesFromTheAvailabilityAnswer() = runTest(main.dispatcher) {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true), Site(id = "b", online = false))
            availability = Availability(
                period = "today", bucketS = 300, monitor = true,
                t = listOf("2026-12-02T15:00:00Z", "2026-12-02T15:05:00Z", "2026-12-02T15:10:00Z"),
                pct = listOf(100.0, null, 50.0), overallPct = 99.5, upNow = 1, total = 2,
            )
        }
        val vm = vm(src, MutableStateFlow(null))
        vm.startPolling()
        runCurrent()
        val h = (vm.state.value.perf as Loadable.Ready).value.uptime!!
        assertEquals(listOf(100.0, 50.0), h.pct) // the unprobed bucket is a gap
        assertEquals(1, h.upNow)
        assertEquals(2, h.total)
        assertEquals(99.5, h.overallPct!!, 0.0)
        vm.stopPolling()
    }

    @Test fun nothingIsFetchedWhileHomeIsNotResumed() = runTest(main.dispatcher) {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val sel = MutableStateFlow<String?>(null)
        vm(src, sel)
        runCurrent()
        sel.value = "a"
        runCurrent()
        assertTrue(src.qoeCalls.isEmpty())
        assertTrue(src.overviewCalls.isEmpty())
    }
}

package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.data.routers.NetworkSeriesNow
import ke.co.ftw.ftnadmin.data.routers.NetworkSeries
import ke.co.ftw.ftnadmin.testing.MainDispatcherRule
import ke.co.ftw.ftnadmin.core.network.ApiError
import ke.co.ftw.ftnadmin.core.network.ErrorCode
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.OverviewRevenue
import ke.co.ftw.ftnadmin.domain.Account
import ke.co.ftw.ftnadmin.domain.Page
import ke.co.ftw.ftnadmin.domain.Payment
import ke.co.ftw.ftnadmin.domain.PaymentPage
import ke.co.ftw.ftnadmin.domain.PaymentTotals
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.ServicePackage
import ke.co.ftw.ftnadmin.domain.SiteAccounts
import ke.co.ftw.ftnadmin.domain.QoeSeries
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.WanStats
import ke.co.ftw.ftnadmin.domain.network.Inclusion
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.home.HomeSource
import ke.co.ftw.ftnadmin.ui.home.HomeViewModel
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/**
 * Home view model with a fake source: router-list failure, offline routers skipped, one performance run in flight, and the
 * Money cards' mapping (30 days of payment pages, the 12 monthly totals, new accounts per week, the picked view).
 */
@OptIn(ExperimentalCoroutinesApi::class)
class HomeViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    /** 21:00 in Nairobi on 2 December 2026. */
    private val now = Instant.parse("2026-12-02T18:00:00Z")
    private val today = LocalDate.of(2026, 12, 2)

    @After fun tearDown() {
        main.cancelViewModels()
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

        /** Null: the server has no network series API yet (404), so Home falls back to per-router QoE. */
        var series: NetworkSeries? = null
        var seriesError: Throwable? = null
        val seriesCalls = mutableListOf<String?>()

        override suspend fun networkSeriesToday(routerId: String?): NetworkSeries {
            seriesCalls += routerId
            seriesError?.let { throw it }
            return series ?: throw ApiError(404, ErrorCode.NOT_FOUND, ke.co.ftw.ftnadmin.domain.network.NO_SUCH_CALL)
        }

        /** The ledger's pages for a range read (limit 200): the cursor is the page index. */
        var paymentPages: List<List<Payment>> = listOf(emptyList())
        /** The server's revenue total by month, for the limit=1 month requests. */
        var monthTotals: Map<YearMonth, Long> = emptyMap()
        var monthsFail = false
        data class PaymentCall(val routerId: String?, val from: LocalDate, val to: LocalDate, val cursor: String?, val limit: Int)
        val paymentCalls = mutableListOf<PaymentCall>()

        override suspend fun payments(routerId: String?, from: LocalDate, to: LocalDate, cursor: String?, limit: Int): PaymentPage {
            paymentCalls += PaymentCall(routerId, from, to, cursor, limit)
            if (limit == 1) {
                if (monthsFail) throw ApiError(503, ErrorCode.DB_UNAVAILABLE, "down")
                return PaymentPage(totals = PaymentTotals(revenueKes = monthTotals[YearMonth.from(from)] ?: 0L))
            }
            val i = cursor?.toInt() ?: 0
            val next = if (i + 1 < paymentPages.size) (i + 1).toString() else null
            return PaymentPage(items = paymentPages[i], nextCursor = next)
        }

        var packageList: List<ServicePackage> = emptyList()
        override suspend fun packages(): List<ServicePackage> = packageList

        var accountPages: List<List<Account>> = listOf(emptyList())
        override suspend fun accounts(routerId: String?, cursor: String?): Page<Account> {
            val i = cursor?.toInt() ?: 0
            val next = if (i + 1 < accountPages.size) (i + 1).toString() else null
            return Page(items = accountPages[i], nextCursor = next)
        }
    }

    /**
     * runTest that cancels the view models when the body ends, failed or not: a failed assertion would otherwise leave the
     * poll loop running, and runTest's final drain of the scheduler would then spin on it forever instead of failing.
     */
    private fun runHome(body: suspend TestScope.() -> Unit) = runTest(main.dispatcher) {
        try {
            body()
        } finally {
            main.cancelViewModels()
        }
    }

    private fun vm(source: HomeSource, sel: MutableStateFlow<String?> = MutableStateFlow(null)) =
        main.track(HomeViewModel(source, sel, pollMs = 60_000, clock = { now }))

    @Test fun aFailedRouterListShowsAnErrorWithRetryNotASpinner() = runHome {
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

    @Test fun offlineRoutersAreNotAskedButCountAsDown() = runHome {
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

    @Test fun onlyOnePerformanceRunIsInFlight() = runHome {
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

    @Test fun aServerWithoutTheAvailabilityApiKeepsTheNowFigures() = runHome {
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

    @Test fun uptimeHistoryComesFromTheAvailabilityAnswer() = runHome {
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

    @Test fun nothingIsFetchedWhileHomeIsNotResumed() = runHome {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val sel = MutableStateFlow<String?>(null)
        vm(src, sel)
        runCurrent()
        sel.value = "a"
        runCurrent()
        assertTrue(src.qoeCalls.isEmpty())
        assertTrue(src.overviewCalls.isEmpty())
    }

    private val serverSeries = NetworkSeries(
        period = "today", bucketS = 300,
        t = listOf("2026-12-02T15:00:00Z", "2026-12-02T15:05:00Z", "2026-12-02T15:10:00Z"),
        downBps = listOf(40_000_000, null, 60_000_000),
        upBps = listOf(4_000_000, null, 6_000_000),
        latencyMs = listOf(18.5, 20.0, null),
        routersTotal = 3, routersIncluded = 2,
        now = NetworkSeriesNow(downBps = 63_500_000, upBps = 8_200_000, latencyMs = 17.9),
    )

    @Test fun theServerSeriesFeedsTheCardsWithOneRequest() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true), Site(id = "b", online = true), Site(id = "c", online = false))
            series = serverSeries
        }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertEquals("no per-router QoE when the server aggregates", emptyList<String>(), src.qoeCalls)
        assertEquals(listOf<String?>(null), src.seriesCalls)
        val p = (vm.state.value.perf as Loadable.Ready).value
        // Nulls are gaps: the middle throughput bucket and the last latency bucket are left out.
        assertEquals(listOf(40_000_000L, 60_000_000L), p.aggregate.throughput.map { it.downBps })
        assertEquals(listOf(18.5, 20.0), p.aggregate.latency.map { it.ms })
        assertEquals("2/3 routers in aggregate", p.inclusion.note)
        assertEquals(63_500_000L, p.nowDownBps)
        assertEquals(17.9, p.nowLatencyMs!!, 0.0)
        assertEquals(2, p.up)
        assertEquals(3, p.visible)
        vm.stopPolling()
    }

    @Test fun thePickedRouterScopesTheSeries() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true), Site(id = "b", online = true))
            series = serverSeries.copy(routersTotal = 1, routersIncluded = 1)
        }
        val vm = vm(src, MutableStateFlow("b"))
        vm.startPolling()
        runCurrent()
        assertEquals(listOf<String?>("b"), src.seriesCalls)
        assertEquals(null, (vm.state.value.perf as Loadable.Ready).value.inclusion.note)
        vm.stopPolling()
    }

    @Test fun aServerWithoutTheSeriesApiFallsBackToPerRouterQoe() = runHome {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true), Site(id = "b", online = true)) }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertEquals(listOf<String?>(null), src.seriesCalls)
        assertEquals(listOf("a", "b"), src.qoeCalls.sorted())
        val p = (vm.state.value.perf as Loadable.Ready).value
        assertEquals(Inclusion(2, 2), p.inclusion)
        assertEquals(20_000_000L, p.nowDownBps)
        vm.stopPolling()
    }

    @Test fun anotherSeriesErrorIsAnErrorNotTheFallback() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true))
            seriesError = ApiError(503, ErrorCode.DB_UNAVAILABLE, "down")
        }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        assertTrue("perf is ${vm.state.value.perf}", vm.state.value.perf is Loadable.Failed)
        assertTrue(src.qoeCalls.isEmpty())
        vm.stopPolling()
    }

    private fun pay(key: String, kes: Long, at: String, status: String = "matched", method: String = "mpesa-stk", pkg: String = "p20") =
        Payment(key = key, amountKes = kes, paidAt = at, status = status, method = method, packageId = pkg)

    @Test fun theMoneyCardsReadEveryPageOfTheLast30Days() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true, accounts = SiteAccounts(total = 27)))
            paymentPages = listOf(
                listOf(
                    // 20:14 and 17:02 in Nairobi today; the unmatched one is listed but is not revenue.
                    pay("k1", 1_500, "2026-12-02T17:14:00Z"),
                    pay("k2", 2_500, "2026-12-02T14:02:00Z", method = "mpesa-c2b", pkg = "p40"),
                    pay("k3", 500, "2026-12-02T12:40:00Z", status = "unmatched"),
                ),
                listOf(
                    pay("k4", 1_000, "2026-12-01T09:00:00Z", method = "cash"),
                    // A page that shifted repeats a payment: it counts once.
                    pay("k4", 1_000, "2026-12-01T09:00:00Z", method = "cash"),
                    pay("k5", 700, "2026-11-03T08:00:00Z"),
                ),
            )
            packageList = listOf(ServicePackage(id = "p20", name = "Monthly 20 Mbps"))
        }
        val vm = vm(src)
        // Today on its 12-month range reads everything: the network (houses in scope), the 30 days and the history (plan names).
        vm.setRange(RevenueRange.Months12)
        vm.startPolling()
        runCurrent()
        val ranges = src.paymentCalls.filter { it.limit == PAGE_LIMIT }
        assertEquals(listOf(null, "1"), ranges.map { it.cursor })
        assertTrue(ranges.all { it.from == today.minusDays(29) && it.to == today && it.routerId == null })

        val d = (vm.state.value.money as Loadable.Ready).value
        assertEquals(30, d.dailyKes.size)
        assertEquals(4_000L, d.dailyKes.last())
        assertEquals(1_000L, d.dailyKes[28])
        assertEquals(700L, d.dailyKes[0])
        // 1,500 + 2,500 today, 1,000 (once) on 1 December, 700 on 3 November; the unmatched 500 is not revenue.
        assertEquals(5_700L, d.totalKes)
        assertEquals(listOf("k1", "k2", "k3"), d.today.map { it.key })
        assertEquals(4_000L, d.todayKes)
        assertEquals(listOf("mpesa", "cash"), d.byMethod.map { it.key })
        assertEquals(listOf("p20", "p40"), d.byPlan.map { it.key })
        assertEquals(mapOf("p20" to "Monthly 20 Mbps"), vm.state.value.planNames)
        assertEquals(27, vm.state.value.housesTotal)
        vm.stopPolling()
    }

    @Test fun theTwelveMonthsAreTheServerTotalsOfEachMonth() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true))
            monthTotals = mapOf(YearMonth.of(2026, 12) to 4_000L, YearMonth.of(2026, 11) to 58_000L, YearMonth.of(2026, 1) to 38_000L)
        }
        val vm = vm(src, MutableStateFlow("a"))
        vm.setView(HomeView.Money)
        vm.startPolling()
        runCurrent()
        val monthCalls = src.paymentCalls.filter { it.limit == 1 }
        assertEquals(12, monthCalls.size)
        assertTrue(monthCalls.all { it.routerId == "a" })
        // This month runs to today; earlier months to their last day.
        assertTrue(monthCalls.any { it.from == LocalDate.of(2026, 12, 1) && it.to == today })
        assertTrue(monthCalls.any { it.from == LocalDate.of(2026, 2, 1) && it.to == LocalDate.of(2026, 2, 28) })
        val m = (vm.state.value.months as Loadable.Ready).value
        assertEquals(YearMonth.of(2026, 1), m.first().month)
        assertEquals(YearMonth.of(2026, 12), m.last().month)
        assertEquals(listOf(38_000L, 58_000L, 4_000L), listOf(m.first().kes, m[10].kes, m.last().kes))
        vm.stopPolling()
    }

    @Test fun aFailedMonthIsAnErrorForThatCardOnly() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true))
            monthsFail = true
        }
        val vm = vm(src)
        // Today on its 12-month range shows the months, the 30-day money and the network.
        vm.setRange(RevenueRange.Months12)
        vm.startPolling()
        runCurrent()
        assertTrue("months is ${vm.state.value.months}", vm.state.value.months is Loadable.Failed)
        assertTrue(vm.state.value.money is Loadable.Ready)
        assertTrue(vm.state.value.newPerWeek is Loadable.Ready)
        assertTrue(vm.state.value.perf is Loadable.Ready)

        src.monthsFail = false
        vm.retry()
        runCurrent()
        assertTrue(vm.state.value.months is Loadable.Ready)
        vm.stopPolling()
    }

    @Test fun newSubscribersAreCountedPerWeekFromEveryAccountPage() = runHome {
        val src = FakeSource().apply {
            routerList = listOf(Site(id = "a", online = true))
            accountPages = listOf(
                listOf(Account(id = "1", createdAt = "2026-12-01T10:00:00Z"), Account(id = "2", createdAt = "2026-11-20T10:00:00Z")),
                listOf(Account(id = "3", createdAt = "2026-11-30T10:00:00Z"), Account(id = "4", createdAt = "2025-01-01T10:00:00Z"), Account(id = "5")),
            )
        }
        val vm = vm(src)
        vm.setView(HomeView.Money)
        vm.startPolling()
        runCurrent()
        val w = (vm.state.value.newPerWeek as Loadable.Ready).value
        assertEquals(12, w.size)
        // Monday weeks in Nairobi (2 December is a Wednesday): 30 November and 1 December are this week; Friday 20
        // November is in the week of Monday 16 November, two weeks back.
        assertEquals(2, w.last())
        assertEquals(1, w[9])
        assertEquals(3, w.sum())
        vm.stopPolling()
    }

    @Test fun historyIsReadOnlyForTheViewsThatShowItAndThenKept() = runHome {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val vm = vm(src)
        vm.startPolling()
        runCurrent()
        // Today on 30 days: overview, network and the 30-day payments; no monthly totals.
        assertTrue(src.paymentCalls.none { it.limit == 1 })
        assertTrue(vm.state.value.months is Loadable.Loading)
        assertTrue(vm.state.value.money is Loadable.Ready)

        vm.setView(HomeView.Money)
        runCurrent()
        assertEquals(12, src.paymentCalls.count { it.limit == 1 })
        assertTrue(vm.state.value.months is Loadable.Ready)

        // Back and forth, and leaving Home and coming back, reads them no more.
        vm.setView(HomeView.Network)
        vm.setView(HomeView.Money)
        vm.stopPolling()
        vm.startPolling()
        runCurrent()
        assertEquals(12, src.paymentCalls.count { it.limit == 1 })
        vm.stopPolling()
    }

    @Test fun moneyIsNotReadOnNetworkNorNetworkOnMoney() = runHome {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val vm = vm(src)
        vm.setView(HomeView.Network)
        vm.startPolling()
        runCurrent()
        assertTrue(src.paymentCalls.isEmpty())
        assertEquals(listOf<String?>(null), src.seriesCalls)
        vm.setView(HomeView.Money)
        runCurrent()
        assertTrue(vm.state.value.money is Loadable.Ready)
        assertEquals("the network is not read again for Money", 1, src.seriesCalls.size)
        vm.stopPolling()
    }

    @Test fun theViewAndRangeSurviveARouterPick() = runHome {
        val src = FakeSource().apply { routerList = listOf(Site(id = "a", online = true)) }
        val sel = MutableStateFlow<String?>(null)
        val vm = vm(src, sel)
        vm.setView(HomeView.Money)
        vm.setRange(RevenueRange.Months12)
        sel.value = "a"
        runCurrent()
        assertEquals("a", vm.state.value.routerId)
        assertEquals(HomeView.Money, vm.state.value.view)
        assertEquals(RevenueRange.Months12, vm.state.value.range)
        assertTrue(vm.state.value.money is Loadable.Loading)
    }
}

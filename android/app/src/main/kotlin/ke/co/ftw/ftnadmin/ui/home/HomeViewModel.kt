package ke.co.ftw.ftnadmin.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.core.result.userMessage
import ke.co.ftw.ftnadmin.core.util.parseInstant
import ke.co.ftw.ftnadmin.data.accounts.AccountsRepository
import ke.co.ftw.ftnadmin.data.payments.PaymentsRepository
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.data.routers.NetworkSeries
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.ROUTER_REQUEST_PARALLELISM
import ke.co.ftw.ftnadmin.data.routers.RouterContext
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.data.sites.SitesRepository
import ke.co.ftw.ftnadmin.domain.Account
import ke.co.ftw.ftnadmin.domain.Page
import ke.co.ftw.ftnadmin.domain.Payment
import ke.co.ftw.ftnadmin.domain.PaymentPage
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.ServicePackage
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.money.EAT
import ke.co.ftw.ftnadmin.domain.money.MonthRevenue
import ke.co.ftw.ftnadmin.domain.money.PaymentDigest
import ke.co.ftw.ftnadmin.domain.money.digest
import ke.co.ftw.ftnadmin.domain.money.lastMonths
import ke.co.ftw.ftnadmin.domain.money.newPerWeek
import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import ke.co.ftw.ftnadmin.domain.network.Period
import ke.co.ftw.ftnadmin.domain.network.homeScope
import ke.co.ftw.ftnadmin.domain.network.isMissingEndpoint
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import ke.co.ftw.ftnadmin.domain.network.reachableRouters
import ke.co.ftw.ftnadmin.domain.network.toHistory
import java.time.Instant
import java.time.LocalDate
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

/** What Home reads; [of] wires the real repositories, tests pass fakes. */
interface HomeSource {
    suspend fun overview(routerId: String?): Overview

    /** The router's QoE for today, since midnight EAT (the server's `period=24h`). */
    suspend fun qoeToday(routerId: String): Qoe

    /** Reloads the router list (so online states are fresh) and returns it; throws when it cannot be loaded. */
    suspend fun routers(): List<Site>

    /** Share of routers up through today (all routers, or the one picked); 404 from a server without the API. */
    suspend fun availabilityToday(routerId: String?): Availability

    /** Throughput and latency for today aggregated on the server (all routers, or the one picked); 404 from an older server. */
    suspend fun networkSeriesToday(routerId: String?): NetworkSeries

    /** A page of the payments made from [from] to [to] (Nairobi days, inclusive), newest first, with the totals of the range. */
    suspend fun payments(routerId: String?, from: LocalDate, to: LocalDate, cursor: String?, limit: Int): PaymentPage

    /** Every package, so a payment's package id can be named. */
    suspend fun packages(): List<ServicePackage>

    /** A page of the accounts (all of them, or the picked router's), for the new-subscribers count. */
    suspend fun accounts(routerId: String?, cursor: String?): Page<Account>

    companion object {
        fun of(
            live: RouterLiveRepository,
            sites: SitesRepository,
            ctx: RouterContext,
            ledger: PaymentsRepository,
            accountsRepo: AccountsRepository,
        ): HomeSource = object : HomeSource {
            override suspend fun overview(routerId: String?) = live.overview(routerId)
            override suspend fun qoeToday(routerId: String) = sites.qoe(routerId, Period.Today.qoeWire)
            override suspend fun routers(): List<Site> = ctx.reload().getOrThrow()
            override suspend fun availabilityToday(routerId: String?) = live.availability(Period.Today.availabilityWire, routerId)
            override suspend fun networkSeriesToday(routerId: String?) = live.networkSeries(Period.Today.availabilityWire, routerId)
            override suspend fun payments(routerId: String?, from: LocalDate, to: LocalDate, cursor: String?, limit: Int) =
                ledger.list(siteId = routerId, cursor = cursor, limit = limit, from = from, to = to)
            override suspend fun packages(): List<ServicePackage> = accountsRepo.packages()
            override suspend fun accounts(routerId: String?, cursor: String?): Page<Account> =
                accountsRepo.list(siteId = routerId, cursor = cursor, limit = PAGE_LIMIT)
        }
    }
}

/** The three views of Home, picked with the switch under the greeting. */
enum class HomeView { Today, Money, Network }

/** The Revenue card's range. */
enum class RevenueRange { Days30, Months12 }

/** Largest page the server serves (`limit` is capped at 200). */
const val PAGE_LIMIT = 200

/** At most this many payment pages are read for the 30-day cards (6,000 payments); more is left out of the bars. */
const val MAX_PAYMENT_PAGES = 30

/** The 12 months and new subscribers are read again at most this often while Home stays open (30 minutes). */
const val HISTORY_MAX_AGE_MS = 30 * 60_000L

/** At most this many account pages are read for the new-subscribers chart (6,000 accounts). */
const val MAX_ACCOUNT_PAGES = 30

data class HomeUiState(
    /** Router picked in the top-bar switcher, or null for "All routers". */
    val routerId: String? = null,
    val view: HomeView = HomeView.Today,
    val range: RevenueRange = RevenueRange.Days30,
    val overview: Loadable<Overview> = Loadable.Loading,
    val perf: Loadable<NetworkPerf> = Loadable.Loading,
    /** Houses on the routers in scope (their accounts); null until the router list has loaded. */
    val housesTotal: Int? = null,
    /** The last 30 days of payments: daily revenue, by plan, by method, today's list. */
    val money: Loadable<PaymentDigest> = Loadable.Loading,
    /** Package names by id, for the by-plan card; empty when the packages could not be read. */
    val planNames: Map<String, String> = emptyMap(),
    /** Revenue of the last 12 calendar months, oldest first (this month so far last). */
    val months: Loadable<List<MonthRevenue>> = Loadable.Loading,
    /** New accounts per week for 12 weeks, oldest first (the last 7 days last). */
    val newPerWeek: Loadable<List<Int>> = Loadable.Loading,
    val refreshing: Boolean = false,
    /** A refresh failed but older numbers are still on screen. */
    val staleError: String? = null,
)

/**
 * Home: the Today, Money and Network views.
 *
 * - Overview (`GET /overview`, scoped to the picked router): revenue today / yesterday / this month, houses, what's next.
 *   Polled every [pollMs].
 * - Network performance (`GET /network/series` for today, aggregated on the server, plus `GET /availability`): every
 *   [perfEveryPolls] polls while Today or Network is shown. Each run first reloads the router list (up and visible counts, houses in scope). Against a
 *   server without the series API (404, see isMissingEndpoint) it falls back to each reachable router's QoE, at most
 *   [ROUTER_REQUEST_PARALLELISM] at once.
 * - Money (`GET /payments?from=&to=` for the last 30 days, every page): daily revenue, revenue by plan and by method, and
 *   today's payments; on the same cadence as the performance run, while Today or Money is shown.
 * - History (one `GET /payments?from=&to=&limit=1` per month for its server total, the package names, and `GET /accounts`
 *   for the new-subscribers chart): only once Money (or Today's 12-month range) is shown, then kept; again on refresh and
 *   retry, after a router pick, and on later performance cadences only until it has loaded.
 *
 * The overview is fetched first, so Today's figures paint before the heavier runs; each card fills in as its run ends and
 * a failed run shows on its own cards only. A part a view does not show is not fetched; picking a view starts any part
 * it shows that has not loaded yet. Each kind of run has one job in flight (a new one cancels the old). Nothing is fetched
 * while Home is not resumed ([startPolling] / [stopPolling]). The picked view and range live here, so they survive
 * rotation and tab switches.
 */
class HomeViewModel(
    private val source: HomeSource,
    selection: StateFlow<String?>,
    private val pollMs: Long = 15_000,
    /** Performance and money runs happen every this many overview polls (4 x 15 s = 60 s). */
    private val perfEveryPolls: Int = 4,
    private val clock: () -> Instant = Instant::now,
) : ViewModel() {
    private val _state = MutableStateFlow(HomeUiState(routerId = selection.value))
    val state: StateFlow<HomeUiState> = _state.asStateFlow()
    private var pollJob: Job? = null
    private var perfJob: Job? = null
    private var moneyJob: Job? = null
    private var historyJob: Job? = null
    /** When the history last loaded; it is read again after [HISTORY_MAX_AGE_MS]. */
    private var historyAt: Instant? = null
    private val permits = Semaphore(ROUTER_REQUEST_PARALLELISM)

    init {
        viewModelScope.launch {
            // A pick that differs from the router on screen resets the numbers, not the view. (Compared with the state rather
            // than dropping the first value, so a pick made before this collector starts is not lost.)
            selection.collect { id ->
                if (id == _state.value.routerId) return@collect
                _state.update { HomeUiState(routerId = id, view = it.view, range = it.range, planNames = it.planNames) }
                historyAt = null
                // Only a resumed Home fetches; a pick made on another tab is fetched when Home comes back.
                if (pollJob != null) restartPolling()
            }
        }
    }

    fun setView(view: HomeView) {
        _state.update { it.copy(view = view) }
        fetchMissing()
    }

    fun setRange(range: RevenueRange) {
        _state.update { it.copy(range = range) }
        fetchMissing()
    }

    private val HomeUiState.showsPerf get() = view != HomeView.Money
    private val HomeUiState.showsMoney get() = view != HomeView.Network
    private val HomeUiState.showsHistory get() = view == HomeView.Money || (view == HomeView.Today && range == RevenueRange.Months12)
    private val HomeUiState.historyMissing get() = months !is Loadable.Ready || newPerWeek !is Loadable.Ready

    /** While Home is resumed, starts the runs of the parts the picked view shows that have never loaded (not failed ones: they have Try again). */
    private fun fetchMissing() {
        if (pollJob?.isActive != true) return
        val s = _state.value
        if (s.showsPerf && s.perf is Loadable.Loading && perfJob?.isActive != true) launchPerf()
        if (s.showsMoney && s.money is Loadable.Loading && moneyJob?.isActive != true) launchMoney()
        if (s.showsHistory && (s.months is Loadable.Loading || s.newPerWeek is Loadable.Loading) && historyJob?.isActive != true) launchHistory()
    }

    /** The runs of the parts the picked view shows, each restarted. */
    private fun launchShown(): List<Job> {
        val s = _state.value
        return listOfNotNull(
            if (s.showsPerf) launchPerf() else null,
            if (s.showsMoney) launchMoney() else null,
            if (s.showsHistory) launchHistory() else null,
        )
    }

    fun retry() {
        _state.update {
            it.copy(
                overview = it.overview.orLoading(),
                perf = it.perf.orLoading(),
                money = it.money.orLoading(),
                months = it.months.orLoading(),
                newPerWeek = it.newPerWeek.orLoading(),
                staleError = null,
            )
        }
        viewModelScope.launch { fetchOverview(_state.value.routerId) }
        launchShown()
    }

    /** Pull to refresh. */
    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        viewModelScope.launch {
            fetchOverview(_state.value.routerId)
            launchShown().joinAll()
            _state.update { it.copy(refreshing = false) }
        }
    }

    /** Fetches at once, then polls the overview every [pollMs]; performance and money every [perfEveryPolls] polls. */
    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            var n = 0
            while (isActive) {
                val id = _state.value.routerId
                fetchOverview(id)
                if (n % perfEveryPolls == 0) {
                    val s = _state.value
                    // History is kept once loaded (across tab switches too): read again only when a part is missing or it is old.
                    if (s.showsHistory && (s.historyMissing || historyStale()) && historyJob?.isActive != true) launchHistory()
                    listOfNotNull(if (s.showsPerf) launchPerf() else null, if (s.showsMoney) launchMoney() else null).joinAll()
                }
                n++
                delay(pollMs)
            }
        }
    }

    fun stopPolling() {
        pollJob?.cancel()
        pollJob = null
        listOf(perfJob, moneyJob, historyJob).forEach { it?.cancel() }
        perfJob = null
        moneyJob = null
        historyJob = null
    }

    private fun restartPolling() {
        stopPolling()
        startPolling()
    }

    private fun historyStale(): Boolean =
        historyAt?.let { java.time.Duration.between(it, clock()).toMillis() >= HISTORY_MAX_AGE_MS } ?: true

    private fun todayInNairobi(): LocalDate = clock().atZone(EAT).toLocalDate()

    /** Starts a performance run, cancelling the one in flight. */
    private fun launchPerf(): Job {
        perfJob?.cancel()
        val id = _state.value.routerId
        return viewModelScope.launch { fetchPerf(id) }.also { perfJob = it }
    }

    private fun launchMoney(): Job {
        moneyJob?.cancel()
        val id = _state.value.routerId
        return viewModelScope.launch { fetchMoney(id) }.also { moneyJob = it }
    }

    private fun launchHistory(): Job {
        historyJob?.cancel()
        val id = _state.value.routerId
        return viewModelScope.launch { fetchHistory(id) }.also { historyJob = it }
    }

    private suspend fun fetchOverview(id: String?) {
        val r = apiResult { source.overview(id) }
        _state.update { cur ->
            if (cur.routerId != id) return@update cur
            r.fold(
                { o -> cur.copy(overview = Loadable.Ready(o), staleError = null) },
                { e ->
                    if (cur.overview is Loadable.Ready) cur.copy(staleError = e.userMessage())
                    else cur.copy(overview = Loadable.Failed(e.userMessage()))
                },
            )
        }
    }

    /** Stores a failed run: the error with Retry, or, when older numbers are on screen, the "could not refresh" line. */
    private fun failed(id: String?, e: Throwable, part: HomeUiState.() -> Loadable<*>, set: HomeUiState.(Loadable.Failed) -> HomeUiState) {
        _state.update { cur ->
            when {
                cur.routerId != id -> cur
                cur.part() is Loadable.Ready -> cur.copy(staleError = e.userMessage())
                else -> cur.set(Loadable.Failed(e.userMessage()))
            }
        }
    }

    private suspend fun fetchPerf(id: String?) {
        val list = apiResult { source.routers() }.getOrElse { e ->
            failed(id, e, { this.perf }) { copy(perf = it) }
            return
        }
        val scope = homeScope(list, id)
        _state.update { cur -> if (cur.routerId != id) cur else cur.copy(housesTotal = scope.sumOf { it.accounts.total }) }
        // The series (or the per-router fallback) and one availability request, all in this run (cancelled with it).
        val result: Result<NetworkPerf> = coroutineScope {
            val history = async {
                // A server without the API (404), the monitor off or any failure: the card keeps its "now" figures.
                permits.withPermit { apiResult { source.availabilityToday(id) }.getOrNull()?.toHistory() }
            }
            val series = apiResult { source.networkSeriesToday(id) }
            val perf = series.fold(
                { s -> Result.success(networkPerf(scope, s)) },
                { e -> if (e.isMissingEndpoint()) Result.success(fallbackPerf(scope)) else Result.failure(e) },
            )
            perf.map { it.copy(uptime = history.await()) }
        }
        val perf = result.getOrElse { e ->
            failed(id, e, { this.perf }) { copy(perf = it) }
            return
        }
        _state.update { cur -> if (cur.routerId != id) cur else cur.copy(perf = Loadable.Ready(perf)) }
    }

    /** The app's own aggregate, for a server without `GET /network/series`: QoE per reachable router, then [networkPerf]. */
    private suspend fun fallbackPerf(scope: List<Site>): NetworkPerf = coroutineScope {
        val answers = reachableRouters(scope).map { s ->
            async { s.key to permits.withPermit { apiResult { source.qoeToday(s.key) }.getOrNull() } }
        }.awaitAll().mapNotNull { (k, q) -> q?.let { k to it } }.toMap<String, Qoe>()
        networkPerf(scope, answers, clock())
    }

    /** Every payment of the last 30 Nairobi days (page by page), then the 30-day digest. */
    private suspend fun fetchMoney(id: String?) {
        val today = todayInNairobi()
        val from = today.minusDays(29)
        val result = apiResult {
            val all = ArrayList<Payment>()
            var cursor: String? = null
            var pages = 0
            do {
                val page = source.payments(id, from, today, cursor, PAGE_LIMIT)
                all += page.items
                cursor = page.nextCursor?.takeIf { it.isNotBlank() }
                pages++
            } while (cursor != null && pages < MAX_PAYMENT_PAGES)
            digest(all, today, now = clock())
        }
        val d = result.getOrElse { e ->
            failed(id, e, { this.money }) { copy(money = it) }
            return
        }
        _state.update { cur -> if (cur.routerId != id) cur else cur.copy(money = Loadable.Ready(d)) }
    }

    /** The 12 monthly totals (the server's own sums), the package names and the new accounts per week. */
    private suspend fun fetchHistory(id: String?) = coroutineScope {
        val today = todayInNairobi()
        val names = async {
            if (_state.value.planNames.isNotEmpty()) null
            else apiResult { source.packages() }.getOrNull()?.associate { it.id to it.name }
        }
        val weekly = async {
            apiResult {
                val created = ArrayList<Instant?>()
                var cursor: String? = null
                var pages = 0
                do {
                    val page = permits.withPermit { source.accounts(id, cursor) }
                    page.items.mapTo(created) { parseInstant(it.createdAt) }
                    cursor = page.nextCursor?.takeIf { it.isNotBlank() }
                    pages++
                } while (cursor != null && pages < MAX_ACCOUNT_PAGES)
                newPerWeek(created, today)
            }
        }
        // Each month's request catches its own failure, so one failed month cannot cancel this run's other requests.
        val answers = lastMonths(today).map { m ->
            async { apiResult { MonthRevenue(m.month, permits.withPermit { source.payments(id, m.from, m.to, null, 1).totals.revenueKes }) } }
        }.awaitAll()
        val months: Result<List<MonthRevenue>> = answers.firstOrNull { it.isFailure }?.exceptionOrNull()?.let { Result.failure(it) }
            ?: Result.success(answers.map { it.getOrThrow() })
        months.fold(
            { v -> _state.update { cur -> if (cur.routerId != id) cur else cur.copy(months = Loadable.Ready(v)) } },
            { e -> failed(id, e, { this.months }) { copy(months = it) } },
        )
        weekly.await().fold(
            { v -> _state.update { cur -> if (cur.routerId != id) cur else cur.copy(newPerWeek = Loadable.Ready(v)) } },
            { e -> failed(id, e, { this.newPerWeek }) { copy(newPerWeek = it) } },
        )
        names.await()?.let { n -> _state.update { it.copy(planNames = n) } }
        if (months.isSuccess && _state.value.routerId == id) historyAt = clock()
    }
}

/** A part that failed goes back to loading for a retry; a part on screen stays. */
private fun <T> Loadable<T>.orLoading(): Loadable<T> = if (this is Loadable.Failed) Loadable.Loading else this

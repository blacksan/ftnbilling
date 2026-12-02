package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.domain.network.isMissingEndpoint
import ke.co.ftw.ftnadmin.domain.network.Period
import ke.co.ftw.ftnadmin.data.routers.NetworkSeries
import ke.co.ftw.ftnadmin.data.routers.ROUTER_REQUEST_PARALLELISM
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.core.prefs.Settings
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.RouterContext
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.data.sites.SitesRepository
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.domain.network.homeScope
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import ke.co.ftw.ftnadmin.domain.network.reachableRouters
import ke.co.ftw.ftnadmin.domain.network.toHistory
import ke.co.ftw.ftnadmin.core.result.userMessage
import java.time.Instant
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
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

    companion object {
        fun of(live: RouterLiveRepository, sites: SitesRepository, ctx: RouterContext): HomeSource = object : HomeSource {
            override suspend fun overview(routerId: String?) = live.overview(routerId)
            override suspend fun qoeToday(routerId: String) = sites.qoe(routerId, Period.Today.qoeWire)
            override suspend fun routers(): List<Site> = ctx.reload().getOrThrow()
            override suspend fun availabilityToday(routerId: String?) = live.availability(Period.Today.availabilityWire, routerId)
            override suspend fun networkSeriesToday(routerId: String?) = live.networkSeries(Period.Today.availabilityWire, routerId)
        }
    }
}

data class HomeUiState(
    /** Router picked in the top-bar switcher, or null for "All routers". */
    val routerId: String? = null,
    val overview: Loadable<Overview> = Loadable.Loading,
    val perf: Loadable<NetworkPerf> = Loadable.Loading,
    val refreshing: Boolean = false,
    /** A refresh failed but older numbers are still on screen. */
    val staleError: String? = null,
    val revenueOpen: Boolean = true,
    val networkOpen: Boolean = true,
)

/**
 * Home: revenue and "needs attention" from `GET /overview` (scoped to the picked router), and the Network performance
 * cards from `GET /network/series` for today (one request, aggregated on the server as the web Overview does). Each
 * performance run first reloads the router list (for the up and visible counts). Against a server without the series
 * API (404, see isMissingEndpoint) the cards fall back to the app's own aggregate: each reachable router's QoE for
 * today, at most [ROUTER_REQUEST_PARALLELISM] at once, a router whose request fails dropped from that run. Only one run
 * is in flight: a new one cancels the old. Nothing is fetched while Home is not resumed ([startPolling] /
 * [stopPolling]); the open or closed sections are kept in settings.
 */
class HomeViewModel(
    private val source: HomeSource,
    selection: StateFlow<String?>,
    private val settings: Settings,
    private val pollMs: Long = 15_000,
    /** Performance runs happen every this many overview polls (4 x 15 s = 60 s). */
    private val perfEveryPolls: Int = 4,
    private val clock: () -> Instant = Instant::now,
) : ViewModel() {
    private val _state = MutableStateFlow(HomeUiState(routerId = selection.value))
    val state: StateFlow<HomeUiState> = _state.asStateFlow()
    private var pollJob: Job? = null
    private var perfJob: Job? = null
    private val permits = Semaphore(ROUTER_REQUEST_PARALLELISM)

    init {
        viewModelScope.launch {
            // The first value is the one the state was built with; later picks reset the screen.
            selection.drop(1).collect { id ->
                _state.update { HomeUiState(routerId = id, revenueOpen = it.revenueOpen, networkOpen = it.networkOpen) }
                // Only a resumed Home fetches; a pick made on another tab is fetched when Home comes back.
                if (pollJob != null) restartPolling()
            }
        }
        viewModelScope.launch {
            settings.flow.collect { s -> _state.update { it.copy(revenueOpen = s.homeRevenueOpen, networkOpen = s.homeNetworkOpen) } }
        }
    }

    fun retry() {
        _state.update { it.copy(overview = Loadable.Loading, perf = Loadable.Loading, staleError = null) }
        viewModelScope.launch { fetchOverview(_state.value.routerId) }
        launchPerf()
    }

    /** Pull to refresh. */
    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        viewModelScope.launch {
            fetchOverview(_state.value.routerId)
            launchPerf().join()
            _state.update { it.copy(refreshing = false) }
        }
    }

    fun setRevenueOpen(open: Boolean) {
        _state.update { it.copy(revenueOpen = open) }
        viewModelScope.launch { settings.update { it.copy(homeRevenueOpen = open) } }
    }

    fun setNetworkOpen(open: Boolean) {
        _state.update { it.copy(networkOpen = open) }
        viewModelScope.launch { settings.update { it.copy(homeNetworkOpen = open) } }
    }

    /** Fetches at once, then polls the overview every [pollMs] and the performance cards every [perfEveryPolls] polls. */
    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            var n = 0
            while (isActive) {
                val id = _state.value.routerId
                fetchOverview(id)
                if (n % perfEveryPolls == 0) launchPerf().join()
                n++
                delay(pollMs)
            }
        }
    }

    fun stopPolling() {
        pollJob?.cancel()
        pollJob = null
        perfJob?.cancel()
        perfJob = null
    }

    private fun restartPolling() {
        stopPolling()
        startPolling()
    }

    /** Starts a performance run, cancelling the one in flight. */
    private fun launchPerf(): Job {
        perfJob?.cancel()
        val id = _state.value.routerId
        return viewModelScope.launch { fetchPerf(id) }.also { perfJob = it }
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

    private suspend fun fetchPerf(id: String?) {
        val list = apiResult { source.routers() }.getOrElse { e ->
            // No router list: an error with Retry (or keep the last cards and say the refresh failed).
            _state.update { cur ->
                when {
                    cur.routerId != id -> cur
                    cur.perf is Loadable.Ready -> cur.copy(staleError = e.userMessage())
                    else -> cur.copy(perf = Loadable.Failed(e.userMessage()))
                }
            }
            return
        }
        val scope = homeScope(list, id)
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
            _state.update { cur ->
                when {
                    cur.routerId != id -> cur
                    cur.perf is Loadable.Ready -> cur.copy(staleError = e.userMessage())
                    else -> cur.copy(perf = Loadable.Failed(e.userMessage()))
                }
            }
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
}

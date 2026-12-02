package ke.co.ftw.ftnadmin.ui.home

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

/** At most this many per-router requests at once (QoE on Home, live on Network > Routers). */
const val ROUTER_REQUEST_PARALLELISM = 4

/** What Home reads; [of] wires the real repositories, tests pass fakes. */
interface HomeSource {
    suspend fun overview(routerId: String?): Overview

    /** The router's QoE for today, since midnight EAT (the server's `period=24h`). */
    suspend fun qoeToday(routerId: String): Qoe

    /** Reloads the router list (so online states are fresh) and returns it; throws when it cannot be loaded. */
    suspend fun routers(): List<Site>

    /** Share of routers up through today (all routers, or the one picked); 404 from a server without the API. */
    suspend fun availabilityToday(routerId: String?): Availability

    companion object {
        fun of(live: RouterLiveRepository, sites: SitesRepository, ctx: RouterContext): HomeSource = object : HomeSource {
            override suspend fun overview(routerId: String?) = live.overview(routerId)
            override suspend fun qoeToday(routerId: String) = sites.qoe(routerId, "24h")
            override suspend fun routers(): List<Site> = ctx.reload().getOrThrow()
            override suspend fun availabilityToday(routerId: String?) = live.availability("today", routerId)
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
 * cards from each reachable router's QoE for today. Each performance run first reloads the router list (so online states
 * and which routers are asked are current), skips offline routers, asks at most [ROUTER_REQUEST_PARALLELISM] at once, and
 * drops a router whose request fails from that run. Only one run is in flight: a new one cancels the old. Nothing is
 * fetched while Home is not resumed ([startPolling] / [stopPolling]); the open or closed sections are kept in settings.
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
        // QoE per reachable router and one availability request, all in this run (cancelled with it).
        val (answers, uptime) = coroutineScope {
            val history = async {
                // A server without the API (404), the monitor off or any failure: the card keeps its "now" figures.
                permits.withPermit { apiResult { source.availabilityToday(id) }.getOrNull()?.toHistory() }
            }
            val qoe = reachableRouters(scope).map { s ->
                async { s.key to permits.withPermit { apiResult { source.qoeToday(s.key) }.getOrNull() } }
            }.awaitAll()
            qoe.mapNotNull { (k, q) -> q?.let { k to it } }.toMap<String, Qoe>() to history.await()
        }
        val perf = networkPerf(scope, answers, clock()).copy(uptime = uptime)
        _state.update { cur -> if (cur.routerId != id) cur else cur.copy(perf = Loadable.Ready(perf)) }
    }
}

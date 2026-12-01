package ke.co.ftw.ftnadmin.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.core.prefs.Settings
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.data.sites.SitesRepository
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.ui.common.Loadable
import ke.co.ftw.ftnadmin.ui.common.NetworkPerf
import ke.co.ftw.ftnadmin.ui.common.apiResult
import ke.co.ftw.ftnadmin.ui.common.homeScope
import ke.co.ftw.ftnadmin.ui.common.networkPerf
import ke.co.ftw.ftnadmin.ui.common.reachableRouters
import ke.co.ftw.ftnadmin.ui.common.userMessage
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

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
 * cards aggregated from each reachable router's `GET /routers/{id}/qoe?period=24h`. Offline routers are not asked; a
 * router whose request fails drops out of that refresh. Polls while resumed ([startPolling] / [stopPolling]); the open or
 * closed sections are kept in settings.
 */
class HomeViewModel(
    private val live: RouterLiveRepository,
    private val sites: SitesRepository,
    private val routers: StateFlow<Loadable<List<Site>>>,
    selection: StateFlow<String?>,
    private val settings: Settings,
    private val pollMs: Long = 15_000,
    private val perfEveryMs: Long = 60_000,
) : ViewModel() {
    private val _state = MutableStateFlow(HomeUiState(routerId = selection.value))
    val state: StateFlow<HomeUiState> = _state.asStateFlow()
    private var pollJob: Job? = null

    init {
        viewModelScope.launch {
            selection.collectLatest { id ->
                _state.update { HomeUiState(routerId = id, revenueOpen = it.revenueOpen, networkOpen = it.networkOpen) }
                fetchOverview(id)
                fetchPerf(id)
            }
        }
        viewModelScope.launch {
            settings.flow.collect { s -> _state.update { it.copy(revenueOpen = s.homeRevenueOpen, networkOpen = s.homeNetworkOpen) } }
        }
        // The router list arrives after start (and changes on refresh): rebuild the cards when it does.
        viewModelScope.launch {
            routers.map { (it as? Loadable.Ready)?.value?.map { s -> s.key to s.online } }
                .distinctUntilChanged()
                .collect { if (it != null) fetchPerf(_state.value.routerId) }
        }
    }

    fun retry() {
        val id = _state.value.routerId
        _state.update { it.copy(overview = Loadable.Loading, perf = Loadable.Loading, staleError = null) }
        viewModelScope.launch {
            fetchOverview(id)
            fetchPerf(id)
        }
    }

    /** Pull to refresh. */
    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        viewModelScope.launch {
            val id = _state.value.routerId
            fetchOverview(id)
            fetchPerf(id)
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

    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            var sincePerf = 0L
            while (isActive) {
                delay(pollMs)
                val id = _state.value.routerId
                fetchOverview(id)
                sincePerf += pollMs
                if (sincePerf >= perfEveryMs) {
                    sincePerf = 0
                    fetchPerf(id)
                }
            }
        }
    }

    fun stopPolling() {
        pollJob?.cancel()
        pollJob = null
    }

    private suspend fun fetchOverview(id: String?) {
        val r = apiResult { live.overview(id) }
        _state.update { cur ->
            if (cur.routerId != id) return@update cur
            r.fold(
                { o -> cur.copy(overview = Loadable.Ready(o), refreshing = false, staleError = null) },
                { e ->
                    if (cur.overview is Loadable.Ready) cur.copy(refreshing = false, staleError = e.userMessage())
                    else cur.copy(overview = Loadable.Failed(e.userMessage()), refreshing = false)
                },
            )
        }
    }

    private suspend fun fetchPerf(id: String?) {
        val list = (routers.value as? Loadable.Ready)?.value ?: return
        val scope = homeScope(list, id)
        // Only reachable routers are asked; each failure just leaves that router out of this refresh.
        val answers: Map<String, Qoe> = coroutineScope {
            reachableRouters(scope).map { s -> async { s.key to apiResult { sites.qoe(s.key, "24h") }.getOrNull() } }.awaitAll()
        }.mapNotNull { (k, q) -> q?.let { k to it } }.toMap()
        val perf = networkPerf(scope, answers)
        _state.update { cur -> if (cur.routerId != id) cur else cur.copy(perf = Loadable.Ready(perf)) }
    }
}

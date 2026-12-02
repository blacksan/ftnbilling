package ke.co.ftw.ftnadmin.ui.network

import ke.co.ftw.ftnadmin.data.routers.ROUTER_REQUEST_PARALLELISM
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.data.routers.RouterLive
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.domain.network.reachableRouters
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

/**
 * Live numbers for the Network > Routers cards: each run reloads the router list ([reloadRouters], so the pills and which
 * routers are asked are current), then asks `GET /routers/{id}/live` for each online router, at most
 * [ROUTER_REQUEST_PARALLELISM] at once. Runs only between [startPolling] and [stopPolling]
 * (while the Routers sub-tab is on screen).
 */
class RouterCardsViewModel(
    private val repo: RouterLiveRepository,
    private val reloadRouters: suspend () -> Result<List<Site>>,
    private val pollMs: Long = 15_000,
) : ViewModel() {
    private val _live = MutableStateFlow<Map<String, RouterLive>>(emptyMap())
    val live: StateFlow<Map<String, RouterLive>> = _live.asStateFlow()
    private var pollJob: Job? = null
    private var runJob: Job? = null
    private val permits = Semaphore(ROUTER_REQUEST_PARALLELISM)

    /** Fetches at once, then every [pollMs]. */
    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (isActive) {
                launchRun().join()
                delay(pollMs)
            }
        }
    }

    fun stopPolling() {
        pollJob?.cancel()
        pollJob = null
        runJob?.cancel()
        runJob = null
    }

    fun refresh() {
        launchRun()
    }

    /** One run at a time: a new one cancels the one in flight. */
    private fun launchRun(): Job {
        runJob?.cancel()
        return viewModelScope.launch { fetch() }.also { runJob = it }
    }

    private suspend fun fetch() {
        val list = reloadRouters().getOrNull() ?: return
        val got = coroutineScope {
            reachableRouters(list).map { s -> async { s.key to permits.withPermit { apiResult { repo.live(s.key) }.getOrNull() } } }.awaitAll()
        }
        // A router that did not answer this time keeps no stale numbers.
        _live.value = got.mapNotNull { (k, l) -> l?.let { k to it } }.toMap()
    }
}

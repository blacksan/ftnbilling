package ke.co.ftw.ftnadmin.ui.routers

import ke.co.ftw.ftnadmin.domain.network.Period
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.domain.network.UptimeHistory
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.domain.network.isMissingEndpoint
import ke.co.ftw.ftnadmin.domain.network.toHistory
import ke.co.ftw.ftnadmin.core.result.userMessage
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class RouterUptimeUiState(
    val period: Period = Period.Today,
    /** Ready(null) means the server has no history to draw (no API yet, or the monitor is off). */
    val history: Loadable<UptimeHistory?> = Loadable.Loading,
)

/**
 * The router page's uptime chart: `GET /routers/{id}/availability?period=` for Today, 7 days or 30 days. One request at a
 * time (a new period or refresh cancels the one in flight); a 404 from a server without the API means "no history".
 */
class RouterUptimeViewModel(
    private val routerId: String,
    private val load: suspend (routerId: String, period: String) -> Availability,
) : ViewModel() {
    private val _state = MutableStateFlow(RouterUptimeUiState())
    val state: StateFlow<RouterUptimeUiState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        fetch()
    }

    fun setPeriod(p: Period) {
        if (p == _state.value.period) return
        _state.update { it.copy(period = p, history = Loadable.Loading) }
        fetch()
    }

    fun refresh() = fetch()

    private fun fetch() {
        job?.cancel()
        val period = _state.value.period
        job = viewModelScope.launch {
            val r = apiResult { load(routerId, period.availabilityWire) }
            _state.update { cur ->
                if (cur.period != period) return@update cur
                r.fold(
                    { a -> cur.copy(history = Loadable.Ready(a.toHistory())) },
                    { e ->
                        when {
                            e.isMissingEndpoint() -> cur.copy(history = Loadable.Ready(null))
                            // Keep a chart already shown; otherwise say what failed (with Retry), never spin.
                            (cur.history as? Loadable.Ready)?.value != null -> cur
                            else -> cur.copy(history = Loadable.Failed(e.userMessage()))
                        }
                    },
                )
            }
        }
    }
}

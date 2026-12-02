package ke.co.ftw.ftnadmin.ui.network

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import ke.co.ftw.ftnadmin.data.routers.RouterLive
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.data.routers.RouterSystem
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.TintedIcon
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.ui.designsystem.chart.bpsToMbps
import ke.co.ftw.ftnadmin.ui.designsystem.chart.formatMbps
import ke.co.ftw.ftnadmin.ui.common.formatUptime
import ke.co.ftw.ftnadmin.domain.network.reachableRouters
import ke.co.ftw.ftnadmin.ui.designsystem.component.tileColors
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

/** "RB5009 · RouterOS 7.16": the board (or model) and the RouterOS version, leaving out what is unknown. */
fun routerModelLine(s: RouterSystem): String = listOfNotNull(
    s.board.ifBlank { s.model }.takeIf { it.isNotBlank() },
    s.version.takeIf { it.isNotBlank() }?.let { "RouterOS $it" },
).joinToString(" · ")

/** "22 houses · up 12d 4h": houses from the router list; uptime only when the router answered. */
fun routerFootLine(site: Site, live: RouterLive?): String = listOfNotNull(
    "${site.accounts.total} ${if (site.accounts.total == 1) "house" else "houses"}",
    live?.takeIf { site.online && it.system.uptimeS > 0 }?.let { "up ${formatUptime(it.system.uptimeS)}" },
).joinToString(" · ")

/**
 * Live numbers for the Network > Routers cards: each run reloads the router list ([reloadRouters], so the pills and which
 * routers are asked are current), then asks `GET /routers/{id}/live` for each online router, at most
 * [ke.co.ftw.ftnadmin.ui.home.ROUTER_REQUEST_PARALLELISM] at once. Runs only between [startPolling] and [stopPolling]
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
    private val permits = Semaphore(ke.co.ftw.ftnadmin.ui.home.ROUTER_REQUEST_PARALLELISM)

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

/** A router card of Network > Routers (mock-up v2): icon, name, model line, status pill, down/up now, houses and uptime. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RouterCard(site: Site, live: RouterLive?, onClick: () -> Unit) {
    val s = MaterialTheme.colorScheme
    val gold = s.secondary
    val down = live?.takeIf { site.online }?.wan?.downBps
    val up = live?.takeIf { site.online }?.wan?.upBps
    val model = live?.let { routerModelLine(it.system) }.orEmpty()
    val foot = routerFootLine(site, live)
    val state = if (site.online) "Online" else "Offline"
    val desc = listOfNotNull(
        site.label, model.ifBlank { null }, state,
        down?.let { "download ${formatMbps(bpsToMbps(it))} Mbps" }, up?.let { "upload ${formatMbps(bpsToMbps(it))} Mbps" }, foot,
    ).joinToString(", ")
    Card(onClick = onClick, modifier = Modifier.fillMaxWidth().semantics(mergeDescendants = true) { contentDescription = desc }) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                TintedIcon(OdinIcons.Router, if (site.online) s.primary else s.error)
                Column(Modifier.weight(1f)) {
                    Text(site.label, style = MaterialTheme.typography.titleMedium, color = s.onSurface, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (model.isNotBlank()) {
                        Text(model, style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
                StatusChip(state, if (site.online) Tone.Good else Tone.Bad)
            }
            FlowRow(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(16.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(speed("↓", down, s.primary), style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant)
                Text(speed("↑", up, gold), style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant)
                Text(foot, style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun speed(arrow: String, bps: Long?, color: androidx.compose.ui.graphics.Color) = buildAnnotatedString {
    withStyle(SpanStyle(color = color, fontWeight = MaterialTheme.typography.titleSmall.fontWeight, fontSize = MaterialTheme.typography.titleSmall.fontSize)) {
        append("$arrow ${bps?.let { formatMbps(bpsToMbps(it)) } ?: "—"}")
    }
    append(" Mbps")
}


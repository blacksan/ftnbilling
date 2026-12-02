package ke.co.ftw.ftnadmin.ui.routers

import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.data.routers.RouterLive
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardTone
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.OverlineLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.RingStatCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.chart.ThroughputChart
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.ui.common.formatPct
import ke.co.ftw.ftnadmin.ui.common.formatUptime
import ke.co.ftw.ftnadmin.ui.common.parseInstant
import ke.co.ftw.ftnadmin.ui.designsystem.chart.sampleTimes
import ke.co.ftw.ftnadmin.ui.common.splitBps
import ke.co.ftw.ftnadmin.ui.designsystem.component.tileColors
import ke.co.ftw.ftnadmin.core.result.vmFactory
import kotlinx.coroutines.flow.MutableStateFlow
import java.util.Locale

private const val MIB = 1024L * 1024L
private const val LARGE_FONT_SCALE = 1.3f

/**
 * The router's live monitor on its page (moved from Home in the second redesign): status pills, the throughput hero, CPU and
 * memory rings, and the tiles (houses, revenue, expiring, tunnel, uptime, RouterOS, ONTs, alerts). Polls while on screen.
 */
@Composable
fun RouterLivePanel(routerId: String, modifier: Modifier = Modifier, onAlerts: (() -> Unit)? = null) {
    val container = LocalContainer.current
    val vm: RouterLiveViewModel = viewModel(
        key = "router-live-$routerId",
        factory = vmFactory { RouterLiveViewModel(container.routerLive, MutableStateFlow(routerId)) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(vm) {
        vm.startPolling()
        onPauseOrDispose { vm.stopPolling() }
    }
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        OverlineLabel(stringResource(R.string.ui_live), Modifier.padding(start = 4.dp))
        when (val l = ui.live) {
            Loadable.Loading -> Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
            is Loadable.Failed -> Text(l.message, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            is Loadable.Ready -> LiveCards(l.value, ui, onAlerts)
        }
    }
}

@Composable
private fun LiveCards(l: RouterLive, ui: RouterLiveUiState, onAlerts: (() -> Unit)?) {
    val stacked = LocalDensity.current.fontScale >= LARGE_FONT_SCALE
    ChipRow(horizontalPadding = 0.dp) {
        StatusChip(if (l.reachable) stringResource(R.string.ui_router_online) else stringResource(R.string.ui_router_unreachable), if (l.reachable) Tone.Good else Tone.Bad)
        StatusChip(if (l.provision.inSync) stringResource(R.string.in_sync) else "${l.provision.drift} drifted", if (l.provision.inSync) Tone.Good else Tone.Warn)
        if (l.provision.pendingOps > 0) StatusChip("${l.provision.pendingOps} queued", Tone.Neutral)
    }
    if (!l.reachable) {
        Text(
            stringResource(R.string.ui_showing_the_last_numbers_the_server),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
    }
    ui.staleError?.let { Text("Could not refresh: $it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
    if (l.provision.lastError.isNotBlank()) {
        Text(l.provision.lastError, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
    }
    ThroughputHero(l)
    val tiles = listOf<@Composable (Modifier) -> Unit>(
        { m ->
            RingStatCard(
                "CPU", l.system.cpuLoadPct, formatPct(l.system.cpuLoadPct), m,
                sub = if (l.system.cpuCount > 0) "${l.system.cpuCount} cores" else "",
                color = if (l.system.cpuLoadPct >= 85) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
                spark = ui.cpuHistory,
            )
        },
        { m ->
            RingStatCard(
                "Memory", l.system.memPct, formatPct(l.system.memPct), m,
                sub = if (l.system.memTotalBytes > 0) "${l.system.memUsedBytes / MIB} of ${l.system.memTotalBytes / MIB} MiB" else "",
                color = if (l.system.memPct >= 90) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.secondary,
                spark = ui.memHistory,
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_online_houses), l.flats.online.toString(), m, unit = "of ${l.flats.total}",
                sub = "${l.flats.active} active, ${l.flats.expired} expired", tone = CardTone.Teal, spark = ui.onlineHistory,
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_revenue_today), formatKes(l.revenue.todayKes).removePrefix("KES "), m, unit = "KES",
                sub = "Month ${formatKes(l.revenue.monthKes)}", tone = CardTone.Feature,
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_expiring_soon), l.flats.expiring7d.toString(), m, unit = "in 7 days",
                sub = "${l.flats.suspended} suspended", tone = if (l.flats.expiring7d > 0) CardTone.Warn else CardTone.Neutral,
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_tunnel), l.tunnel.rttMs?.let { formatPct(it) } ?: "-", m,
                unit = if (l.tunnel.rttMs != null) "ms" else "",
                sub = listOfNotNull(
                    l.tunnel.handshakeAgeS?.let { "handshake $it s ago" },
                    l.tunnel.lossPct?.let { "loss ${formatPct(it)}%" },
                ).joinToString(", "),
                tone = CardTone.Info,
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_uptime), formatUptime(l.system.uptimeS), m,
                sub = l.system.tempC?.let { String.format(Locale.US, "%.0f \u00B0C", it) }.orEmpty(),
            )
        },
        { m ->
            StatCard(
                stringResource(R.string.ui_routeros), l.system.version.ifBlank { "-" }, m,
                sub = listOf(l.system.board, l.system.model).filter { it.isNotBlank() }.distinct().joinToString(" "),
            )
        },
        { m -> StatCard(stringResource(R.string.ui_onts), l.equipment.ont.toString(), m, unit = "on ${l.equipment.olt} OLT", sub = "${l.ontsBound} bound", tone = CardTone.Teal) },
        { m ->
            StatCard(
                stringResource(R.string.alerts), l.openAlerts.toString(), m, unit = "open",
                sub = if (l.unregisteredOnline > 0) "${l.unregisteredOnline} new devices online" else "",
                tone = if (l.openAlerts > 0) CardTone.Bad else CardTone.Neutral,
                onClick = onAlerts,
            )
        },
    )
    // Two tiles a row, one a row when the text is scaled up. (No intrinsic sizing: the tiles' auto-sized numbers do not support it.)
    tiles.chunked(if (stacked) 1 else 2).forEach { row ->
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            row.forEach { tile -> tile(Modifier.weight(1f).heightIn(min = 112.dp)) }
            if (row.size == 1 && !stacked) androidx.compose.foundation.layout.Spacer(Modifier.weight(1f))
        }
    }
    Text("Updated ${ageText(l.generatedAt)}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

/**
 * Hero card of a router (mock-up Home): the download figure large, upload beside it, the WAN state pill, the download curve
 * with the upload as a dotted line, and the WAN interface and use under it.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ThroughputHero(l: RouterLive) {
    val down = splitBps(l.wan.downBps)
    val up = splitBps(l.wan.upBps)
    val wanText = if (l.wan.running) "WAN up" else "WAN down"
    val wanLine = buildString {
        if (l.wan.iface.isNotBlank()) append(l.wan.iface).append(", ")
        append(formatPct(l.wan.utilPct)).append("% used")
        if (l.wan.capMbps > 0) append(" of ").append(l.wan.capMbps).append(" Mbps")
    }
    val desc = "Throughput, down ${down.first} ${down.second}, up ${up.first} ${up.second}, $wanText, $wanLine"
    Card(Modifier.fillMaxWidth().semantics(mergeDescendants = true) { contentDescription = desc }) {
        Column(Modifier.padding(start = 16.dp, end = 16.dp, top = 18.dp, bottom = 14.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                OverlineLabel(stringResource(R.string.ui_throughput), Modifier.weight(1f))
                StatusChip(wanText, if (l.wan.running) Tone.Good else Tone.Bad)
            }
            FlowRow(
                Modifier.padding(top = 6.dp, bottom = 10.dp),
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                verticalArrangement = Arrangement.Bottom,
            ) {
                Row(verticalAlignment = Alignment.Bottom) {
                    Text(down.first, style = MaterialTheme.typography.displayLarge, color = MaterialTheme.colorScheme.onSurface, maxLines = 1)
                    Text(
                        down.second,
                        style = MaterialTheme.typography.titleSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 4.dp, bottom = 6.dp),
                    )
                }
                Row(Modifier.padding(bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.ArrowUpward, contentDescription = null, tint = MaterialTheme.colorScheme.secondary, modifier = Modifier.size(16.dp))
                    Text(
                        "${up.first} ${up.second}",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 4.dp),
                    )
                }
            }
            ThroughputChart(
                downBps = l.throughput.downBps,
                upBps = l.throughput.upBps,
                // The series ends at the snapshot time, one sample every step_s seconds.
                times = parseInstant(l.generatedAt)?.let { end -> sampleTimes(l.throughput.downBps.size, end, l.throughput.stepS) }.orEmpty(),
                stepS = l.throughput.stepS,
            )
            Text(
                wanLine,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 8.dp),
            )
        }
    }
}


package ke.co.ftw.ftnadmin.ui.home

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.common.onlineStateRes
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.RouterLive
import ke.co.ftw.ftnadmin.data.sites.SetupState
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.ui.common.CardTone
import ke.co.ftw.ftnadmin.ui.common.CenteredLoading
import ke.co.ftw.ftnadmin.ui.common.ChipRow
import ke.co.ftw.ftnadmin.ui.common.ErrorState
import ke.co.ftw.ftnadmin.ui.common.Loadable
import ke.co.ftw.ftnadmin.ui.common.LocalContainer
import ke.co.ftw.ftnadmin.ui.common.OverlineLabel
import ke.co.ftw.ftnadmin.ui.common.RingStatCard
import ke.co.ftw.ftnadmin.ui.common.ThroughputChart
import ke.co.ftw.ftnadmin.ui.common.parseInstant
import ke.co.ftw.ftnadmin.ui.common.sampleTimes
import ke.co.ftw.ftnadmin.ui.common.StatCard
import ke.co.ftw.ftnadmin.ui.common.StatusChip
import ke.co.ftw.ftnadmin.ui.common.StatusDot
import ke.co.ftw.ftnadmin.ui.common.TabScaffold
import ke.co.ftw.ftnadmin.ui.common.Tone
import ke.co.ftw.ftnadmin.ui.common.color
import ke.co.ftw.ftnadmin.ui.common.formatAge
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.ui.common.formatPct
import ke.co.ftw.ftnadmin.ui.common.formatUptime
import ke.co.ftw.ftnadmin.ui.common.splitBps
import ke.co.ftw.ftnadmin.ui.common.tileColors
import ke.co.ftw.ftnadmin.ui.common.vmFactory
import ke.co.ftw.ftnadmin.ui.update.UpdateCard
import java.util.Locale

private const val LARGE_FONT_SCALE = 1.3f
private val CARD_MIN_HEIGHT = 112.dp

/** Pill text and tone for the fleet: green only when every router is online. */
internal fun networkStatus(online: Int, total: Int): Pair<String, Tone> = when {
    total == 0 -> "No routers yet" to Tone.Neutral
    online >= total -> "All $total routers online" to Tone.Good
    online == 0 -> "0 of $total routers online" to Tone.Bad
    else -> "$online of $total routers online" to Tone.Bad
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    user: UserInfo,
    onAlerts: () -> Unit,
    onSetup: (String) -> Unit,
    onRouter: (String) -> Unit,
    onExpiring: () -> Unit,
    onNewDevices: () -> Unit,
    onUnmatchedPayments: () -> Unit,
) {
    val container = LocalContainer.current
    val vm: HomeViewModel = viewModel(factory = vmFactory { HomeViewModel(container.routerLive, container.routerContext.selection) })
    val ui by vm.state.collectAsStateWithLifecycle()
    val update by container.updates.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(vm) {
        vm.startPolling()
        onPauseOrDispose { vm.stopPolling() }
    }
    // One column when text is scaled up, so numbers and labels are never squeezed.
    val columns = if (LocalDensity.current.fontScale >= LARGE_FONT_SCALE) 1 else 2

    TabScaffold(title = "Home", onAlerts = onAlerts) { inner ->
        val id = ui.routerId
        if (id != null) {
            when (val l = ui.live) {
                Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
                is Loadable.Failed -> ErrorState(l.message, vm::retry, Modifier.padding(inner))
                is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, Modifier.padding(inner).fillMaxSize()) {
                    CardGrid(columns) {
                        if (update.available != null) full { UpdateCard(update, container.updates) }
                        routerCards(l.value, ui, onAlerts, onExpiring, onSetup = { onSetup(id) })
                    }
                }
            }
        } else {
            when (val o = ui.overview) {
                Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
                is Loadable.Failed -> ErrorState(o.message, vm::retry, Modifier.padding(inner))
                is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, Modifier.padding(inner).fillMaxSize()) {
                    val routers by container.routerContext.routers.collectAsStateWithLifecycle()
                    CardGrid(columns) {
                        if (update.available != null) full { UpdateCard(update, container.updates) }
                        fleetCards(
                            o.value,
                            ui.staleError,
                            (routers as? Loadable.Ready)?.value.orEmpty(),
                            onPick = { container.routerContext.select(it) },
                            onOpen = onRouter,
                            onNewDevices = onNewDevices,
                            onUnmatched = onUnmatchedPayments,
                            onAlerts = onAlerts,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun CardGrid(columns: Int, content: LazyGridScope.() -> Unit) {
    LazyVerticalGrid(
        columns = GridCells.Fixed(columns),
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
        content = content,
    )
}

private fun LazyGridScope.full(content: @Composable () -> Unit) {
    item(span = { GridItemSpan(maxLineSpan) }) { content() }
}

private fun LazyGridScope.card(content: @Composable () -> Unit) {
    item { content() }
}

private val Cardmod = Modifier.fillMaxWidth().heightIn(min = CARD_MIN_HEIGHT)

private fun LazyGridScope.routerCards(
    l: RouterLive,
    ui: HomeUiState,
    onAlerts: () -> Unit,
    onExpiring: () -> Unit,
    onSetup: () -> Unit,
) {
    full {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            ChipRow(horizontalPadding = 0.dp) {
                StatusChip(if (l.reachable) "Router online" else "Router unreachable", if (l.reachable) Tone.Good else Tone.Bad)
                StatusChip(if (l.provision.inSync) "In sync" else "${l.provision.drift} drifted", if (l.provision.inSync) Tone.Good else Tone.Warn)
                if (l.provision.pendingOps > 0) StatusChip("${l.provision.pendingOps} queued", Tone.Neutral)
            }
            if (!l.reachable) {
                Text(
                    "Showing the last numbers the server had. They update when the router is back.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            ui.staleError?.let {
                Text("Could not refresh: $it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            }
            if (l.provision.lastError.isNotBlank()) {
                Text(l.provision.lastError, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            }
        }
    }
    if (l.setupState.isNotBlank() && l.setupState != SetupState.READY) {
        full {
            StatCard(
                label = "Setup",
                value = SetupState.label(l.setupState),
                sub = "Tap to see the setup steps.",
                tone = CardTone.Info,
                onClick = onSetup,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    full { ThroughputHero(l) }
    card {
        RingStatCard(
            "CPU", l.system.cpuLoadPct, formatPct(l.system.cpuLoadPct), Cardmod,
            sub = if (l.system.cpuCount > 0) "${l.system.cpuCount} cores" else "",
            color = if (l.system.cpuLoadPct >= 85) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
            spark = ui.cpuHistory,
        )
    }
    card {
        RingStatCard(
            "Memory", l.system.memPct, formatPct(l.system.memPct), Cardmod,
            sub = if (l.system.memTotalBytes > 0) "${l.system.memUsedBytes / MIB} of ${l.system.memTotalBytes / MIB} MiB" else "",
            color = if (l.system.memPct >= 90) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.secondary,
            spark = ui.memHistory,
        )
    }
    card {
        StatCard(
            "Online houses", l.flats.online.toString(), Cardmod,
            unit = "of ${l.flats.total}",
            sub = "${l.flats.active} active, ${l.flats.expired} expired",
            tone = CardTone.Teal,
            spark = ui.onlineHistory,
        )
    }
    card {
        StatCard(
            "Revenue today", formatKes(l.revenue.todayKes).removePrefix("KES "), Cardmod,
            unit = "KES",
            sub = "Month ${formatKes(l.revenue.monthKes)}",
            tone = CardTone.Feature,
        )
    }
    card {
        StatCard(
            "Expiring soon", l.flats.expiring7d.toString(), Cardmod,
            unit = "in 7 days",
            sub = "${l.flats.suspended} suspended",
            tone = if (l.flats.expiring7d > 0) CardTone.Warn else CardTone.Neutral,
            onClick = onExpiring,
        )
    }
    card {
        StatCard(
            "Tunnel", l.tunnel.rttMs?.let { formatPct(it) } ?: "-", Cardmod,
            unit = if (l.tunnel.rttMs != null) "ms" else "",
            sub = listOfNotNull(
                l.tunnel.handshakeAgeS?.let { "handshake $it s ago" },
                l.tunnel.lossPct?.let { "loss ${formatPct(it)}%" },
            ).joinToString(", "),
            tone = CardTone.Info,
        )
    }
    card {
        StatCard(
            "Uptime", formatUptime(l.system.uptimeS), Cardmod,
            sub = l.system.tempC?.let { String.format(Locale.US, "%.0f \u00B0C", it) }.orEmpty(),
            tone = CardTone.Neutral,
        )
    }
    card {
        StatCard(
            "RouterOS", l.system.version.ifBlank { "-" }, Cardmod,
            sub = listOf(l.system.board, l.system.model).filter { it.isNotBlank() }.distinct().joinToString(" "),
            tone = CardTone.Neutral,
        )
    }
    card {
        StatCard(
            "ONTs", l.equipment.ont.toString(), Cardmod,
            unit = "on ${l.equipment.olt} OLT",
            sub = "${l.ontsBound} bound",
            tone = CardTone.Teal,
        )
    }
    card {
        StatCard(
            "Alerts", l.openAlerts.toString(), Cardmod,
            unit = "open",
            sub = if (l.unregisteredOnline > 0) "${l.unregisteredOnline} new devices online" else "",
            tone = if (l.openAlerts > 0) CardTone.Bad else CardTone.Neutral,
            onClick = onAlerts,
        )
    }
    full {
        Text(
            "Updated ${formatAge(l.generatedAt)}",
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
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
    Card(Modifier.fillMaxWidth().semantics(mergeDescendants = true) { contentDescription = desc }, colors = tileColors()) {
        Column(Modifier.padding(start = 16.dp, end = 16.dp, top = 18.dp, bottom = 14.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                OverlineLabel("Throughput", Modifier.weight(1f))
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

private const val MIB = 1024L * 1024L

private fun LazyGridScope.fleetCards(
    o: Overview,
    staleError: String?,
    routers: List<Site>,
    onPick: (String) -> Unit,
    onOpen: (String) -> Unit,
    onNewDevices: () -> Unit,
    onUnmatched: () -> Unit,
    onAlerts: () -> Unit,
) {
    val (statusText, statusTone) = networkStatus(o.routers.online, o.routers.total)
    full {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            ChipRow(horizontalPadding = 0.dp) { StatusChip(statusText, statusTone) }
            staleError?.let { Text("Could not refresh: $it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        }
    }
    card {
        StatCard(
            "Revenue today", formatKes(o.revenue.todayKes).removePrefix("KES "), Cardmod,
            unit = "KES",
            sub = "Yesterday ${formatKes(o.revenue.yesterdayKes)}",
            tone = CardTone.Feature,
            spark = o.revenue.spark7d.map { it.toDouble() },
        )
    }
    card {
        StatCard("Month revenue", formatKes(o.revenue.monthKes).removePrefix("KES "), Cardmod, unit = "KES", tone = CardTone.Good)
    }
    card { StatCard("Active", o.active.toString(), Cardmod, unit = "houses", tone = CardTone.Brand) }
    card { StatCard("Online now", o.onlineNow.toString(), Cardmod, unit = "devices", tone = CardTone.Teal) }
    card {
        StatCard(
            "Routers online", "${o.routers.online}", Cardmod,
            unit = "of ${o.routers.total}",
            tone = if (o.routers.total > 0 && o.routers.online >= o.routers.total) CardTone.Good else CardTone.Bad,
        )
    }
    card {
        StatCard(
            "Expiring soon", o.health.expiring7d.toString(), Cardmod,
            unit = "in 7 days",
            sub = "${o.health.atRisk} at risk, ${o.health.churned} churned",
            tone = if (o.health.expiring7d > 0) CardTone.Warn else CardTone.Neutral,
        )
    }
    if (o.next.isNotEmpty()) {
        full { SectionTitle("Needs attention") }
        full {
            Card(Modifier.fillMaxWidth(), colors = tileColors()) {
                Column(Modifier.padding(horizontal = 16.dp, vertical = 2.dp)) {
                    o.next.forEachIndexed { i, n ->
                        val action: (() -> Unit)? = when {
                            n.kind.contains("device") -> onNewDevices
                            n.kind.contains("unmatched") || n.kind.contains("payment") -> onUnmatched
                            n.kind.contains("alert") -> onAlerts
                            else -> null
                        }
                        if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        AttentionRow(n.text.ifBlank { n.kind }, n.count, if (n.count > 0) Tone.Warn else Tone.Neutral, action)
                    }
                }
            }
        }
    }
    if (routers.isNotEmpty()) {
        full { SectionTitle("Routers") }
        routers.forEach { r -> full { RouterRow(r, onClick = { onPick(r.key) }, onOpen = { onOpen(r.key) }) } }
    }
    if (o.busiestRouters.isNotEmpty()) {
        full { SectionTitle("Busiest right now") }
        o.busiestRouters.forEach { b ->
            val down = splitBps(b.downBps)
            full {
                StatCard(
                    b.name.ifBlank { b.routerId }, down.first, Modifier.fillMaxWidth(),
                    unit = down.second,
                    sub = "${formatPct(b.utilPct)}% of uplink, ${b.online} houses online",
                    tone = CardTone.Info,
                    onClick = { onPick(b.routerId) },
                )
            }
        }
    }
}

@Composable
private fun SectionTitle(text: String) {
    OverlineLabel(text, Modifier.padding(start = 4.dp, top = 8.dp))
}

/** One "needs attention" line: a tone dot, the sentence, its count and a chevron when it opens something. */
@Composable
private fun AttentionRow(text: String, count: Int, tone: Tone, onClick: (() -> Unit)?) {
    val clickable = if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).then(clickable).semantics(mergeDescendants = true) {}.padding(vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.size(8.dp).background(tone.color(), CircleShape))
        Text(text, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface, maxLines = 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
        Text(count.toString(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
        if (onClick != null) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun RouterRow(r: Site, onClick: () -> Unit, onOpen: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
        colors = tileColors(),
    ) {
        Row(Modifier.padding(start = 16.dp, end = 8.dp, top = 14.dp, bottom = 14.dp).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            StatusDot(r.online, size = 10.dp, describe = false)
            Column(Modifier.weight(1f)) {
                Text(r.label, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                // The state in words as well as the dot's colour.
                Text(stringResource(onlineStateRes(r.online)), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(
                    "${r.accounts.active} active, ${r.accounts.total} houses" + if (r.openAlerts > 0) ", ${r.openAlerts} alerts" else "",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2,
                )
            }
            TextButton(onClick = onOpen) { Text(stringResource(R.string.details), maxLines = 1) }
        }
    }
}

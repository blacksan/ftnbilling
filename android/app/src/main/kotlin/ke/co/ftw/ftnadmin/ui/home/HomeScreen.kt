package ke.co.ftw.ftnadmin.ui.home

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.data.routers.NextItem
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.OverviewRevenue
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.QoeSeries
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.WanStats
import ke.co.ftw.ftnadmin.domain.network.BUCKET_S
import ke.co.ftw.ftnadmin.ui.designsystem.chart.SERVER_ZONE
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import ke.co.ftw.ftnadmin.domain.network.Inclusion
import ke.co.ftw.ftnadmin.ui.designsystem.chart.LatencyChart
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.OverlineLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.components.TabScaffold
import ke.co.ftw.ftnadmin.ui.designsystem.chart.ThroughputChart
import ke.co.ftw.ftnadmin.ui.designsystem.chart.UptimeChart
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.ui.designsystem.component.color
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.core.util.formatMbps
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import ke.co.ftw.ftnadmin.ui.home.networkSummary
import ke.co.ftw.ftnadmin.ui.home.revenueSummary
import ke.co.ftw.ftnadmin.ui.designsystem.component.tileColors
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import ke.co.ftw.ftnadmin.ui.update.UpdateCard
import java.time.Instant
import java.util.Locale

private const val LARGE_FONT_SCALE = 1.3f

/** Pill text and tone for the fleet: green only when every router is online. */
internal fun networkStatus(online: Int, total: Int): Pair<String, Tone> = when {
    total == 0 -> "No routers yet" to Tone.Neutral
    online >= total -> "All $total routers online" to Tone.Good
    online == 0 -> "0 of $total routers online" to Tone.Bad
    else -> "$online of $total routers online" to Tone.Bad
}

/** What the Home rows open. */
data class HomeActions(
    val onNewDevices: () -> Unit = {},
    val onUnmatched: () -> Unit = {},
    val onAlerts: () -> Unit = {},
)

/**
 * Home (second redesign): two collapsible sections, Revenue (today and this month) and Network performance (throughput,
 * uptime and latency across the routers in scope), then Needs attention. The single router's live monitor moved to the
 * router page.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    user: UserInfo,
    onAlerts: () -> Unit,
    onNewDevices: () -> Unit,
    onUnmatchedPayments: () -> Unit,
) {
    val container = LocalContainer.current
    val vm: HomeViewModel = viewModel(
        factory = vmFactory {
            HomeViewModel(HomeSource.of(container.routerLive, container.sites, container.routerContext), container.routerContext.selection, container.settings)
        },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    val update by container.updates.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(vm) {
        vm.startPolling()
        onPauseOrDispose { vm.stopPolling() }
    }
    TabScaffold(title = stringResource(R.string.tab_home), onAlerts = onAlerts) { inner ->
        PullToRefreshBox(
            ui.refreshing,
            onRefresh = vm::refresh,
            modifier = Modifier.padding(inner).fillMaxSize(),
        ) {
            HomeContent(
                ui = ui,
                actions = HomeActions(onNewDevices = onNewDevices, onUnmatched = onUnmatchedPayments, onAlerts = onAlerts),
                onRevenueOpen = vm::setRevenueOpen,
                onNetworkOpen = vm::setNetworkOpen,
                onRetry = vm::retry,
                top = if (update.available != null) {
                    { UpdateCard(update, container.updates) }
                } else {
                    null
                },
            )
        }
    }
}

/** Stateless Home body (also drawn by the previews). */
@Composable
fun HomeContent(
    ui: HomeUiState,
    actions: HomeActions,
    onRevenueOpen: (Boolean) -> Unit,
    onNetworkOpen: (Boolean) -> Unit,
    onRetry: () -> Unit,
    top: (@Composable () -> Unit)? = null,
) {
    val overview = (ui.overview as? Loadable.Ready)?.value
    val perf = (ui.perf as? Loadable.Ready)?.value
    val all = ui.routerId == null
    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(ListGap),
    ) {
        if (top != null) item(key = "update") { top() }
        ui.staleError?.let { e ->
            item(key = "stale") { Text("Could not refresh: $e", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        }
        (ui.overview as? Loadable.Failed)?.let { f ->
            item(key = "failed") {
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(f.message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
                    Button(onClick = onRetry) { Text(stringResource(R.string.action_try_again)) }
                }
            }
        }

        item(key = "revenue-h") {
            SectionHeader(stringResource(R.string.ui_revenue), revenueSummary(overview?.revenue?.todayKes), ui.revenueOpen) { onRevenueOpen(!ui.revenueOpen) }
        }
        item(key = "revenue") {
            Section(ui.revenueOpen) {
                if (overview == null) Waiting() else RevenueCards(overview.revenue)
            }
        }

        item(key = "net-h") {
            SectionHeader(stringResource(R.string.ui_network_performance), networkSummary(perf?.nowDownBps, perf?.nowLatencyMs), ui.networkOpen) {
                onNetworkOpen(!ui.networkOpen)
            }
        }
        item(key = "net") {
            Section(ui.networkOpen) {
                if (perf == null) {
                    Waiting()
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        ThroughputCard(perf, all)
                        UptimeCard(perf, all)
                        LatencyCard(perf, all)
                    }
                }
            }
        }

        val next = overview?.next.orEmpty()
        if (next.isNotEmpty()) {
            item(key = "att-h") { AttentionHeader(next.size) }
            item(key = "att") { AttentionList(next, actions) }
        }
    }
}

/** Expand and collapse with the theme's motion scheme. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun Section(open: Boolean, content: @Composable () -> Unit) {
    val m = MaterialTheme.motionScheme
    AnimatedVisibility(
        visible = open,
        enter = expandVertically(m.defaultSpatialSpec()) + fadeIn(m.defaultEffectsSpec()),
        exit = shrinkVertically(m.defaultSpatialSpec()) + fadeOut(m.defaultEffectsSpec()),
    ) { content() }
}

/**
 * Section header: title, the one-line [summary] while collapsed, and a chevron that turns. The whole row is one 48 dp
 * button that says whether the section is expanded or collapsed.
 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun SectionHeader(title: String, summary: String, open: Boolean, onToggle: () -> Unit) {
    val turn by animateFloatAsState(if (open) 0f else -90f, MaterialTheme.motionScheme.defaultSpatialSpec(), label = "chevron")
    val state = stringResource(if (open) R.string.state_expanded else R.string.state_collapsed)
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(MaterialTheme.shapes.small)
            .clickable(role = Role.Button, onClick = onToggle)
            .semantics {
                stateDescription = state
                heading()
            }
            .padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(title, style = sectionTitleStyle(), color = MaterialTheme.colorScheme.onSurface, modifier = Modifier.weight(1f))
        if (!open && summary.isNotBlank()) {
            Text(summary, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
        }
        Icon(Icons.Default.KeyboardArrowDown, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.rotate(turn))
    }
}

@Composable
private fun sectionTitleStyle() = MaterialTheme.typography.titleLarge.copy(fontSize = 18.sp, lineHeight = 24.sp)

@Composable
private fun Waiting() {
    Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
}

/** Today and This month side by side with the same height (stacked when the text is scaled up). */
@Composable
private fun RevenueCards(r: OverviewRevenue) {
    val today: @Composable (Modifier) -> Unit = { m -> RevenueCard("Today", r.todayKes, "Yesterday ${formatKes(r.yesterdayKes)}", m) }
    // The overview has no previous-month total, so This month has no sub line.
    val month: @Composable (Modifier) -> Unit = { m -> RevenueCard("This month", r.monthKes, null, m) }
    if (LocalDensity.current.fontScale >= LARGE_FONT_SCALE) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            today(Modifier.fillMaxWidth())
            month(Modifier.fillMaxWidth())
        }
    } else {
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            today(Modifier.weight(1f).fillMaxHeight())
            month(Modifier.weight(1f).fillMaxHeight())
        }
    }
}

@Composable
private fun RevenueCard(label: String, kes: Long, sub: String?, modifier: Modifier) {
    val amount = formatKes(kes).removePrefix("KES ")
    val desc = listOfNotNull(label, "KES $amount", sub).joinToString(", ")
    OdinCard(modifier.heightIn(min = 112.dp).semantics(mergeDescendants = true) { contentDescription = desc }) {
        Column(Modifier.padding(16.dp)) {
            OverlineLabel(label)
            Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.Bottom) {
                Text(stringResource(R.string.ui_kes), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(end = 4.dp, bottom = 4.dp))
                Text(amount, style = MaterialTheme.typography.headlineLarge, color = MaterialTheme.colorScheme.secondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            if (sub != null) {
                Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp))
            }
        }
    }
}

/** A Network performance card: label row (with an optional pill), the inclusion note, then [content]. */
@Composable
private fun PerfCard(label: String, inclusion: Inclusion?, pill: (@Composable () -> Unit)? = null, content: @Composable () -> Unit) {
    OdinCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                OverlineLabel(label, Modifier.weight(1f))
                pill?.invoke()
            }
            inclusion?.note?.let { InclusionNote(it, inclusion.description) }
            content()
        }
    }
}

/** "3/4 routers in aggregate" with a small gold hazard triangle; TalkBack reads "Warning: 3 of 4 routers included". */
@Composable
private fun InclusionNote(text: String, description: String) {
    Row(
        Modifier.clearAndSetSemantics { contentDescription = description },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(OdinIcons.Warning, contentDescription = null, tint = AppTheme.extended.warning, modifier = Modifier.size(14.dp))
        Text(text, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun Muted(text: String) {
    Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
private fun BigFigure(value: String, unit: String, extra: String? = null) {
    Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.Bottom) {
            Text(value, style = MaterialTheme.typography.displaySmall, color = MaterialTheme.colorScheme.onSurface, maxLines = 1)
            Text(unit, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(start = 4.dp, bottom = 5.dp))
        }
        if (extra != null) {
            Text(extra, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(bottom = 5.dp))
        }
    }
}

@Composable
private fun ThroughputCard(p: NetworkPerf, all: Boolean) {
    PerfCard(if (all) "Throughput, all uplinks" else "Throughput, uplink", p.inclusion) {
        when {
            p.visible == 0 -> Muted("No routers yet.")
            p.inclusion.none -> Muted("No routers reachable")
            else -> {
                BigFigure(
                    p.nowDownBps?.let { formatMbps(bpsToMbps(it)) } ?: "-",
                    "Mbps down",
                    p.nowUpBps?.let { "${formatMbps(bpsToMbps(it))} up" },
                )
                val t = p.aggregate.throughput
                if (t.size > 1) {
                    ThroughputChart(
                        downBps = t.map { it.downBps },
                        upBps = t.map { it.upBps },
                        times = p.aggregate.times,
                        plotHeight = 110.dp,
                        gapS = BUCKET_S,
                        zone = SERVER_ZONE,
                    )
                } else {
                    Muted("No samples yet today.")
                }
            }
        }
    }
}

@Composable
private fun UptimeCard(p: NetworkPerf, all: Boolean) {
    val h = p.uptime
    if (h != null) {
        // History from GET /availability: the server's up-now count, the day's overall share and the stepped chart.
        val tone = if (h.total > 0 && h.upNow >= h.total) Tone.Good else if (h.total == 0) Tone.Neutral else Tone.Bad
        PerfCard(
            if (all) "Uptime, all routers" else "Uptime",
            inclusion = null,
            pill = { if (h.total > 0) StatusChip("${h.upNow} of ${h.total} up", tone) },
        ) {
            BigFigure(h.overallPct?.let { String.format(Locale.US, "%.1f", it) } ?: "-", "% today")
            if (h.pct.size > 1) UptimeChart(h.times, h.pct, h.bucketS, overallPct = h.overallPct, end = h.end, plotHeight = 80.dp) else Muted("No samples yet today.")
        }
        return
    }
    val tone = if (p.visible > 0 && p.up >= p.visible) Tone.Good else if (p.visible == 0) Tone.Neutral else Tone.Bad
    PerfCard(
        if (all) "Uptime, all routers" else "Uptime",
        inclusion = null,
        pill = { if (p.visible > 0) StatusChip("${p.up} of ${p.visible} up", tone) },
    ) {
        if (p.visible == 0) {
            Muted("No routers yet.")
        } else {
            BigFigure(String.format(Locale.US, "%.0f", p.upPercent), "% up now")
            // No history from the server (older server without GET /availability, or the monitor off): the figure now only.
            Text(stringResource(R.string.ui_history_not_available_yet), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun LatencyCard(p: NetworkPerf, all: Boolean) {
    PerfCard(if (all) "Latency, average" else "Latency", p.inclusion) {
        when {
            p.visible == 0 -> Muted("No routers yet.")
            p.inclusion.none -> Muted("No routers reachable")
            else -> {
                BigFigure(p.nowLatencyMs?.let { String.format(Locale.US, "%.0f", it) } ?: "-", "ms")
                if (p.aggregate.latency.size > 1) LatencyChart(p.aggregate.latencyTimes, p.aggregate.latency.map { it.ms }, plotHeight = 80.dp, gapS = BUCKET_S) else Muted("No ping samples yet today.")
            }
        }
    }
}

@Composable
private fun AttentionHeader(count: Int) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(horizontal = 4.dp).semantics(mergeDescendants = true) { heading() },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(stringResource(R.string.olt_adopt_fail), style = sectionTitleStyle(), color = MaterialTheme.colorScheme.onSurface, modifier = Modifier.weight(1f))
        Text(count.toString(), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun AttentionList(next: List<NextItem>, actions: HomeActions) {
    OdinCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 2.dp)) {
            next.forEachIndexed { i, n ->
                val action: (() -> Unit)? = when {
                    n.kind.contains("device") -> actions.onNewDevices
                    n.kind.contains("unmatched") || n.kind.contains("payment") -> actions.onUnmatched
                    n.kind.contains("alert") -> actions.onAlerts
                    else -> null
                }
                if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                AttentionRow(n.text.ifBlank { n.kind }, n.count, if (n.count > 0) Tone.Warn else Tone.Neutral, action)
            }
        }
    }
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

// ---- previews (360 dp: open and folded, dark and light) ----

private fun previewState(open: Boolean): HomeUiState {
    val start = Instant.parse("2026-12-02T15:00:00Z")
    val n = 12
    fun qoe(scale: Long, rtt: Double) = Qoe(
        latencyMs = rtt,
        wan = WanStats(downBps = 84_200_000 / scale, upBps = 21_000_000 / scale),
        series = QoeSeries(
            t = (0 until n).map { start.plusSeconds(it * 1800L).toString() },
            downBps = (0 until n).map { (60_000_000L + it * 6_000_000L) / scale },
            upBps = (0 until n).map { (14_000_000L + it * 1_000_000L) / scale },
            rttMs = (0 until n).map { rtt + (it % 4) * 3.0 },
        ),
    )
    val sites = listOf(
        Site(id = "r1", name = "MGOneCentral", online = true),
        Site(id = "r2", name = "Riverside Court", online = true),
        Site(id = "r3", name = "Kileleshwa Flats", online = false),
    )
    val perf = networkPerf(sites, mapOf("r1" to qoe(1, 18.0), "r2" to qoe(4, 22.0)))
    return HomeUiState(
        overview = Loadable.Ready(
            Overview(
                revenue = OverviewRevenue(todayKes = 4_500, yesterdayKes = 6_000, monthKes = 61_500),
                next = listOf(NextItem(kind = "expiring", text = "2 houses end tomorrow", count = 2), NextItem(kind = "unmatched", text = "1 unmatched payment", count = 1)),
            ),
        ),
        perf = Loadable.Ready(perf),
        revenueOpen = open,
        networkOpen = open,
    )
}

@Composable
private fun HomePreview(dark: Boolean, open: Boolean) {
    AppTheme(darkTheme = dark) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            HomeContent(previewState(open), HomeActions(), onRevenueOpen = {}, onNetworkOpen = {}, onRetry = {})
        }
    }
}

@Preview(name = "Home, 360 dp, dark, open", widthDp = 360, heightDp = 1300)
@Composable
private fun HomeDarkOpenPreview() = HomePreview(dark = true, open = true)

@Preview(name = "Home, 360 dp, light, open", widthDp = 360, heightDp = 1300)
@Composable
private fun HomeLightOpenPreview() = HomePreview(dark = false, open = true)

@Preview(name = "Home, 360 dp, dark, folded", widthDp = 360, heightDp = 640)
@Composable
private fun HomeDarkFoldedPreview() = HomePreview(dark = true, open = false)

@Preview(name = "Home, 360 dp, light, folded", widthDp = 360, heightDp = 640)
@Composable
private fun HomeLightFoldedPreview() = HomePreview(dark = false, open = false)

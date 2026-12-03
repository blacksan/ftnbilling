package ke.co.ftw.ftnadmin.ui.home

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.core.util.formatMbps
import ke.co.ftw.ftnadmin.data.routers.NextItem
import ke.co.ftw.ftnadmin.data.routers.Overview
import ke.co.ftw.ftnadmin.data.routers.OverviewHealth
import ke.co.ftw.ftnadmin.data.routers.OverviewRevenue
import ke.co.ftw.ftnadmin.domain.Payment
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.QoeSeries
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.domain.WanStats
import ke.co.ftw.ftnadmin.domain.money.MonthRevenue
import ke.co.ftw.ftnadmin.domain.money.digest
import ke.co.ftw.ftnadmin.domain.money.lastMonths
import ke.co.ftw.ftnadmin.domain.network.UptimeHistory
import ke.co.ftw.ftnadmin.domain.network.networkPerf
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.ui.components.TabScaffold
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.SegmentedPills
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import ke.co.ftw.ftnadmin.ui.update.UpdateCard
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime

/** Font scale from which the half-width tiles stack one under the other on a phone. */
internal const val LARGE_FONT_SCALE = 1.3f

/** Width from which the Home cards go in two columns (tablets, unfolded foldables). */
private val TWO_COLUMNS = 600.dp

/** What the Home cards open. */
data class HomeActions(
    val onNewDevices: () -> Unit = {},
    val onUnmatched: () -> Unit = {},
    val onAlerts: () -> Unit = {},
    val onPayments: () -> Unit = {},
)

/** What the Home body calls back. */
data class HomeCallbacks(
    val onView: (HomeView) -> Unit = {},
    val onRange: (RevenueRange) -> Unit = {},
    val onRetry: () -> Unit = {},
)

/**
 * Home (third redesign, android/design V3 "bento"): the greeting, a Today / Money / Network switch, and the cards of the
 * picked view. Today: revenue, houses, routers, throughput, latency, what's next and today's payments. Money: revenue per
 * month, by plan, by method, and new subscribers per week. Network: throughput, uptime by hour, latency, houses online.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    user: UserInfo,
    onAlerts: () -> Unit,
    onNewDevices: () -> Unit,
    onUnmatchedPayments: () -> Unit,
    onPayments: () -> Unit,
) {
    val container = LocalContainer.current
    val vm: HomeViewModel = viewModel(
        factory = vmFactory {
            HomeViewModel(
                HomeSource.of(container.routerLive, container.sites, container.routerContext, container.payments, container.accounts),
                container.routerContext.selection,
            )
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
                name = firstName(user.username),
                actions = HomeActions(onNewDevices = onNewDevices, onUnmatched = onUnmatchedPayments, onAlerts = onAlerts, onPayments = onPayments),
                callbacks = HomeCallbacks(onView = vm::setView, onRange = vm::setRange, onRetry = vm::retry),
                top = if (update.available != null) {
                    { UpdateCard(update, container.updates) }
                } else {
                    null
                },
            )
        }
    }
}

/** Stateless Home body (also drawn by the previews). [hour] is the phone's local hour, for the greeting. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun HomeContent(
    ui: HomeUiState,
    name: String,
    actions: HomeActions,
    callbacks: HomeCallbacks,
    top: (@Composable () -> Unit)? = null,
    hour: Int = LocalTime.now().hour,
) {
    var nextOpen by rememberSaveable { mutableStateOf(false) }
    val spatial = MaterialTheme.motionScheme.defaultSpatialSpec<IntOffset>()
    val effects = MaterialTheme.motionScheme.defaultEffectsSpec<Float>()
    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(ListGap),
    ) {
        if (top != null) item(key = "update") { top() }
        ui.staleError?.let { e ->
            item(key = "stale") { Text(stringResource(R.string.home_could_not_refresh, e), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        }
        (ui.overview as? Loadable.Failed)?.let { f ->
            item(key = "failed") {
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(f.message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
                    Button(onClick = callbacks.onRetry) { Text(stringResource(R.string.action_try_again)) }
                }
            }
        }
        item(key = "greeting") {
            AnimatedContent(ui.view, transitionSpec = { fadeIn(effects) togetherWith fadeOut(effects) }, label = "greeting") { v ->
                Greeting(ui, v, name, hour)
            }
        }
        item(key = "views") {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                SegmentedPills(
                    options = listOf(stringResource(R.string.home_view_today), stringResource(R.string.home_view_money), stringResource(R.string.home_view_network)),
                    selected = ui.view.ordinal,
                    onSelect = { callbacks.onView(HomeView.entries[it]) },
                )
            }
        }
        item(key = "view") {
            AnimatedContent(
                ui.view,
                transitionSpec = {
                    // Slides a little in the direction of travel along the switch, with a fade.
                    val dir = if (targetState.ordinal > initialState.ordinal) 1 else -1
                    (slideInHorizontally(spatial) { it / 8 * dir } + fadeIn(effects)) togetherWith
                        (slideOutHorizontally(spatial) { -it / 8 * dir } + fadeOut(effects)) using SizeTransform(clip = false)
                },
                label = "view",
            ) { v ->
                BoxWithConstraints(Modifier.fillMaxWidth()) {
                    val wide = maxWidth >= TWO_COLUMNS
                    val stack = !wide && LocalDensity.current.fontScale >= LARGE_FONT_SCALE
                    val blocks = when (v) {
                        HomeView.Today -> todayBlocks(ui, actions, callbacks) { nextOpen = true }
                        HomeView.Money -> moneyBlocks(ui, callbacks)
                        HomeView.Network -> networkBlocks(ui, callbacks)
                    }
                    BlockGrid(blocks, wide, stack)
                }
            }
        }
    }
    val next = (ui.overview as? Loadable.Ready)?.value?.next.orEmpty()
    // A refresh that empties the list closes the sheet for good, so it cannot pop open by itself when items come back.
    LaunchedEffect(next.isEmpty()) { if (next.isEmpty()) nextOpen = false }
    if (nextOpen && next.isNotEmpty()) {
        NextSheet(next, actions) { nextOpen = false }
    }
}

/** The line over the switch: a greeting on Today, the month so far on Money, the routers and download now on Network. */
@Composable
private fun Greeting(ui: HomeUiState, view: HomeView, name: String, hour: Int) {
    val accent = MaterialTheme.colorScheme.primary
    val overview = (ui.overview as? Loadable.Ready)?.value
    val perf = (ui.perf as? Loadable.Ready)?.value
    val (lead, figure) = when (view) {
        HomeView.Today -> {
            val part = dayPart(hour)
            val line = if (name.isBlank()) {
                stringResource(
                    when (part) {
                        DayPart.Morning -> R.string.home_greeting_morning
                        DayPart.Afternoon -> R.string.home_greeting_afternoon
                        DayPart.Evening -> R.string.home_greeting_evening
                    },
                )
            } else {
                stringResource(
                    when (part) {
                        DayPart.Morning -> R.string.home_greeting_morning_name
                        DayPart.Afternoon -> R.string.home_greeting_afternoon_name
                        DayPart.Evening -> R.string.home_greeting_evening_name
                    },
                    name,
                )
            }
            line to null
        }
        HomeView.Money -> stringResource(R.string.home_month_so_far) to overview?.let { formatKes(it.revenue.monthKes) + "." }
        HomeView.Network -> {
            val line = when {
                perf == null -> stringResource(R.string.home_view_network)
                perf.visible == 0 -> stringResource(R.string.home_no_routers)
                perf.up >= perf.visible -> stringResource(R.string.home_all_routers_up)
                else -> stringResource(R.string.home_some_routers_up, perf.up, perf.visible)
            }
            line to perf?.nowDownBps?.let { stringResource(R.string.home_mbps_down, formatMbps(bpsToMbps(it))) }
        }
    }
    val text = buildAnnotatedString {
        append(lead)
        if (figure != null) {
            append(" ")
            withStyle(SpanStyle(color = accent)) { append(figure) }
        }
    }
    Text(
        text,
        style = MaterialTheme.typography.headlineSmall,
        color = MaterialTheme.colorScheme.onSurface,
        modifier = Modifier.fillMaxWidth().padding(start = 4.dp, top = 8.dp).semantics { heading() },
    )
}

/** One card of a view: full width, or half (two halves share a row and its height). */
internal class Block(val key: String, val half: Boolean, val content: @Composable (Modifier) -> Unit)

/**
 * Lays the [blocks] out: on a phone, a full block per row and two consecutive halves side by side with the same height
 * ([stack] puts them one under the other, for large font sizes); [wide] puts two units (a full block or a pair of halves)
 * per row, again at one height.
 */
@Composable
private fun BlockGrid(blocks: List<Block>, wide: Boolean, stack: Boolean) {
    val units = ArrayList<List<Block>>()
    var i = 0
    while (i < blocks.size) {
        val b = blocks[i]
        if (b.half && i + 1 < blocks.size && blocks[i + 1].half) {
            units += listOf(b, blocks[i + 1])
            i += 2
        } else {
            units += listOf(b)
            i++
        }
    }
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(ListGap)) {
        if (wide) {
            units.chunked(2).forEach { row ->
                Row(Modifier.fillMaxWidth().height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(ListGap)) {
                    row.forEach { u -> BlockUnit(u, Modifier.weight(1f).fillMaxHeight(), stack = false) }
                    if (row.size == 1) Box(Modifier.weight(1f))
                }
            }
        } else {
            units.forEach { u -> BlockUnit(u, Modifier.fillMaxWidth(), stack) }
        }
    }
}

@Composable
private fun BlockUnit(unit: List<Block>, modifier: Modifier, stack: Boolean) {
    if (unit.size == 1) {
        unit[0].content(modifier)
        return
    }
    if (stack) {
        Column(modifier, verticalArrangement = Arrangement.spacedBy(ListGap)) {
            unit.forEach { it.content(Modifier.fillMaxWidth()) }
        }
    } else {
        Row(modifier.height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(ListGap)) {
            unit.forEach { it.content(Modifier.weight(1f).fillMaxHeight()) }
        }
    }
}

// ---- previews (360 dp: the three views, dark and light) ----

private fun previewState(view: HomeView): HomeUiState {
    val start = Instant.parse("2026-12-03T03:00:00Z")
    val n = 40
    fun qoe(scale: Long, rtt: Double) = Qoe(
        latencyMs = rtt,
        wan = WanStats(downBps = 84_200_000 / scale, upBps = 21_000_000 / scale),
        series = QoeSeries(
            t = (0 until n).map { start.plusSeconds(it * 900L).toString() },
            downBps = (0 until n).map { (30_000_000L + it * 2_000_000L) / scale },
            upBps = (0 until n).map { (6_000_000L + it * 300_000L) / scale },
            rttMs = (0 until n).map { rtt + (it % 5) * 2.0 },
        ),
    )
    val sites = listOf(Site(id = "r1", name = "Lavington RB5009", online = true), Site(id = "r2", name = "Riverside L009", online = true))
    val uptime = UptimeHistory(
        period = "today", bucketS = 3600,
        times = (0 until 20).map { Instant.parse("2026-12-02T21:00:00Z").plusSeconds(it * 3600L) },
        pct = (0 until 20).map { if (it == 9) 50.0 else 100.0 },
        overallPct = 99.2, upNow = 2, total = 2,
    )
    val perf = networkPerf(sites, mapOf("r1" to qoe(1, 18.0), "r2" to qoe(4, 22.0))).copy(uptime = uptime)
    val today = LocalDate.of(2026, 12, 3)
    val pay = { flat: String, name: String, kes: Long, at: String, method: String ->
        Payment(key = "$flat$at", flat = flat, name = name, amountKes = kes, method = method, status = "matched", paidAt = at, packageId = "p20")
    }
    val payments = listOf(
        pay("B4", "Wanjiru Kamau", 1_500, "2026-12-03T17:14:00Z", "mpesa-stk"),
        pay("A1", "Otieno Odhiambo", 2_500, "2026-12-03T14:02:00Z", "mpesa-c2b"),
        pay("C3", "Amina Hassan", 500, "2026-12-03T12:40:00Z", "cash"),
    ) + (1..29).map { d -> pay("D$d", "Tenant $d", 1_000L + (d * 370L) % 2_500L, today.minusDays(d.toLong()).toString() + "T09:00:00Z", "mpesa-stk") }
    return HomeUiState(
        view = view,
        overview = Loadable.Ready(
            Overview(
                revenue = OverviewRevenue(todayKes = 4_500, yesterdayKes = 6_000, monthKes = 61_500),
                active = 24,
                onlineNow = 22,
                health = OverviewHealth(expiring7d = 3),
                next = listOf(NextItem(kind = "expiring", text = "3 plans end within 7 days", count = 3), NextItem(kind = "unmatched", text = "1 payment unmatched", count = 1)),
            ),
        ),
        perf = Loadable.Ready(perf),
        housesTotal = 27,
        money = Loadable.Ready(digest(payments, today)),
        planNames = mapOf("p20" to "Monthly 20 Mbps"),
        months = Loadable.Ready(lastMonths(today).mapIndexed { i, m -> MonthRevenue(m.month, 38_000L + i * 2_100L) }),
        newPerWeek = Loadable.Ready(listOf(1, 0, 2, 1, 3, 2, 1, 2, 0, 3, 2, 4)),
    )
}

@Composable
private fun HomePreview(dark: Boolean, view: HomeView) {
    AppTheme(darkTheme = dark) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            HomeContent(previewState(view), "Brian", HomeActions(), HomeCallbacks(), hour = 19)
        }
    }
}

@Preview(name = "Home Today, 360 dp, dark", widthDp = 360, heightDp = 1500)
@Composable
private fun HomeTodayDarkPreview() = HomePreview(dark = true, view = HomeView.Today)

@Preview(name = "Home Today, 360 dp, light", widthDp = 360, heightDp = 1500)
@Composable
private fun HomeTodayLightPreview() = HomePreview(dark = false, view = HomeView.Today)

@Preview(name = "Home Today, 360 dp, font 1.3", widthDp = 360, heightDp = 1900, fontScale = 1.3f)
@Composable
private fun HomeTodayLargeFontPreview() = HomePreview(dark = true, view = HomeView.Today)

@Preview(name = "Home Money, 360 dp, dark", widthDp = 360, heightDp = 1300)
@Composable
private fun HomeMoneyDarkPreview() = HomePreview(dark = true, view = HomeView.Money)

@Preview(name = "Home Network, 360 dp, dark", widthDp = 360, heightDp = 1400)
@Composable
private fun HomeNetworkDarkPreview() = HomePreview(dark = true, view = HomeView.Network)

@Preview(name = "Home Today, tablet, light", widthDp = 840, heightDp = 1200)
@Composable
private fun HomeTabletPreview() = HomePreview(dark = false, view = HomeView.Today)

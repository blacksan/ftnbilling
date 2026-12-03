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
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.padding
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
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.core.result.Loadable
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
import ke.co.ftw.ftnadmin.ui.components.TabScaffold
import ke.co.ftw.ftnadmin.ui.designsystem.component.CompactGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.SegmentedPills
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import ke.co.ftw.ftnadmin.ui.update.UpdateCard
import java.time.Instant
import java.time.LocalDate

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
    /** The Customers tab (the Houses tile). */
    val onHouses: () -> Unit = {},
    /** The Network tab (the Routers tile). */
    val onRouters: () -> Unit = {},
)

/** What the Home body calls back. */
data class HomeCallbacks(
    val onView: (HomeView) -> Unit = {},
    val onRetry: () -> Unit = {},
)

/**
 * Home (android/design V3 "bento", cut to one screen): a Today / Money / Network switch and the cards of the picked view.
 * Today fits a phone without scrolling: a revenue hero (opens Money), four tiles (houses, routers, latency, what's next),
 * throughput (opens Network) and one row for today's payments (opens Payments). Money: revenue for 30 days and per month, by
 * plan, by method, and new subscribers per week. Network: throughput, uptime by hour, latency, houses online. Money and
 * Network are lists of charts and scroll; so does Today where a phone is too small, in landscape or at a large font size.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    onAlerts: () -> Unit,
    onNewDevices: () -> Unit,
    onUnmatchedPayments: () -> Unit,
    onPayments: () -> Unit,
    onHouses: () -> Unit,
    onRouters: () -> Unit,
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
                actions = HomeActions(
                    onNewDevices = onNewDevices,
                    onUnmatched = onUnmatchedPayments,
                    onAlerts = onAlerts,
                    onPayments = onPayments,
                    onHouses = onHouses,
                    onRouters = onRouters,
                ),
                callbacks = HomeCallbacks(onView = vm::setView, onRetry = vm::retry),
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
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun HomeContent(
    ui: HomeUiState,
    actions: HomeActions,
    callbacks: HomeCallbacks,
    top: (@Composable () -> Unit)? = null,
) {
    var nextOpen by rememberSaveable { mutableStateOf(false) }
    val spatial = MaterialTheme.motionScheme.defaultSpatialSpec<IntOffset>()
    val effects = MaterialTheme.motionScheme.defaultEffectsSpec<Float>()
    // One scrolling column: Today normally fits the screen so it does not move; where it does not fit (a small phone, landscape,
    // a large font size, split screen) it scrolls instead of being cut.
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(start = 16.dp, end = 16.dp, top = 0.dp, bottom = 4.dp),
        verticalArrangement = Arrangement.spacedBy(CompactGap),
    ) {
        top?.invoke()
        ui.staleError?.let { e ->
            Text(stringResource(R.string.home_could_not_refresh, e), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
        }
        (ui.overview as? Loadable.Failed)?.let { f ->
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(f.message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
                Button(onClick = callbacks.onRetry) { Text(stringResource(R.string.action_try_again)) }
            }
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
            SegmentedPills(
                options = listOf(stringResource(R.string.home_view_today), stringResource(R.string.home_view_money), stringResource(R.string.home_view_network)),
                selected = ui.view.ordinal,
                onSelect = { callbacks.onView(HomeView.entries[it]) },
            )
        }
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
                val stack = stackTiles(wide, LocalDensity.current.fontScale)
                val blocks = when (v) {
                    HomeView.Today -> todayBlocks(ui, actions, callbacks, stack) { nextOpen = true }
                    HomeView.Money -> moneyBlocks(ui, callbacks)
                    HomeView.Network -> networkBlocks(ui, callbacks)
                }
                BlockGrid(blocks, wide)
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

/** One card of a view (the Today tiles are one block). */
internal class Block(val content: @Composable (Modifier) -> Unit)

/**
 * Lays the [blocks] out: on a phone one block per row; [wide] puts two blocks per row at one height.
 */
@Composable
private fun BlockGrid(blocks: List<Block>, wide: Boolean) {
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(CompactGap)) {
        if (wide) {
            blocks.chunked(2).forEach { row ->
                Row(Modifier.fillMaxWidth().height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(CompactGap)) {
                    row.forEach { b -> b.content(Modifier.weight(1f).fillMaxHeight()) }
                    if (row.size == 1) Box(Modifier.weight(1f))
                }
            }
        } else {
            blocks.forEach { b -> b.content(Modifier.fillMaxWidth()) }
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
            HomeContent(previewState(view), HomeActions(), HomeCallbacks())
        }
    }
}

// The phone previews are the room the floating bars leave: 844 dp minus the status bar, the header pill block (14 + 68 + 6),
// the navigation bar and the 96 dp bar clearance. That is 612 dp with gesture navigation and 588 dp with three buttons; the
// previews use 588, so a Today preview that fits means it fits both.
@Preview(name = "Home Today, 390x844, dark", widthDp = 390, heightDp = 588)
@Composable
private fun HomeToday390DarkPreview() = HomePreview(dark = true, view = HomeView.Today)

@Preview(name = "Home Today, 390x844, light", widthDp = 390, heightDp = 588)
@Composable
private fun HomeToday390LightPreview() = HomePreview(dark = false, view = HomeView.Today)

@Preview(name = "Home Today, 360 dp, dark", widthDp = 360, heightDp = 588)
@Composable
private fun HomeToday360Preview() = HomePreview(dark = true, view = HomeView.Today)

@Preview(name = "Home Today, 360 dp, font 1.3", widthDp = 360, heightDp = 1100, fontScale = 1.3f)
@Composable
private fun HomeTodayLargeFontPreview() = HomePreview(dark = true, view = HomeView.Today)

@Preview(name = "Home Today, tablet 840 dp, light", widthDp = 840, heightDp = 600)
@Composable
private fun HomeTodayTabletPreview() = HomePreview(dark = false, view = HomeView.Today)

@Preview(name = "Home Money, 360 dp, dark", widthDp = 360, heightDp = 1300)
@Composable
private fun HomeMoneyDarkPreview() = HomePreview(dark = true, view = HomeView.Money)

@Preview(name = "Home Network, 360 dp, dark", widthDp = 360, heightDp = 1200)
@Composable
private fun HomeNetworkDarkPreview() = HomePreview(dark = true, view = HomeView.Network)

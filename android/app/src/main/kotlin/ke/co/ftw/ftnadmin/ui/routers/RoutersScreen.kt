package ke.co.ftw.ftnadmin.ui.routers

import ke.co.ftw.ftnadmin.ui.common.labelRes
import ke.co.ftw.ftnadmin.domain.network.Period
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material3.Button
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionHeader
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.data.sites.SetupState
import ke.co.ftw.ftnadmin.ui.designsystem.component.MonoText
import ke.co.ftw.ftnadmin.ui.common.houseText
import ke.co.ftw.ftnadmin.ui.common.leaseLabel
import ke.co.ftw.ftnadmin.ui.components.onlineStateRes
import ke.co.ftw.ftnadmin.ui.routers.setup.BootstrapLineCard
import ke.co.ftw.ftnadmin.ui.routers.setup.CopyButton
import ke.co.ftw.ftnadmin.ui.routers.setup.ResetRouterCard
import ke.co.ftw.ftnadmin.ui.routers.setup.ResetRouterDialog
import ke.co.ftw.ftnadmin.ui.routers.setup.RouterSetupViewModel
import ke.co.ftw.ftnadmin.ui.routers.setup.SetupStepsCard
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import ke.co.ftw.ftnadmin.domain.Ont
import ke.co.ftw.ftnadmin.domain.Qoe
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.EmptyState
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.chart.Sparkline
import ke.co.ftw.ftnadmin.ui.designsystem.chart.ThroughputChart
import ke.co.ftw.ftnadmin.ui.designsystem.chart.LatencyChart
import ke.co.ftw.ftnadmin.ui.designsystem.chart.SERVER_ZONE
import ke.co.ftw.ftnadmin.domain.network.aggregate
import ke.co.ftw.ftnadmin.domain.network.toSeries
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatBps
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import java.util.Locale

/**
 * The Routers tab of Equipment: the router list of [vm], pull to refresh. The Equipment screen owns the top bar and the
 * "Add router" button (it changes with the tab), so this is only the list. [contentPadding] is the room under the FAB.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RoutersTab(vm: RoutersViewModel, onOpen: (String) -> Unit, modifier: Modifier = Modifier) {
    val ui by vm.state.collectAsStateWithLifecycle()
    when (val s = ui.sites) {
        Loadable.Loading -> CenteredLoading(modifier)
        is Loadable.Failed -> ErrorState(s.message, vm::retry, modifier)
        is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, modifier.fillMaxSize()) {
            if (s.value.isEmpty()) {
                EmptyState(stringResource(R.string.no_routers_linked), Modifier.fillMaxSize(), icon = OdinIcons.Router)
            } else {
                LazyColumn(
                    Modifier.fillMaxSize(),
                    contentPadding = androidx.compose.foundation.layout.PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 96.dp),
                    verticalArrangement = Arrangement.spacedBy(ListGap),
                ) {
                    items(s.value, key = { it.key }) { site -> RouterRow(site) { onOpen(site.key) } }
                }
            }
        }
    }
}

@Composable
private fun RouterRow(s: Site, onClick: () -> Unit) {
    OdinCard(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                // The chip says Online or Offline in words, so there is no separate status dot here.
                Text(s.label, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                StatusChip(stringResource(onlineStateRes(s.online)), if (s.online) Tone.Good else Tone.Bad, Modifier.weight(1f, fill = false))
            }
            Text(
                stringResource(R.string.houses_summary, pluralStringResource(R.plurals.houses_count, s.accounts.total, s.accounts.total), s.accounts.active, s.accounts.expired, s.accounts.suspended),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (!s.online && s.cause.isNotBlank()) Text(s.cause, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            if (s.openAlerts > 0 || s.setupState.isNotBlank()) {
                ChipRow(horizontalPadding = 0.dp) {
                    if (s.openAlerts > 0) StatusChip(pluralStringResource(R.plurals.open_alerts, s.openAlerts, s.openAlerts), Tone.Warn)
                    if (s.setupState.isNotBlank() && s.setupState != SetupState.READY) StatusChip(stringResource(R.string.setup_state_chip, SetupState.label(s.setupState)), Tone.Neutral)
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RouterDetailScreen(
    id: String,
    user: UserInfo,
    onBack: () -> Unit,
    onNewDevices: (String) -> Unit,
    onOpenAccount: (String) -> Unit,
    onChecks: (String) -> Unit,
    onPorts: (String, String) -> Unit,
    onEdit: (String) -> Unit,
    onOnus: (String) -> Unit = {},
) {
    val container = LocalContainer.current
    val vm: RouterDetailViewModel = viewModel(key = "router-$id", factory = vmFactory { RouterDetailViewModel(id, container.sites) })
    val setupVm: RouterSetupViewModel = viewModel(
        key = "router-setup-$id",
        factory = vmFactory { RouterSetupViewModel(id, container.siteSetup, container.sites, user) },
    )
    val uptimeVm = routerUptimeViewModel(id)
    val ui by vm.state.collectAsStateWithLifecycle()
    val setupUi by setupVm.state.collectAsStateWithLifecycle()
    val title = (ui.site as? Loadable.Ready)?.value?.label ?: stringResource(R.string.router)
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(setupUi.message) {
        setupUi.message?.let {
            snack.showSnackbar(it)
            setupVm.clearMessage()
        }
    }
    // Poll the setup steps only while this page is on screen.
    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner, setupVm) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> setupVm.resume()
                Lifecycle.Event.ON_STOP -> setupVm.pause()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            setupVm.pause()
        }
    }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(title, onBack = onBack) },
        snackbarHost = { SnackbarHost(snack) },
    ) { inner ->
        when (val s = ui.site) {
            Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
            is Loadable.Failed -> ErrorState(s.message, vm::retry, Modifier.padding(inner))
            is Loadable.Ready -> PullToRefreshBox(
                isRefreshing = ui.refreshing || setupUi.refreshing,
                onRefresh = {
                    vm.refresh()
                    setupVm.refresh()
                    uptimeVm.refresh()
                },
                modifier = Modifier.padding(inner).fillMaxSize(),
            ) {
                LazyColumn(
                    Modifier.fillMaxSize(),
                    contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    item { SiteSummary(s.value) }
                    // The live monitor (throughput, CPU and memory rings, tiles) that Home showed for one router.
                    item { RouterLivePanel(id) }
                    webfigLaunchUrl(s.value.webfigUrl, user.isOwner)?.let { url -> item { OpenWebFigCard(url) } }
                    item { SetupStepsCard(setupUi, onRetry = setupVm::retry, onChecks = { onChecks(id) }) }
                    item { BootstrapLineCard(setupUi, user.isOwner, onGet = setupVm::getLine, onHide = setupVm::hideLine, wanInterface = s.value.wanInterface, lanPorts = s.value.lanPorts) }
                    // Where to go from here: list rows with a chevron, not a stack of filled buttons. The one entry to the
                    // checks is "Open checks" inside the Setup card above.
                    item {
                        OdinCard {
                            Column {
                                NavRow(stringResource(R.string.new_devices_on_router), stringResource(R.string.new_devices_on_router_sub)) { onNewDevices(id) }
                                NavRow(stringResource(R.string.ports), stringResource(R.string.ports_sub)) { onPorts(id, s.value.label) }
                                NavRow(stringResource(R.string.onus_nav), stringResource(R.string.onus_nav_sub)) { onOnus(id) }
                                if (user.isOwner) NavRow(stringResource(R.string.router_settings), stringResource(R.string.router_settings_sub)) { onEdit(id) }
                            }
                        }
                    }
                    item { QoeSection(ui.qoe, ui.period, vm::setPeriod) }
                    item { RouterUptimeSection(uptimeVm) }
                    item { SectionHeader(stringResource(R.string.onus)) }
                    when (val o = ui.onts) {
                        Loadable.Loading -> item { Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { LoadingSpinner() } }
                        is Loadable.Failed -> item { Text(o.message, color = MaterialTheme.colorScheme.error) }
                        is Loadable.Ready -> if (o.value.isEmpty()) {
                            item { EmptyState(stringResource(R.string.no_onus_configured), icon = OdinIcons.Router) }
                        } else {
                            items(o.value, key = { it.accountId + it.mac }) { ont -> OntRow(ont) { onOpenAccount(ont.accountId) } }
                        }
                    }
                    if (user.isOwner) item { ResetRouterCard(onReset = setupVm::openReset) }
                }
            }
        }
    }

    if (setupUi.resetDialog) {
        ResetRouterDialog(
            ui = setupUi,
            canReset = setupVm.canReset(),
            onTyped = setupVm::setTypedName,
            onConfirm = setupVm::reset,
            onClose = setupVm::closeReset,
        )
    }
}

/** What the router page says about remote WinBox, or null when the router has no tunnel address yet. */
internal fun winboxNotice(tunnelAddress: String, mgmtWinbox: Boolean): String? = when {
    tunnelAddress.isBlank() -> null
    mgmtWinbox -> "Remote WinBox: connect your management WireGuard profile, then open WinBox to $tunnelAddress"
    else -> "No report that this router has remote WinBox. If it was set up before remote WinBox existed, reset it and paste a new line."
}

/**
 * The address to open in the system browser for "Open WebFig", or null: only owners get the button, and only for
 * an https address (the server sends its own admin page; anything else is never opened).
 */
internal fun webfigLaunchUrl(webfigUrl: String, isOwner: Boolean): String? =
    webfigUrl.takeIf { isOwner && it.startsWith("https://") }

@Composable
private fun OpenWebFigCard(url: String) {
    val context = LocalContext.current
    var failed by remember { mutableStateOf(false) }
    SectionCard(stringResource(R.string.ui_webfig)) {
        Text(
            stringResource(R.string.ui_opens_the_router_s_own_web),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Button(
            onClick = {
                val open = Intent(Intent.ACTION_VIEW, Uri.parse(url)).addCategory(Intent.CATEGORY_BROWSABLE)
                failed = try {
                    context.startActivity(open)
                    false
                } catch (_: ActivityNotFoundException) {
                    true
                }
            },
            modifier = Modifier.fillMaxWidth(),
        ) { Text(stringResource(R.string.ui_open_webfig)) }
        if (failed) Text(stringResource(R.string.ui_no_browser_app_was_found_on), color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
private fun RemoteWinbox(s: Site) {
    if (s.tunnelAddress.isNotBlank()) LabeledValue(stringResource(R.string.tunnel_address), s.tunnelAddress, mono = true)
    val notice = winboxNotice(s.tunnelAddress, s.mgmtWinbox) ?: return
    Text(
        notice,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    if (s.mgmtWinbox) CopyButton("Copy address", s.tunnelAddress)
}

@Composable
private fun SiteSummary(s: Site) {
    SectionCard(s.label, overline = false) {
        StatusChip(stringResource(onlineStateRes(s.online)), if (s.online) Tone.Good else Tone.Bad)
        if (!s.online && s.cause.isNotBlank()) Text(s.cause, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        LabeledValue(stringResource(R.string.houses), stringResource(R.string.houses_breakdown, s.accounts.total, s.accounts.active, s.accounts.expired, s.accounts.suspended))
        s.tunnel.handshakeAgeS?.let { LabeledValue(stringResource(R.string.ui_tunnel_handshake), "$it s ago") }
        RemoteWinbox(s)
        s.uptime30dPct?.let { LabeledValue(stringResource(R.string.ui_uptime_30_days), String.format(Locale.US, "%.2f%%", it)) }
        LabeledValue(stringResource(R.string.ui_open_alerts), s.openAlerts.toString())
        s.provision?.let { p ->
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                StatusChip(if (p.inSync) stringResource(R.string.ui_router_in_sync) else "${p.drift} drifted", if (p.inSync) Tone.Good else Tone.Warn)
                if (p.pendingOps > 0) StatusChip("${p.pendingOps} pending", Tone.Neutral)
            }
            LabeledValue(stringResource(R.string.ui_last_provisioning_run), ageText(p.lastRunAt))
            if (p.lastError.isNotBlank()) Text(p.lastError, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            p.foreignConflicts.forEach { Text("Router has a foreign entry: $it", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        }
    }
}

@Composable
private fun QoeSection(qoe: Loadable<Qoe>, period: Period, onPeriod: (Period) -> Unit) {
    SectionCard(stringResource(R.string.ui_quality_of_experience)) {
        ChipRow(horizontalPadding = 0.dp, exclusive = true) {
            Period.entries.forEach { p -> PillChip(selected = period == p, onClick = { onPeriod(p) }, label = { ChipLabel(stringResource(p.labelRes)) }, role = Role.RadioButton) }
        }
        when (qoe) {
            Loadable.Loading -> Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
            is Loadable.Failed -> Text(qoe.message, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            is Loadable.Ready -> {
                val q = qoe.value
                LabeledValue(stringResource(R.string.ui_latency), q.latencyMs?.let { String.format(Locale.US, "%.1f ms", it) } ?: "-")
                LabeledValue(stringResource(R.string.ui_packet_loss), String.format(Locale.US, "%.2f%%", q.lossPct))
                LabeledValue(stringResource(R.string.ui_download_upload_now), "${q.wan.downBps?.let(::formatBps) ?: "-"} / ${q.wan.upBps?.let(::formatBps) ?: "-"}")
                if (q.wan.capMbps > 0) {
                    LabeledValue(stringResource(R.string.ui_uplink_capacity), "${q.wan.capMbps} Mbps (peak ${String.format(Locale.US, "%.0f", q.wan.peakUtilPct)}%)")
                }
                // Buckets without a sample (null from the server) are left out; times are the server's own timestamps.
                val agg = aggregate(listOf(q.toSeries()))
                if (agg.throughput.size > 1) {
                    Text(stringResource(R.string.ui_throughput), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    ThroughputChart(
                        downBps = agg.throughput.map { it.downBps },
                        upBps = agg.throughput.map { it.upBps },
                        times = agg.times,
                        // Server buckets (QoE, since midnight EAT): labelled in EAT.
                        zone = SERVER_ZONE,
                    )
                }
                if (agg.latency.size > 1) {
                    Text(stringResource(R.string.ui_latency), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    LatencyChart(agg.latencyTimes, agg.latency.map { it.ms })
                }
                q.flags.forEach { f ->
                    Text(f.text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurface)
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OntRow(o: Ont, onClick: () -> Unit) {
    OdinCard(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.Top) {
                Text(
                    houseText(o.unitLabel).ifBlank { o.code },
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                FlowRow(Modifier.weight(1f, fill = false), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (o.suspendedOnRouter) StatusChip(stringResource(R.string.walled), Tone.Bad)
                    StatusChip(
                        leaseLabel(o.leaseStatus),
                        when (o.leaseStatus) {
                            "bound" -> Tone.Good
                            "waiting" -> Tone.Warn
                            else -> Tone.Neutral
                        },
                    )
                }
            }
            if (o.mac.isNotBlank()) MonoText(o.mac, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (o.ip.isNotBlank()) MonoText(o.ip, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (o.hostName.isNotBlank()) Text(o.hostName, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(
                stringResource(R.string.ont_traffic, ageText(o.lastSeen), formatBps(o.downBps), formatBps(o.upBps)),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** A navigation row: title, one line of help, a chevron. The whole row is the touch target. */
@Composable
private fun NavRow(title: String, subtitle: String, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(title) },
        supportingContent = { Text(subtitle) },
        trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null) },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.clickable(role = Role.Button, onClick = onClick),
    )
}

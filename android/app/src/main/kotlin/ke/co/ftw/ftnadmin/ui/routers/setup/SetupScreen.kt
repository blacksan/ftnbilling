package ke.co.ftw.ftnadmin.ui.routers.setup

import androidx.compose.ui.semantics.Role
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionHeader
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.ui.designsystem.theme.GeistMono
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Button
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material3.Icon
import androidx.compose.ui.Modifier
import ke.co.ftw.ftnadmin.ui.designsystem.component.FirstLineDot
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.data.sites.CheckItem
import ke.co.ftw.ftnadmin.data.sites.CheckStatus
import ke.co.ftw.ftnadmin.data.sites.Checks
import ke.co.ftw.ftnadmin.data.sites.FixKind
import ke.co.ftw.ftnadmin.data.sites.JoinReport
import ke.co.ftw.ftnadmin.data.sites.Step
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatDateTime
import ke.co.ftw.ftnadmin.ui.components.PackagePicker
import ke.co.ftw.ftnadmin.ui.common.parseInstant
import ke.co.ftw.ftnadmin.core.result.vmFactory
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import java.time.Duration
import java.time.Instant

private val GROUPS = listOf("router" to "Router", "network" to "Network", "devices" to "Devices", "services" to "Services")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SetupScreen(siteId: String, user: UserInfo, onBack: () -> Unit) {
    val container = LocalContainer.current
    val vm: SetupViewModel = viewModel(
        key = "setup-$siteId",
        factory = vmFactory { SetupViewModel(siteId, container.siteSetup) },
    )
    val bench: BenchViewModel = viewModel(
        key = "bench-$siteId",
        factory = vmFactory { BenchViewModel(siteId, container.siteSetup, container.newDevices, container.accounts) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    val benchUi by bench.state.collectAsStateWithLifecycle()
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(ui.message) {
        ui.message?.let {
            snack.showSnackbar(it)
            vm.clearMessage()
        }
    }
    LaunchedEffect(benchUi.message) {
        benchUi.message?.let {
            snack.showSnackbar(it)
            bench.clearMessage()
        }
    }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.ui_setup_and_checks), onBack = onBack) },
        snackbarHost = { SnackbarHost(snack) },
    ) { inner ->
        when (val c = ui.checks) {
            Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
            is Loadable.Failed -> ErrorState(c.message, vm::retry, Modifier.padding(inner))
            is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, Modifier.padding(inner).fillMaxSize()) {
                LazyColumn(
                    Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    item { RouterSummary(c.value, user, vm::setAutoFixesPaused) }
                    c.value.joinReport?.let { r -> item { JoinReportCard(r) } }
                    val known = GROUPS.map { it.first }.toSet()
                    val groups = GROUPS + c.value.items.map { it.group }.filter { it !in known }.distinct().map { it to it.replaceFirstChar { ch -> ch.uppercase() } }
                    groups.forEach { (key, title) ->
                        val items = c.value.items.filter { it.group == key }
                        if (items.isNotEmpty()) {
                            item(key = "h-$key") {
                                SectionHeader(title)
                            }
                            items(items.size, key = { "c-${items[it].id}" }) { i ->
                                CheckCard(items[i], user, busy = items[i].id in ui.fixing, onFix = { vm.requestFix(items[i]) })
                            }
                        }
                    }
                    if (user.canWrite) item { BenchCard(benchUi, bench) }
                }
            }
        }
    }

    ui.confirmFix?.let { item ->
        AlertDialog(
            onDismissRequest = vm::cancelFix,
            title = { Text(item.fix?.label.orEmpty().ifBlank { item.title }) },
            text = { Text(item.fix?.confirmText.orEmpty().ifBlank { stringResource(R.string.ui_apply_this_change_on_the_router) }) },
            confirmButton = { TextButton(onClick = vm::confirmFix) { Text(stringResource(R.string.apply)) } },
            dismissButton = { TextButton(onClick = vm::cancelFix) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

@Composable
private fun statusColor(status: String) = when (status) {
    CheckStatus.OK -> AppTheme.extended.success
    CheckStatus.WARN -> AppTheme.extended.warning
    CheckStatus.FAIL -> MaterialTheme.colorScheme.error
    CheckStatus.INFO -> MaterialTheme.colorScheme.secondary
    else -> MaterialTheme.colorScheme.outline
}

private fun statusTone(status: String) = when (status) {
    CheckStatus.OK -> Tone.Good
    CheckStatus.WARN -> Tone.Warn
    CheckStatus.FAIL -> Tone.Bad
    else -> Tone.Neutral
}

internal fun statusLabel(status: String) = when (status) {
    CheckStatus.OK -> "OK"
    CheckStatus.WARN -> "Warning"
    CheckStatus.FAIL -> "Failed"
    CheckStatus.INFO -> "Info"
    else -> "Unknown"
}

@Composable
private fun RouterSummary(c: Checks, user: UserInfo, onPause: (Boolean) -> Unit) {
    SectionCard(stringResource(R.string.label_router)) {
        ChipRow(horizontalPadding = 0.dp) {
            StatusChip(if (c.router.reachable) stringResource(R.string.olt_status_reachable) else stringResource(R.string.ui_unreachable), if (c.router.reachable) Tone.Good else Tone.Bad)
            if (c.router.version.isNotBlank()) StatusChip("RouterOS ${c.router.version}", Tone.Neutral)
        }
        ChipRow(horizontalPadding = 0.dp) {
            StatusChip("${c.summary.ok} ok", Tone.Good)
            StatusChip("${c.summary.warn} warnings", Tone.Warn)
            StatusChip("${c.summary.fail} failed", Tone.Bad)
            StatusChip("${c.summary.unknown} unknown", Tone.Neutral)
        }
        val paused = c.autoFixes?.paused == true
        ChipRow(horizontalPadding = 0.dp) {
            StatusChip(if (paused) stringResource(R.string.ui_automatic_fixes_paused) else stringResource(R.string.ui_automatic_fixes_on), if (paused) Tone.Warn else Tone.Good)
        }
        if (user.isOwner) {
            FilledTonalButton(onClick = { onPause(!paused) }, modifier = Modifier.fillMaxWidth()) {
                Text(if (paused) stringResource(R.string.ui_resume_automatic_fixes) else stringResource(R.string.ui_pause_automatic_fixes))
            }
        }
        if (c.router.board.isNotBlank()) LabeledValue(stringResource(R.string.ui_board), c.router.board)
        LabeledValue(stringResource(R.string.ui_checked), ageText(c.generatedAt))
        Text(
            stringResource(R.string.ui_pull_down_to_read_the_router),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun CommandBox(text: String, modifier: Modifier = Modifier) {
    Surface(modifier.fillMaxWidth(), shape = MaterialTheme.shapes.small, color = MaterialTheme.colorScheme.surfaceContainerHighest) {
        Text(
            text,
            style = MaterialTheme.typography.bodySmall.copy(fontFamily = GeistMono),
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.padding(10.dp),
        )
    }
}

@Composable
internal fun CopyButton(label: String, text: String, modifier: Modifier = Modifier) {
    val clipboard = LocalClipboardManager.current
    FilledTonalButton(onClick = { clipboard.setText(AnnotatedString(text)) }, modifier = modifier.fillMaxWidth()) {
        Icon(OdinIcons.Copy, contentDescription = null, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(8.dp))
        Text(label)
    }
}

internal fun expiryText(expiresAt: String, now: Instant = Instant.now()): String {
    val t = parseInstant(expiresAt) ?: return ""
    val secs = Duration.between(now, t).seconds
    return if (secs <= 0) "Expired. Get a new command." else "Expires in ${(secs + 59) / 60} min (${formatDateTime(expiresAt)})"
}

@Composable
private fun JoinReportCard(r: JoinReport) {
    SectionCard(stringResource(R.string.ui_last_join_report)) {
        ChipRow(horizontalPadding = 0.dp) {
            StatusChip(if (r.ok) stringResource(R.string.ui_join_succeeded) else stringResource(R.string.ui_join_had_problems), if (r.ok) Tone.Good else Tone.Bad)
            StatusChip(ageText(r.at), Tone.Neutral)
        }
        if (r.lines.isNotEmpty()) CommandBox(r.lines.joinToString("\n"))
    }
}

@Composable
private fun CheckCard(item: CheckItem, user: UserInfo, busy: Boolean, onFix: () -> Unit) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                FirstLineDot(statusColor(item.status), style = MaterialTheme.typography.titleSmall)
                Text(
                    item.title.ifBlank { item.id },
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.weight(1f).padding(start = 10.dp),
                )
            }
            ChipRow(horizontalPadding = 0.dp) {
                StatusChip(statusLabel(item.status), statusTone(item.status))
            }
            if (item.detail.isNotBlank()) {
                Text(item.detail, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
            }
            item.auto?.text?.takeIf { it.isNotBlank() }?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            item.shownEvidence.forEach {
                Text(
                    it,
                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = GeistMono),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            FixArea(item, user, busy, onFix)
        }
    }
}

@Composable
private fun FixArea(item: CheckItem, user: UserInfo, busy: Boolean, onFix: () -> Unit) {
    val fix = item.fix ?: return
    if (item.status == CheckStatus.OK || fix.kind == FixKind.NONE) return
    // A safe fix the server applies by itself has no button; "Try now" shows only after a failed attempt.
    if ((fix.kind == FixKind.AUTO || fix.kind == FixKind.CONFIRM) && !item.showsFixButton) return
    when (fix.kind) {
        FixKind.AUTO, FixKind.CONFIRM -> {
            Button(onClick = onFix, enabled = canRunFix(user, fix) && !busy, modifier = Modifier.fillMaxWidth()) {
                Text(if (busy) stringResource(R.string.working) else if (fix.kind == FixKind.AUTO && fix.automatic) stringResource(R.string.ui_try_now) else fix.label.ifBlank { stringResource(R.string.ui_fix) })
            }
            if (!canRunFix(user, fix)) {
                Text(
                    if (fix.role == "owner") stringResource(R.string.ui_only_an_owner_can_run_this) else stringResource(R.string.ui_your_role_cannot_run_fixes),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        FixKind.MANUAL -> {
            if (fix.label.isNotBlank()) Text(fix.label, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurface)
        }
    }
    if (fix.physical) {
        Text(
            stringResource(R.string.ui_needs_physical_access_to_the_router),
            style = MaterialTheme.typography.bodySmall,
            color = AppTheme.extended.warning,
        )
    }
}

@Composable
internal fun StepList(steps: List<Step>) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        steps.forEach { s ->
            Row(verticalAlignment = Alignment.Top) {
                val color = when (s.status) {
                    "ok" -> AppTheme.extended.success
                    "failed" -> MaterialTheme.colorScheme.error
                    "running" -> MaterialTheme.colorScheme.primary
                    else -> MaterialTheme.colorScheme.outline
                }
                FirstLineDot(color)
                Column(Modifier.weight(1f).padding(start = 10.dp)) {
                    Text("${s.n}. ${s.title.ifBlank { s.key }}", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
                    Text(
                        s.status.replaceFirstChar { it.uppercase() } + if (s.detail.isNotBlank()) ": ${s.detail}" else "",
                        style = MaterialTheme.typography.bodySmall,
                        color = if (s.status == "failed") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

@Composable
private fun BenchCard(ui: BenchUiState, vm: BenchViewModel) {
    SectionCard(stringResource(R.string.ui_bench_tools)) {
        Text(
            stringResource(R.string.ui_make_a_test_house_from_a),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (ui.devices.isNotEmpty()) {
            Text(stringResource(R.string.ui_learned_devices), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            ChipRow(horizontalPadding = 0.dp, exclusive = true) {
                ui.devices.forEach { d ->
                    PillChip(selected = ui.mac.equals(d.mac, ignoreCase = true), onClick = { vm.setMac(d.mac) }, label = { ChipLabel(d.mac) }, role = Role.RadioButton)
                }
            }
        }
        OdinTextField(
            ui.mac, vm::setMac, label = { Text(stringResource(R.string.mac_address)) }, singleLine = true,
            isError = vm.macError() != null, supportingText = vm.macError()?.let { e -> { Text(e) } },
            modifier = Modifier.fillMaxWidth(),
        )
        Text(stringResource(R.string.ui_package), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        PackagePicker(ui.packages, ui.packageId, vm::setPackage)
        Button(onClick = vm::createTestFlat, enabled = vm.canCreate(), modifier = Modifier.fillMaxWidth()) {
            Text(if (ui.busy) stringResource(R.string.working) else stringResource(R.string.ui_create_test_house))
        }
        ui.testAccount?.let { a ->
            LabeledValue(stringResource(R.string.ui_test_house), a.unitLabel.ifBlank { a.code })
            FilledTonalButton(onClick = vm::runSuspendTest, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_run_suspend_test)) }
        }
        if (ui.suspendSteps.isNotEmpty()) StepList(ui.suspendSteps)
    }
}

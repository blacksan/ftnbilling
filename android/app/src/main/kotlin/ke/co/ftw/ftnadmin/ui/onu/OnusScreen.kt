package ke.co.ftw.ftnadmin.ui.onu

import ke.co.ftw.ftnadmin.ui.designsystem.component.DangerButton
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.imePadding
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.EmptyState
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.data.onu.Onu
import ke.co.ftw.ftnadmin.ui.components.AccountPicker
import ke.co.ftw.ftnadmin.ui.components.OnuIdentityDetails
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.FormSheet
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.app.vmFactory

/** The ONUs of one router: who they are, which house each is linked to, link and unlink, and the register warnings. */
@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
fun OnusScreen(
    siteId: String,
    user: UserInfo,
    onBack: () -> Unit,
    onOpenAccount: (String) -> Unit,
    onRegister: () -> Unit,
) {
    val container = LocalContainer.current
    val vm: OnusViewModel = viewModel(key = "onus-$siteId", factory = vmFactory { OnusViewModel(siteId, container.onu, container.accounts) })
    val ui by vm.state.collectAsStateWithLifecycle()
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(ui.info) {
        ui.info?.let {
            snack.showSnackbar(it)
            vm.clearInfo()
        }
    }
    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.onus), onBack = onBack) },
        snackbarHost = { SnackbarHost(snack) },
    ) { inner ->
        when (val list = ui.items) {
            Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
            is Loadable.Failed -> ErrorState(list.message, vm::load, Modifier.padding(inner))
            is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, Modifier.padding(inner).fillMaxSize()) {
              LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
              ) {
                item { FilledTonalButton(onClick = onRegister, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.onu_register_link)) } }
                ui.error?.let { item { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) } }
                if (list.value.isEmpty()) {
                    item {
                        EmptyState(
                            stringResource(R.string.onus_none_yet),
                            body = stringResource(R.string.onus_none_yet_body),
                            icon = OdinIcons.Router,
                        )
                    }
                }
                items(list.value, key = { it.id }) { onu ->
                    OnuCard(onu, user.canWrite, user.isOwner, ui.busy, vm, onOpenAccount)
                }
              }
            }
        }
    }
    ui.linking?.let { onu ->
        var picked by remember(onu) { mutableStateOf<ke.co.ftw.ftnadmin.domain.Account?>(null) }
        FormSheet(
            title = stringResource(R.string.link_onu_to_house, onu.serial),
            onDismiss = vm::cancelLink,
            confirmLabel = stringResource(R.string.ui_link),
            onConfirm = { picked?.let(vm::link) },
            confirmEnabled = picked != null && !ui.busy,
        ) {
            AccountPicker(selectedId = picked?.id, onSelect = { picked = it }, search = vm::searchHouses)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OnuCard(onu: Onu, canWrite: Boolean, isOwner: Boolean, busy: Boolean, vm: OnusViewModel, onOpenAccount: (String) -> Unit) {
    var confirmUnlink by remember { mutableStateOf(false) }
    SectionCard(onu.primary.ifBlank { onu.title }, overline = false, mono = onu.primary.isNotBlank()) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            StatusChip(stringResource(if (onu.online) R.string.state_online else R.string.silent), if (onu.online) Tone.Good else Tone.Warn)
            if (!onu.inInventory) StatusChip(stringResource(R.string.ui_not_in_the_register), Tone.Neutral)
            if (onu.isQuarantined) StatusChip(stringResource(R.string.ui_held_back), Tone.Bad)
            if (onu.isWaitingForMac) StatusChip(stringResource(R.string.ui_waiting_for_mac), Tone.Bad)
            if (onu.blocked) StatusChip(stringResource(R.string.ui_blocked), Tone.Bad)
            if (onu.sharedLoginOnly) StatusChip(stringResource(R.string.ui_shared_login_only), Tone.Neutral)
            if (onu.returned) StatusChip(stringResource(R.string.ui_returned), Tone.Neutral)
        }
        onu.quarantine?.let { q ->
            Text(
                "ONU ${onu.serial} checked in from an unexpected place (${q.reason}). It gets no settings and no tasks until you decide.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
            )
            if (canWrite) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = { vm.approve(onu) }, enabled = !busy) { Text(stringResource(R.string.approve)) }
                    DangerButton(onClick = { vm.block(onu) }, enabled = !busy) { Text(stringResource(R.string.ui_block)) }
                }
            }
        }
        onu.macWait?.let { w ->
            Text(
                "${w.text}. Nothing is sent to ONU ${onu.serial} until it does.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
            )
            LabeledValue(stringResource(R.string.ui_management_mac), w.leaseMac.ifBlank { "not known yet" })
            LabeledValue(stringResource(R.string.ui_registered_wan_mac), w.registeredMac.ifBlank { "none registered" })
            if (isOwner && w.canTrust) {
                Button(onClick = { vm.trust(onu) }, enabled = !busy) { Text(stringResource(R.string.ui_trust_this_onu)) }
            } else if (w.canTrust) {
                Text(stringResource(R.string.ui_an_owner_can_trust_this_onu), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        if (onu.blocked && !onu.isQuarantined && canWrite) {
            FilledTonalButton(onClick = { vm.unblock(onu) }, enabled = !busy) { Text(stringResource(R.string.ui_unblock)) }
        }
        OnuIdentityDetails(onu)
        LabeledValue(stringResource(R.string.model), onu.title)
        LabeledValue(stringResource(R.string.management_ip), onu.mgmtIp, mono = true)
        LabeledValue(stringResource(R.string.mac_physical), onu.macs.joinToString(", "), mono = true)
        LabeledValue(stringResource(R.string.house), if (onu.isLinked) "${onu.unit} (${onu.accountCode})" else stringResource(R.string.not_linked))
        onu.wifi.forEach { w -> LabeledValue("${w.band} GHz", w.ssid) }
        onu.warnings.forEach { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (onu.isLinked) FilledTonalButton(onClick = { onOpenAccount(onu.accountId) }) { Text(stringResource(R.string.ui_open_house)) }
            if (canWrite) {
                if (onu.isLinked) {
                    DangerButton(onClick = { confirmUnlink = true }, enabled = !busy) { Text(stringResource(R.string.unlink)) }
                    onu.useMacs.firstOrNull()?.let { mac ->
                        FilledTonalButton(onClick = { vm.useReportedMac(onu, mac) }, enabled = !busy) { Text(stringResource(R.string.ui_use_the_reported_mac)) }
                    }
                } else {
                    Button(onClick = { vm.startLink(onu) }, enabled = !busy) { Text(stringResource(R.string.ui_link_to_a_house)) }
                }
                if (!onu.inInventory) {
                    onu.macs.firstOrNull()?.let { mac ->
                        FilledTonalButton(onClick = { vm.addToRegister(onu, mac) }, enabled = !busy) { Text(stringResource(R.string.ui_add_to_the_register)) }
                    }
                }
            }
        }
    }
    if (confirmUnlink) {
        AlertDialog(
            onDismissRequest = { confirmUnlink = false },
            title = { Text(stringResource(R.string.ui_unlink_this_onu)) },
            text = { Text(stringResource(R.string.ui_the_onu_is_reset_to_factory)) },
            confirmButton = { TextButton(onClick = { confirmUnlink = false; vm.unlink(onu) }) { Text(stringResource(R.string.unlink)) } },
            dismissButton = { TextButton(onClick = { confirmUnlink = false }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

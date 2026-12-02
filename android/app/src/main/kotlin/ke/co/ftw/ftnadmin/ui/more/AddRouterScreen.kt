package ke.co.ftw.ftnadmin.ui.more

import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.domain.customerPortLine
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.core.result.vmFactory
import ke.co.ftw.ftnadmin.ui.routers.setup.BootstrapCommandBlock
import ke.co.ftw.ftnadmin.ui.routers.setup.PortsOffNotice

@Composable
fun AddRouterScreen(onBack: () -> Unit, onOpenRouter: (String) -> Unit) {
    val container = LocalContainer.current
    val vm: AddRouterViewModel = viewModel(
        factory = vmFactory { AddRouterViewModel(container.routerLive, onCreated = { container.routerContext.refresh() }) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.add_router), onBack = onBack) },
    ) { inner ->
        Column(
            Modifier.padding(inner).fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            val created = ui.created
            if (created != null) {
                Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.onPrimaryContainer)) {
                    Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(stringResource(R.string.ui_router_added), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.ExtraBold)
                        Text(created.router.label.ifBlank { ui.form.name }, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        Text(
                            stringResource(R.string.ui_paste_the_line_below_in_the),
                            style = MaterialTheme.typography.bodyMedium,
                        )
                    }
                }
                SectionCard(stringResource(R.string.ui_bootstrap_line)) {
                    Text(
                        stringResource(R.string.ui_shown_once_it_is_never_saved),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    PortsOffNotice(ui.form.wanInterface, ui.form.lanPorts)
                    BootstrapCommandBlock(created.join)
                }
                val id = created.router.key
                if (id.isNotBlank()) {
                    Button(onClick = { onOpenRouter(id) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_watch_setup_progress), maxLines = 1) }
                }
                OutlinedButton(onClick = onBack, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.olt_adopt_ok), maxLines = 1) }
            } else {
                SectionCard(stringResource(R.string.ui_new_router)) {
                    OdinTextField(
                        ui.form.name, { v -> vm.edit(RouterField.NAME) { it.copy(name = v) } },
                        label = { Text(stringResource(R.string.router_name)) }, singleLine = true,
                        isError = ui.fieldErrors[RouterField.NAME] != null,
                        supportingText = ui.fieldErrors[RouterField.NAME]?.let { t -> { Text(t) } },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    TextButton(onClick = vm::toggleAdvanced) { Text(if (ui.advanced) stringResource(R.string.ui_hide_settings) else stringResource(R.string.ui_network_settings), maxLines = 1) }
                }
                if (ui.advanced) RouterFormFields(ui.form, ui.fieldErrors, vm::edit, includeName = false)
                ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
                Button(onClick = vm::submit, enabled = ui.canSubmit, modifier = Modifier.fillMaxWidth()) {
                    Text(if (ui.busy) stringResource(R.string.ui_adding) else stringResource(R.string.add_router), maxLines = 1)
                }
            }
        }
    }
}

@Composable
fun EditRouterScreen(routerId: String, onBack: () -> Unit, onOpenPorts: ((routerName: String) -> Unit)? = null) {
    val container = LocalContainer.current
    val vm: EditRouterViewModel = viewModel(
        key = "edit-router-$routerId",
        factory = vmFactory {
            EditRouterViewModel(routerId, container.sites, container.routerLive, onSaved = { container.routerContext.refresh() })
        },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    androidx.compose.runtime.LaunchedEffect(ui.saved) { if (ui.saved) onBack() }
    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.router_settings), onBack = onBack) },
    ) { inner ->
        val form = ui.form
        when {
            form == null && ui.loadError != null -> ErrorState(ui.loadError.orEmpty(), vm::load, Modifier.padding(inner))
            form == null -> CenteredLoading(Modifier.padding(inner))
            else -> Column(
                Modifier.padding(inner).fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                customerPortLine(ui.customerPort)?.let {
                    Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                RouterFormFields(
                    form, ui.fieldErrors, vm::edit, ports = ui.ports,
                    portsReadOnly = true,
                    onOpenPorts = onOpenPorts?.let { open -> { open(form.name) } },
                )
                ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
                Button(onClick = vm::save, enabled = ui.canSave, modifier = Modifier.fillMaxWidth()) {
                    Text(if (ui.busy) stringResource(R.string.saving) else stringResource(R.string.action_save), maxLines = 1)
                }
                ui.fieldErrors[RouterField.CONFIRM_NAME]?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
                if (ui.confirmLan) {
                    androidx.compose.material3.AlertDialog(
                        onDismissRequest = vm::cancelConfirm,
                        title = { Text(stringResource(R.string.ui_change_the_admin_lan_ports)) },
                        text = {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text(RouterFormCopy.LAN_CONFIRM + if (ui.autoFixesPaused) " " + RouterFormCopy.PAUSED_NOTE else "")
                                Text("Type the router name (${ui.original?.name.orEmpty()}) to confirm.", style = MaterialTheme.typography.bodySmall)
                                OdinTextField(
                                    value = ui.typedName,
                                    onValueChange = vm::setTypedName,
                                    singleLine = true,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                            }
                        },
                        confirmButton = { TextButton(onClick = vm::confirmLanSave, enabled = vm.canConfirmLan()) { Text(stringResource(R.string.ui_change_it)) } },
                        dismissButton = { TextButton(onClick = vm::cancelConfirm) { Text(stringResource(R.string.action_cancel)) } },
                    )
                }
                if (ui.confirmOlt) {
                    androidx.compose.material3.AlertDialog(
                        onDismissRequest = vm::cancelConfirm,
                        title = { Text(stringResource(R.string.ui_change_the_olt_setting)) },
                        text = { Text(RouterFormCopy.OLT_CONFIRM + stringResource(R.string.ui_the_server_moves_the_port_and) + if (ui.autoFixesPaused) " " + RouterFormCopy.PAUSED_NOTE else "") },
                        confirmButton = { TextButton(onClick = vm::confirmSave) { Text(stringResource(R.string.ui_change_it)) } },
                        dismissButton = { TextButton(onClick = vm::cancelConfirm) { Text(stringResource(R.string.action_cancel)) } },
                    )
                }
            }
        }
    }
}

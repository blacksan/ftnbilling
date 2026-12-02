package ke.co.ftw.ftnadmin.ui.customers.add

import androidx.compose.ui.semantics.Role
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.ui.designsystem.theme.GeistMono
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Button
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import androidx.compose.material3.CardDefaults
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.data.routers.Client
import ke.co.ftw.ftnadmin.domain.ServicePackage
import ke.co.ftw.ftnadmin.ui.components.ApartmentField
import ke.co.ftw.ftnadmin.ui.components.ApartmentPickerSheet
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.SwitchRow
import ke.co.ftw.ftnadmin.ui.components.StatusDot
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.components.formatDuration
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import ke.co.ftw.ftnadmin.ui.customers.macConflictText

@Composable
fun AddCustomerScreen(routerId: String?, mac: String?, onBack: () -> Unit, onOpenAccount: (String) -> Unit) {
    val container = LocalContainer.current
    val vm: AddCustomerViewModel = viewModel(
        key = "add-customer-${routerId.orEmpty()}-${mac.orEmpty()}",
        factory = vmFactory {
            AddCustomerViewModel(
                container.accounts, container.routerLive, container.sites, container.apartments,
                initialRouterId = routerId ?: container.routerContext.selection.value,
                initialMac = mac,
            )
        },
    )
    val ui by vm.state.collectAsStateWithLifecycle()

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.add_customer), onBack = onBack) },
        bottomBar = {
            if (ui.added == null) {
                Surface(color = MaterialTheme.colorScheme.surfaceContainer, tonalElevation = 3.dp) {
                    Button(
                        onClick = vm::submit,
                        enabled = ui.canSubmit,
                        modifier = Modifier.fillMaxWidth().navigationBarsPadding().padding(16.dp),
                    ) {
                        Text(if (ui.submitting) stringResource(R.string.creating) else if (ui.activate) stringResource(R.string.ui_create_and_activate) else stringResource(R.string.ui_create_customer), fontWeight = FontWeight.ExtraBold, maxLines = 1)
                    }
                }
            }
        },
    ) { inner ->
        if (ui.confirmNoAddress) {
            AlertDialog(
                onDismissRequest = vm::cancelConfirmNoAddress,
                title = { Text(stringResource(R.string.ui_no_address_yet)) },
                text = { Text(stringResource(R.string.ui_this_device_has_never_asked_for)) },
                confirmButton = { TextButton(onClick = vm::confirmCreateWithoutAddress) { Text(stringResource(R.string.ui_create_anyway)) } },
                dismissButton = { TextButton(onClick = vm::cancelConfirmNoAddress) { Text(stringResource(R.string.action_cancel)) } },
            )
        }
        Column(
            Modifier.padding(inner).fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            val added = ui.added
            if (added != null) {
                ResultCard(added, onOpen = { onOpenAccount(added.account.id) }, onAnother = vm::addAnother, onRecheck = vm::recheck, onDone = onBack)
            } else {
                Form(ui, vm)
            }
        }
    }
}

@Composable
private fun StepCard(number: Int, title: String, content: @Composable () -> Unit) {
    OdinCard(
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Surface(shape = MaterialTheme.shapes.extraLarge, color = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.onPrimaryContainer) {
                    Text(number.toString(), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.ExtraBold, modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp))
                }
                Text(title, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.ExtraBold)
            }
            content()
        }
    }
}

@Composable
private fun Form(ui: AddCustomerUiState, vm: AddCustomerViewModel) {
    var picking by rememberSaveable { mutableStateOf(false) }
    StepCard(1, "Customer") {
        OdinTextField(ui.tenant, vm::onTenant, label = { Text(stringResource(R.string.label_name)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OdinTextField(
            ui.phone, vm::onPhone, label = { Text(stringResource(R.string.label_phone)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
            modifier = Modifier.fillMaxWidth(),
        )
    }
    StepCard(2, "Apartment and house number") {
        when (val a = ui.apartments) {
            Loadable.Loading -> LoadingSpinner()
            is Loadable.Failed -> Text(a.message, color = MaterialTheme.colorScheme.error)
            is Loadable.Ready -> if (a.value.isEmpty()) {
                Text(stringResource(R.string.ui_no_apartments_yet_create_one_on), color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else {
                ApartmentField(selected = ui.apartment, onClick = { picking = true })
                if (picking) {
                    ApartmentPickerSheet(
                        apartments = a.value,
                        selectedId = ui.apartmentId,
                        onSelect = { apt ->
                            vm.onApartment(apt.id)
                            picking = false
                        },
                        onDismiss = { picking = false },
                    )
                }
            }
        }
        OdinTextField(
            ui.unit, vm::onUnit, label = { Text(stringResource(R.string.house_number)) }, placeholder = { Text("B4") }, singleLine = true,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Characters),
            modifier = Modifier.fillMaxWidth(),
        )
    }
    StepCard(3, "Plan") {
        when (val p = ui.packages) {
            Loadable.Loading -> if (ui.apartmentId == null) {
                Text(stringResource(R.string.ui_choose_the_apartment_first), color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else {
                LoadingSpinner()
            }
            is Loadable.Failed -> Text(p.message, color = MaterialTheme.colorScheme.error)
            is Loadable.Ready -> if (p.value.isEmpty()) {
                Text(stringResource(R.string.ui_no_plans_for_this_router), color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else {
                p.value.forEach { pk -> PackageCard(pk, selected = pk.id == ui.packageId, onClick = { vm.onPackage(pk.id) }) }
            }
        }
    }
    if (ui.apartment != null) {
        val rs = ui.apartmentRouters
        StepCard(4, "Router") {
            when {
                rs.isEmpty() -> Text(
                    stringResource(R.string.apartment_no_router),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodyMedium,
                )
                // One router: chosen automatically.
                rs.size == 1 -> Text(stringResource(R.string.ui_only_router_of_apartment, rs.first().label), style = MaterialTheme.typography.bodyLarge)
                else -> ChipRow(horizontalPadding = 0.dp, exclusive = true) {
                    rs.forEach { r ->
                        PillChip(
                            selected = r.key == ui.routerId,
                            onClick = { vm.setRouter(r.key) },
                            leadingIcon = { StatusDot(r.online, size = 10.dp) },
                            label = { ChipLabel(r.label) },
                            role = Role.RadioButton,
                        )
                    }
                }
            }
            if (ui.routers.firstOrNull { it.key == ui.routerId }?.online == false) {
                Text(
                    stringResource(R.string.ui_this_router_is_offline_the_customer),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
    StepCard(5, "Device MAC") {
        val clipboard = LocalClipboardManager.current
        OdinTextField(
            ui.macInput, vm::onMac, label = { Text(stringResource(R.string.mac_address)) }, singleLine = true,
            isError = ui.macError != null || ui.macOwner != null || ui.macOther != null,
            supportingText = {
                Text(
                    ui.macError ?: if (ui.macValid) stringResource(R.string.ui_valid_mac) else stringResource(R.string.ui_paste_it_type_it_or_pick),
                    maxLines = 2,
                )
            },
            textStyle = MaterialTheme.typography.bodyLarge.copy(fontFamily = GeistMono),
            trailingIcon = { TextButton(onClick = { clipboard.getText()?.text?.let(vm::onMac) }) { Text(stringResource(R.string.ui_paste), maxLines = 1, softWrap = false) } },
            modifier = Modifier.fillMaxWidth(),
        )
        ui.macOwner?.let { o ->
            Text(macConflictText(o), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
        }
        ui.macOther?.let { o ->
            Text(
                "${o.text}. A MAC of one apartment is never set up in another. Move that customer from the New devices page, or use another device.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
            )
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.ui_devices_on_this_router_now), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            IconButton(onClick = vm::refreshDevices) { Icon(OdinIcons.Sync, contentDescription = "Refresh devices") }
        }
        OdinTextField(
            ui.deviceQuery, vm::onDeviceQuery, singleLine = true,
            placeholder = { Text(stringResource(R.string.ui_search_mac_vendor_host_or_ip), maxLines = 1) },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
            modifier = Modifier.fillMaxWidth(),
        )
        when (val d = ui.devices) {
            Loadable.Loading -> LoadingSpinner()
            is Loadable.Failed -> Text(d.message, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            is Loadable.Ready -> {
                val shown = ui.shownDevices
                if (shown.isEmpty()) {
                    Text(
                        if (d.value.isEmpty()) stringResource(R.string.ui_no_unregistered_devices_are_online_plug) else stringResource(R.string.ui_no_device_matches),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    shown.take(30).forEach { c -> DeviceCard(c, selected = c.mac.equals(ui.macInput.trim(), ignoreCase = true), onClick = { vm.pickDevice(c) }) }
                }
            }
        }
    }
    OdinCard(modifier = Modifier.fillMaxWidth()) {
        Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                SwitchRow(checked = ui.activate, onChange = vm::onActivate, label = stringResource(R.string.ui_activate_now))
                Text(
                    stringResource(R.string.ui_starts_the_plan_straight_away_off),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
    ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
}

@Composable
private fun PackageCard(p: ServicePackage, selected: Boolean, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    OdinCard(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) scheme.primaryContainer else scheme.surfaceContainerHighest,
            contentColor = if (selected) scheme.onPrimaryContainer else scheme.onSurface,
        ),
        border = if (selected) BorderStroke(2.dp, scheme.primary) else null,
    ) {
        Row(Modifier.padding(CardPadding).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Column(Modifier.weight(1f)) {
                Text(p.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.ExtraBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text("${p.speedMbps} Mbps  |  ${formatDuration(p.durationMin)}", style = MaterialTheme.typography.bodyMedium)
            }
            Text(formatKes(p.priceKes), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.ExtraBold, maxLines = 1, softWrap = false)
            if (selected) Icon(OdinIcons.Check, contentDescription = "Selected")
        }
    }
}

@Composable
private fun DeviceCard(c: Client, selected: Boolean, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    OdinCard(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) scheme.tertiaryContainer else scheme.surfaceContainerHighest,
            contentColor = if (selected) scheme.onTertiaryContainer else scheme.onSurface,
        ),
        border = if (selected) BorderStroke(2.dp, scheme.tertiary) else null,
    ) {
        Row(Modifier.padding(CardPadding).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            StatusDot(c.online, size = 10.dp)
            Column(Modifier.weight(1f)) {
                Text(c.mac, style = MaterialTheme.typography.bodyLarge.copy(fontFamily = GeistMono), fontWeight = FontWeight.Bold, maxLines = 1)
                Text(
                    listOf(c.vendor, c.hostName, c.ip).filter { it.isNotBlank() }.joinToString("  |  ").ifBlank { stringResource(R.string.settings_unknown_device) },
                    style = MaterialTheme.typography.bodySmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (selected) Icon(OdinIcons.Check, contentDescription = "Selected")
        }
    }
}

@Composable
private fun ResultCard(a: AddedCustomer, onOpen: () -> Unit, onAnother: () -> Unit, onRecheck: () -> Unit, onDone: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val (container, content) = when (a.status) {
        ProvisionStatus.Provisioned -> ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme.extended.let { it.successContainer to it.onSuccessContainer }
        ProvisionStatus.Queued, ProvisionStatus.Working -> ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme.extended.let { it.warningContainer to it.onWarningContainer }
        is ProvisionStatus.Failed -> scheme.errorContainer to scheme.onErrorContainer
    }
    OdinCard(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = container, contentColor = content)) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                when (a.status) {
                    ProvisionStatus.Provisioned -> Icon(OdinIcons.Check, contentDescription = null)
                    ProvisionStatus.Working -> LoadingSpinner(Modifier.padding(4.dp))
                    else -> Unit
                }
                Text(a.status.label, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.ExtraBold, modifier = Modifier.weight(1f))
            }
            if (a.status is ProvisionStatus.Failed) Text(a.status.reason, style = MaterialTheme.typography.bodyMedium)
            if (a.status == ProvisionStatus.Queued) {
                Text(
                    stringResource(R.string.ui_the_router_is_offline_or_busy),
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
        }
    }
    OdinCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.ui_customer_created), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.ExtraBold)
            LabeledValue(stringResource(R.string.apartment), a.account.apartment?.name.orEmpty())
            LabeledValue(stringResource(R.string.house_number), a.account.unitLabel)
            if (a.account.tenant.isNotBlank()) LabeledValue(stringResource(R.string.label_name), a.account.tenant)
            LabeledValue(stringResource(R.string.ui_code), a.account.code)
            LabeledValue(stringResource(R.string.label_router), a.account.routerLabel)
            LabeledValue(stringResource(R.string.ui_mac), a.account.mac)
            a.account.pkg?.let { LabeledValue(stringResource(R.string.label_plan), it.name) }
            a.account.router?.let { r ->
                LabeledValue(stringResource(R.string.label_lease), r.leaseStatus.replaceFirstChar { it.uppercase() })
                if (r.suspendedOnRouter) StatusChip(stringResource(R.string.ui_waiting_for_payment), Tone.Warn)
            }
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Button(onClick = onOpen, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_open_customer), maxLines = 1) }
        if (a.status == ProvisionStatus.Queued || a.status is ProvisionStatus.Failed) {
            FilledTonalButton(onClick = onRecheck, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_check_again), maxLines = 1) }
        }
        FilledTonalButton(onClick = onAnother, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_add_another_customer), maxLines = 1) }
        TextButton(onClick = onDone, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.olt_adopt_ok), maxLines = 1) }
    }
}

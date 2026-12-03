package ke.co.ftw.ftnadmin.ui.more

import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.AssistChip
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.components.StatusDot
import ke.co.ftw.ftnadmin.ui.components.TabScaffold
import ke.co.ftw.ftnadmin.ui.designsystem.component.IconRow
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.OverlineLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.RowGroup
import ke.co.ftw.ftnadmin.ui.designsystem.component.RowTone
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MoreScreen(
    user: UserInfo,
    onAlerts: () -> Unit,
    onSetupChecks: (String) -> Unit,
    onRouterSetup: (String) -> Unit,
    onEquipment: () -> Unit,
    onNewDevices: () -> Unit,
    onApartments: () -> Unit,
    onAlertList: () -> Unit,
    onSettings: () -> Unit,
) {
    val container = LocalContainer.current
    val ctx = container.routerContext
    val vm: RouterActionsViewModel = viewModel(
        factory = vmFactory { RouterActionsViewModel(container.siteSetup, ctx.selection, ctx.routers, user) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    val routers by ctx.routers.collectAsStateWithLifecycle()
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(ui.message) {
        ui.message?.let {
            snack.showSnackbar(it)
            vm.clearMessage()
        }
    }
    val id = ui.routerId
    val s = MaterialTheme.colorScheme

    TabScaffold(title = stringResource(R.string.tab_more), onAlerts = onAlerts, snackbarHost = { SnackbarHost(snack) }) { inner ->
        Column(
            Modifier.padding(inner).fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            OverlineLabel(
                if (ui.routerName.isNotBlank()) "Router actions \u00B7 ${ui.routerName}" else stringResource(R.string.ui_router_actions),
                Modifier.padding(start = 4.dp, top = 8.dp),
            )
            if (id == null) {
                Text(
                    stringResource(R.string.ui_pick_a_router_to_use_these),
                    style = MaterialTheme.typography.bodyMedium,
                    color = s.onSurfaceVariant,
                )
                // Choosing a router is an action, not a filter: assist chips, wrapping so every router is in view.
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    (routers as? Loadable.Ready)?.value.orEmpty().forEach { r ->
                        AssistChip(
                            onClick = { ctx.select(r.key) },
                            leadingIcon = { StatusDot(r.online, size = 10.dp) },
                            label = { Text(r.label) },
                        )
                    }
                }
            } else {
                val rows = buildList<@Composable () -> Unit> {
                    add { IconRow(OdinIcons.Wrench, stringResource(R.string.ui_setup_and_checks), stringResource(R.string.ui_router_checks_and_fixes), onClick = { onSetupChecks(id) }) }
                    add { IconRow(OdinIcons.Info, stringResource(R.string.ui_router_page), stringResource(R.string.ui_status_setup_steps_bootstrap_line_and), onClick = { onRouterSetup(id) }) }
                    if (user.canWrite) {
                        add {
                            IconRow(
                                OdinIcons.Check, if (ui.busy == "recheck") stringResource(R.string.ui_recheck_2) else stringResource(R.string.ui_recheck), stringResource(R.string.ui_read_every_check_from_the_router),
                                onClick = { vm.recheck() }, enabled = ui.busy != "recheck",
                            )
                        }
                        add {
                            IconRow(
                                OdinIcons.Sync, if (ui.busy == "resync") stringResource(R.string.ui_resync_2) else stringResource(R.string.ui_resync), stringResource(R.string.ui_re_apply_every_customer_to_the),
                                onClick = { vm.resync() }, enabled = ui.busy != "resync",
                            )
                        }
                    }
                    if (user.isOwner) {
                        add {
                            IconRow(
                                OdinIcons.Power, if (ui.busy == "reboot") stringResource(R.string.ui_reboot_2) else stringResource(R.string.ui_reboot), stringResource(R.string.ui_restarts_the_router_type_its_name),
                                onClick = { vm.openReboot() }, tone = RowTone.Error, enabled = ui.busy != "reboot",
                            )
                        }
                    }
                }
                RowGroup(rows = rows)
                if (!user.isOwner) {
                    Text(stringResource(R.string.ui_reboot_is_for_owners), style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant)
                }
            }

            OverlineLabel(stringResource(R.string.ui_manage), Modifier.padding(start = 4.dp, top = 8.dp))
            RowGroup(
                rows = listOf<@Composable () -> Unit>(
                    { IconRow(OdinIcons.Router, stringResource(R.string.equipment), stringResource(R.string.ui_routers_olts_onus_and_other_equipment), onClick = onEquipment) },
                    { IconRow(OdinIcons.Device, stringResource(R.string.new_devices), stringResource(R.string.new_devices_on_router_sub), onClick = onNewDevices) },
                    { IconRow(OdinIcons.Building, stringResource(R.string.apartments), stringResource(R.string.ui_apartments_their_routers_houses_caretaker_and), onClick = onApartments) },
                    { IconRow(OdinIcons.Bell, stringResource(R.string.alerts), stringResource(R.string.ui_open_alerts_and_muted_routers), onClick = onAlertList, tone = RowTone.Warning) },
                    { IconRow(OdinIcons.Sliders, stringResource(R.string.ui_app_settings), stringResource(R.string.ui_theme_app_lock_updates_devices_and), onClick = onSettings) },
                ),
            )
        }
    }

    if (ui.rebootDialog) {
        AlertDialog(
            onDismissRequest = vm::closeReboot,
            title = { Text("Reboot ${ui.routerName}?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(stringResource(R.string.ui_customers_on_this_router_lose_internet))
                    OdinTextField(
                        ui.typedName, vm::setTypedName, label = { Text(ui.routerName.ifBlank { stringResource(R.string.router_name) }) }, singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = { TextButton(onClick = vm::reboot, enabled = vm.canReboot()) { Text(stringResource(R.string.ui_reboot), maxLines = 1) } },
            dismissButton = { TextButton(onClick = vm::closeReboot) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

package ke.co.ftw.ftnadmin.ui.more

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
import ke.co.ftw.ftnadmin.ui.common.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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
import ke.co.ftw.ftnadmin.ui.common.ChipLabel
import ke.co.ftw.ftnadmin.ui.common.ChipRow
import ke.co.ftw.ftnadmin.ui.common.Loadable
import ke.co.ftw.ftnadmin.ui.common.LocalContainer
import ke.co.ftw.ftnadmin.ui.common.StatusDot
import ke.co.ftw.ftnadmin.ui.common.TabScaffold
import ke.co.ftw.ftnadmin.ui.common.IconRow
import ke.co.ftw.ftnadmin.ui.common.OdinIcons
import ke.co.ftw.ftnadmin.ui.common.OverlineLabel
import ke.co.ftw.ftnadmin.ui.common.RowGroup
import ke.co.ftw.ftnadmin.ui.common.RowTone
import ke.co.ftw.ftnadmin.ui.common.vmFactory
import ke.co.ftw.ftnadmin.ui.theme.AppTheme

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MoreScreen(
    user: UserInfo,
    onAlerts: () -> Unit,
    onSetupChecks: (String) -> Unit,
    onRouterSetup: (String) -> Unit,
    onEquipment: () -> Unit,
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

    TabScaffold(title = "More", onAlerts = onAlerts, snackbarHost = { SnackbarHost(snack) }) { inner ->
        Column(
            Modifier.padding(inner).fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            OverlineLabel(
                if (ui.routerName.isNotBlank()) "Router actions \u00B7 ${ui.routerName}" else "Router actions",
                Modifier.padding(start = 4.dp, top = 8.dp),
            )
            if (id == null) {
                Text(
                    "Pick a router to use these actions, here or in the top bar.",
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
                    add { IconRow(OdinIcons.Wrench, "Setup and checks", "Router checks and fixes", onClick = { onSetupChecks(id) }) }
                    add { IconRow(OdinIcons.Info, "Router page", "Status, setup steps, bootstrap line and reset", onClick = { onRouterSetup(id) }) }
                    if (user.canWrite) {
                        add {
                            IconRow(
                                OdinIcons.Check, if (ui.busy == "recheck") "Recheck..." else "Recheck", "Read every check from the router again",
                                onClick = { vm.recheck() }, enabled = ui.busy != "recheck",
                            )
                        }
                        add {
                            IconRow(
                                OdinIcons.Sync, if (ui.busy == "resync") "Resync..." else "Resync", "Re-apply every customer to the router",
                                onClick = { vm.resync() }, enabled = ui.busy != "resync",
                            )
                        }
                    }
                    if (user.isOwner) {
                        add {
                            IconRow(
                                OdinIcons.Power, if (ui.busy == "reboot") "Reboot..." else "Reboot", "Restarts the router. Type its name to confirm.",
                                onClick = { vm.openReboot() }, tone = RowTone.Error, enabled = ui.busy != "reboot",
                            )
                        }
                    }
                }
                RowGroup(rows = rows)
                if (!user.isOwner) {
                    Text("Reboot is for owners.", style = MaterialTheme.typography.bodySmall, color = s.onSurfaceVariant)
                }
            }

            OverlineLabel("Manage", Modifier.padding(start = 4.dp, top = 8.dp))
            RowGroup(
                rows = listOf<@Composable () -> Unit>(
                    { IconRow(OdinIcons.Router, "Equipment", "Routers, OLTs, ONUs and other equipment", onClick = onEquipment) },
                    { IconRow(OdinIcons.Building, "Apartments", "Apartments, their routers, houses, caretaker and landlord", onClick = onApartments) },
                    { IconRow(OdinIcons.Bell, "Alerts", "Open alerts and muted routers", onClick = onAlertList, tone = RowTone.Warning) },
                    { IconRow(OdinIcons.Sliders, "App settings", "Theme, app lock, updates, devices and sign out", onClick = onSettings) },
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
                    Text("Customers on this router lose internet for about a minute. Type the router name to continue.")
                    OutlinedTextField(
                        ui.typedName, vm::setTypedName, label = { Text(ui.routerName.ifBlank { "Router name" }) }, singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = { TextButton(onClick = vm::reboot, enabled = vm.canReboot()) { Text("Reboot", maxLines = 1) } },
            dismissButton = { TextButton(onClick = vm::closeReboot) { Text("Cancel") } },
        )
    }
}

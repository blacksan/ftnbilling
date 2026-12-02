package ke.co.ftw.ftnadmin.ui.routers.setup

import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.data.sites.JoinCommand
import ke.co.ftw.ftnadmin.data.sites.SetupState
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone

/** The four setup steps (script fetched, tunnel up, server login, checks green) and what to do next. */
@Composable
fun SetupStepsCard(ui: RouterSetupUiState, onRetry: () -> Unit, onChecks: () -> Unit) {
    SectionCard(stringResource(R.string.ui_setup)) {
        when (val c = ui.setup) {
            Loadable.Loading -> Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
            is Loadable.Failed -> {
                Text(c.message, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
                FilledTonalButton(onClick = onRetry, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.action_try_again)) }
            }
            is Loadable.Ready -> {
                val s = c.value
                ChipRow(horizontalPadding = 0.dp) {
                    StatusChip(
                        SetupState.label(s.state),
                        when (s.state) {
                            SetupState.READY -> Tone.Good
                            SetupState.ONLINE -> Tone.Warn
                            else -> Tone.Neutral
                        },
                    )
                    if (ui.stale) StatusChip(stringResource(R.string.ui_reconnecting), Tone.Warn)
                    if (s.checks.fail > 0) StatusChip("${s.checks.fail} failed", Tone.Bad)
                }
                if (s.steps.isNotEmpty()) StepList(s.steps)
                if (s.nextAction.text.isNotBlank() && s.nextAction.kind != "none") {
                    Text(s.nextAction.text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
                }
                if (s.lastError.isNotBlank()) {
                    Text(s.lastError, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
                }
                s.join.report?.takeIf { !it.ok && it.lines.isNotEmpty() }?.let { r ->
                    Text(stringResource(R.string.ui_the_router_reported_a_problem), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.error)
                    CommandBox(r.lines.joinToString("\n"))
                }
                if (!s.allGreen) {
                    Text(
                        stringResource(R.string.ui_pull_down_to_refresh_this_page),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (s.nextAction.kind == "fix" || s.blockers.isNotEmpty() || s.allGreen) {
                    FilledTonalButton(onClick = onChecks, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ui_open_checks)) }
                }
            }
        }
    }
}

private const val DEFAULT_WAN = "ether1"
private const val DEFAULT_ADMIN = "ether2"

private fun adminPorts(lanPorts: String): List<String> =
    lanPorts.split(',').map { it.trim() }.filter { it.isNotEmpty() }.ifEmpty { listOf(DEFAULT_ADMIN) }

/** What a router built by the script has on: only the uplink and the admin port (same words as the web page). */
fun portsOffNotice(wanInterface: String, lanPorts: String): String =
    "After setup, only ${wanInterface.trim().ifEmpty { DEFAULT_WAN }} (internet) and ${adminPorts(lanPorts).joinToString(" and ")} (admin) are on. " +
        "Turn on the OLT and customer ports in the Ports tab, or customers stay offline."

/** Where the operator must be plugged in when the line is pasted. */
fun pasteAdminHint(lanPorts: String): String =
    "Be plugged into the admin port (${adminPorts(lanPorts).joinToString(" or ")}) when you paste the line: " +
        "every other port is switched off while the router builds itself."

/** The ports-off warning and the plug-in hint, shown with every setup line. */
@Composable
fun PortsOffNotice(wanInterface: String, lanPorts: String) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            portsOffNotice(wanInterface, lanPorts),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.error,
        )
        Text(
            pasteAdminHint(lanPorts),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** The one-line bootstrap command: the only RouterOS command the operator copies. */
@Composable
fun BootstrapLineCard(
    ui: RouterSetupUiState,
    isOwner: Boolean,
    onGet: () -> Unit,
    onHide: () -> Unit,
    wanInterface: String = "",
    lanPorts: String = "",
) {
    SectionCard(stringResource(R.string.ui_bootstrap_line)) {
        val line = ui.line
        val cmd = line.command
        when {
            !isOwner -> Text(
                stringResource(R.string.ui_only_an_owner_can_get_the),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            cmd == null -> {
                Text(
                    stringResource(R.string.ui_paste_one_line_in_the_terminal) +
                        stringResource(R.string.ui_getting_a_new_line_cancels_the),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                PortsOffNotice(wanInterface, lanPorts)
                line.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                Button(onClick = onGet, enabled = !line.busy, modifier = Modifier.fillMaxWidth()) {
                    Text(if (line.busy) stringResource(R.string.ui_getting_line) else stringResource(R.string.ui_get_bootstrap_line), maxLines = 1)
                }
            }
            else -> {
                PortsOffNotice(wanInterface, lanPorts)
                BootstrapCommandBlock(cmd)
                TextButton(onClick = onHide) { Text(stringResource(R.string.ui_hide_line)) }
            }
        }
    }
}

/**
 * The one-time line with its expiry and a Copy button. The no-certificate-check variant is secondary, collapsed under
 * "Certificate error?". Used by Add router, the router's Setup page and the Reset result.
 */
@Composable
fun BootstrapCommandBlock(cmd: JoinCommand) {
    var showNoCheck by rememberSaveable { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        val expiry = expiryText(cmd.expiresAt)
        if (expiry.isNotBlank()) Text(expiry, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
        CommandBox(cmd.command)
        CopyButton("Copy", cmd.command)
        if (cmd.commandNocheck.isNotBlank()) {
            TextButton(onClick = { showNoCheck = !showNoCheck }) {
                Text(if (showNoCheck) stringResource(R.string.ui_hide_certificate_options) else stringResource(R.string.ui_certificate_error), maxLines = 1)
            }
            if (showNoCheck) {
                Text(
                    stringResource(R.string.ui_use_this_only_if_the_router),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                CommandBox(cmd.commandNocheck)
                CopyButton("Copy without certificate check", cmd.commandNocheck)
            }
        }
    }
}

/** Owner-only danger card: wipes the router's join state on the server; the router is erased when a new line is pasted. */
@Composable
fun ResetRouterCard(onReset: () -> Unit) {
    SectionCard(stringResource(R.string.ui_reset_router)) {
        Text(
            stringResource(R.string.ui_forgets_this_router_s_keys_and) +
                stringResource(R.string.ui_the_router_itself_is_erased_only),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Button(
            onClick = onReset,
            modifier = Modifier.fillMaxWidth(),
            colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error, contentColor = MaterialTheme.colorScheme.onError),
        ) { Text(stringResource(R.string.ui_reset_router), maxLines = 1) }
    }
}

@Composable
fun ResetRouterDialog(ui: RouterSetupUiState, canReset: Boolean, onTyped: (String) -> Unit, onConfirm: () -> Unit, onClose: () -> Unit) {
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text("Reset ${ui.routerName.ifBlank { "router" }}?") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.ui_the_server_forgets_this_router_and))
                OdinTextField(
                    ui.typedName, onTyped, label = { Text(ui.routerName.ifBlank { stringResource(R.string.router_name) }) }, singleLine = true,
                    isError = ui.resetError != null,
                    supportingText = ui.resetError?.let { e -> { Text(e) } },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        },
        confirmButton = { TextButton(onClick = onConfirm, enabled = canReset) { Text(if (ui.resetBusy) stringResource(R.string.ui_resetting) else stringResource(R.string.ui_reset), maxLines = 1) } },
        dismissButton = { TextButton(onClick = onClose) { Text(stringResource(R.string.action_cancel)) } },
    )
}

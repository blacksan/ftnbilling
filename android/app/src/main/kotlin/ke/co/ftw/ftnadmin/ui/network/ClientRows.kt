package ke.co.ftw.ftnadmin.ui.network

import ke.co.ftw.ftnadmin.ui.designsystem.component.DangerButton
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.data.routers.Client
import ke.co.ftw.ftnadmin.data.routers.NetInterface
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.ui.designsystem.component.MonoText
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.components.StatusDot
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatBps
import ke.co.ftw.ftnadmin.ui.common.formatBytes

/** Collapsed: who, address, state. Expanded: lease, queue, usage, port, last seen and the actions. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ClientRow(
    c: Client,
    expanded: Boolean,
    busy: Boolean,
    canWrite: Boolean,
    onToggle: () -> Unit,
    onOpen: () -> Unit,
    onChangeMac: () -> Unit,
    onSuspend: () -> Unit,
    onResync: () -> Unit,
    onCreate: () -> Unit,
    onDismiss: () -> Unit,
) {
    OdinCard(
        onClick = onToggle,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                // the dot says Online to TalkBack; offline is said (and shown) by the Offline chip below
                StatusDot(c.online, size = 12.dp, describe = c.online)
                Column(Modifier.weight(1f)) {
                    Text(c.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    // an ONU is identified by its TR-069 serial; with none yet, its label MAC reads "awaiting TR-069"
                    if (c.tenant.isNotBlank()) Text(c.tenant, style = MaterialTheme.typography.bodyMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    if (c.isFlat && c.identifier.isNotBlank()) {
                        MonoText(c.identifier, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (c.awaitingTr069) Text(stringResource(R.string.ui_awaiting_tr069), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
                    // IP and MAC each on their own line, in mono, and never cut: a MAC is typed into the router.
                    if (c.ip.isNotBlank()) MonoText(c.ip, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (c.mac.isNotBlank()) MonoText(c.mac, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Icon(if (expanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown, contentDescription = stringResource(if (expanded) R.string.collapse else R.string.expand))
            }
            ChipRow(horizontalPadding = 0.dp) {
                if (!c.isFlat) StatusChip(stringResource(R.string.filter_unregistered), Tone.Warn)
                if (!c.online) StatusChip(stringResource(R.string.state_offline), Tone.Neutral)
                if (c.equipment.isNotBlank()) StatusChip(c.equipment, Tone.Neutral)
                if (c.vendor.isNotBlank()) StatusChip(c.vendor, Tone.Neutral)
                if (c.suspendedOnRouter) StatusChip(stringResource(R.string.walled), Tone.Bad)
                if (c.isFlat && !c.inSync) StatusChip(stringResource(R.string.out_of_sync), Tone.Warn)
            }
            AnimatedVisibility(expanded) {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    LabeledValue(stringResource(R.string.label_lease), c.leaseStatus.replaceFirstChar { it.uppercase() })
                    if (c.queueLimit.isNotBlank()) LabeledValue(stringResource(R.string.ui_speed_limit), c.queueLimit)
                    LabeledValue(stringResource(R.string.ui_now), "down ${formatBps(c.downBps)}, up ${formatBps(c.upBps)}")
                    if (c.isFlat) {
                        LabeledValue(stringResource(R.string.ui_usage_today), formatBytes(c.usageTodayBytes))
                        LabeledValue(stringResource(R.string.ui_usage_this_month), formatBytes(c.usageMonthBytes))
                    }
                    if (c.port.isNotBlank()) LabeledValue(stringResource(R.string.label_port), c.port)
                    if (c.hostName.isNotBlank()) LabeledValue(stringResource(R.string.ui_host_name), c.hostName)
                    if (c.groupMacs.isNotEmpty()) LabeledValue(stringResource(R.string.ui_other_macs), c.groupMacs.joinToString(", "))
                    LabeledValue(stringResource(R.string.label_last_seen), ageText(c.lastSeen))
                    if (canWrite) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            if (c.isFlat && c.accountId.isNotBlank()) {
                                Button(onClick = onOpen) { Text(stringResource(R.string.ui_open_customer), maxLines = 1, softWrap = false) }
                                DangerButton(onClick = onSuspend, enabled = !busy) {
                                    Text(if (c.suspendedOnRouter) stringResource(R.string.action_unsuspend) else stringResource(R.string.action_suspend), maxLines = 1, softWrap = false)
                                }
                                FilledTonalButton(onClick = onResync, enabled = !busy) { Text(stringResource(R.string.ui_resync), maxLines = 1, softWrap = false) }
                                TextButton(onClick = onChangeMac) { Text(stringResource(R.string.change_mac), maxLines = 2) }
                            } else if (!c.isFlat) {
                                // an ONU of the register that is not in stock is attached on the web, like New devices
                                Button(onClick = onCreate, enabled = !c.notCreatable) { Text(stringResource(R.string.ui_create_customer), maxLines = 1, softWrap = false) }
                                DangerButton(onClick = onDismiss, enabled = !busy) { Text(stringResource(R.string.ui_dismiss), maxLines = 1, softWrap = false) }
                            }
                        }
                    } else if (c.isFlat && c.accountId.isNotBlank()) {
                        TextButton(onClick = onOpen) { Text(stringResource(R.string.ui_open_customer), maxLines = 1, softWrap = false) }
                    }
                }
            }
        }
    }
}

@Composable
internal fun InterfaceRow(i: NetInterface, expanded: Boolean, onToggle: () -> Unit) {
    OdinCard(
        onClick = onToggle,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                StatusDot(if (i.disabled) null else i.running, size = 12.dp)
                Column(Modifier.weight(1f)) {
                    Text(i.name, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text(
                        if (i.rxBps != null || i.txBps != null) "down ${formatBps(i.rxBps ?: 0)}, up ${formatBps(i.txBps ?: 0)}" else stringResource(R.string.ui_rates_appear_after_the_next_refresh),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Icon(if (expanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown, contentDescription = stringResource(if (expanded) R.string.collapse else R.string.expand))
            }
            ChipRow(horizontalPadding = 0.dp) {
                StatusChip(roleLabel(i.role), roleTone(i.role))
                StatusChip(if (i.disabled) stringResource(R.string.port_disabled) else if (i.running) stringResource(R.string.ui_running) else stringResource(R.string.ui_down), if (i.disabled) Tone.Neutral else if (i.running) Tone.Good else Tone.Bad)
                if (i.type.isNotBlank()) StatusChip(i.type, Tone.Neutral)
            }
            AnimatedVisibility(expanded) {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (i.comment.isNotBlank()) LabeledValue(stringResource(R.string.ui_comment), i.comment)
                    if (i.mac.isNotBlank()) LabeledValue(stringResource(R.string.ui_mac), i.mac, mono = true)
                    if (i.mtu > 0) LabeledValue(stringResource(R.string.ui_mtu), i.mtu.toString())
                    if (i.addresses.isNotEmpty()) LabeledValue(stringResource(R.string.ui_addresses), i.addresses.joinToString("\n"))
                    LabeledValue(stringResource(R.string.ui_received), formatBytes(i.rxBytes))
                    LabeledValue(stringResource(R.string.ui_sent), formatBytes(i.txBytes))
                    i.lastLinkUp?.let { LabeledValue(stringResource(R.string.ui_last_link_up), ageText(it)) }
                }
            }
        }
    }
}

internal fun roleLabel(role: String) = when (role) {
    "wan" -> "WAN"
    "olt" -> "OLT"
    "oltmgmt" -> "OLT management"
    "customer" -> "Customers"
    "tunnel" -> "Tunnel"
    "bench" -> "Bench"
    else -> "Other"
}

private fun roleTone(role: String) = when (role) {
    "wan" -> Tone.Good
    "olt", "oltmgmt", "customer" -> Tone.Neutral
    "bench" -> Tone.Warn
    else -> Tone.Neutral
}

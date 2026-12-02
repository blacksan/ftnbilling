package ke.co.ftw.ftnadmin.ui.onu

import ke.co.ftw.ftnadmin.ui.designsystem.component.DangerButton
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.imePadding
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.FormSheet
import ke.co.ftw.ftnadmin.ui.designsystem.component.CheckRow
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import ke.co.ftw.ftnadmin.data.onu.Onu
import ke.co.ftw.ftnadmin.data.onu.OnuTask
import ke.co.ftw.ftnadmin.data.onu.WifiReveal
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone

/** The "Wi-Fi" card of a house: the names the ONU reports, the state of the last request, Change Wi-Fi and Reboot ONU. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WifiCard(vm: WifiViewModel, canWrite: Boolean, modifier: Modifier = Modifier) {
    val ui by vm.state.collectAsStateWithLifecycle()
    SectionCard(stringResource(R.string.ui_wi_fi_and_onu), modifier) {
        when (val o = ui.onu) {
            Loadable.Loading -> Text(stringResource(R.string.ui_loading), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            is Loadable.Failed -> {
                Text(o.message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
                TextButton(onClick = vm::load) { Text(stringResource(R.string.action_try_again)) }
            }
            is Loadable.Ready -> {
                val onu = o.value.onu
                if (onu == null) {
                    Text(
                        stringResource(R.string.ui_no_onu_is_linked_to_this),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    OnuBody(onu, o.value.task ?: onu.lastTask, ui.error, canWrite, ui.busy, vm)
                }
            }
        }
    }
    if (ui.sheet) ChangeWifiSheet(ui.form, (ui.onu as? Loadable.Ready)?.value?.onu?.has5ghz ?: true, ui.busy, ui.error, vm)
    ui.reveal?.let { RevealDialog(it, vm::closeReveal) }
    if (ui.confirmReboot) {
        AlertDialog(
            onDismissRequest = vm::cancelReboot,
            title = { Text(stringResource(R.string.ui_reboot_the_onu)) },
            text = { Text(stringResource(R.string.ui_the_house_loses_internet_for_a)) },
            confirmButton = { TextButton(onClick = vm::reboot, enabled = !ui.busy) { Text(stringResource(R.string.ui_reboot)) } },
            dismissButton = { TextButton(onClick = vm::cancelReboot) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OnuBody(onu: Onu, task: OnuTask?, error: String?, canWrite: Boolean, busy: Boolean, vm: WifiViewModel) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        StatusChip(if (onu.online) stringResource(R.string.ui_onu_online) else stringResource(R.string.ui_onu_silent), if (onu.online) Tone.Good else Tone.Warn)
        if (onu.desired.changedOnDevice) StatusChip(stringResource(R.string.ui_changed_on_the_device), Tone.Warn)
        if (onu.isQuarantined) StatusChip(stringResource(R.string.ui_held_back_unexpected_place), Tone.Bad)
        if (onu.isWaitingForMac) StatusChip(stringResource(R.string.ui_waiting_for_mac), Tone.Bad)
        if (onu.sharedLoginOnly) StatusChip(stringResource(R.string.ui_shared_login_only), Tone.Neutral)
        if (onu.returned) StatusChip(stringResource(R.string.ui_returned_reset_on_next_check_in), Tone.Neutral)
    }
    if (onu.isQuarantined) {
        Text(
            stringResource(R.string.ui_this_onu_checked_in_from_an),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
    }
    onu.macWait?.let { w ->
        Text(
            "${w.text}. Nothing is sent to it yet. An owner can trust it in the router's ONUs.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
    }
    LabeledValue(stringResource(R.string.ui_onu_2), onu.title)
    LabeledValue(stringResource(R.string.serial), onu.serial, mono = true)
    onu.warnings.forEach { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
    if (onu.wifi.isEmpty()) {
        Text(stringResource(R.string.ui_the_onu_has_not_reported_its), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    onu.wifi.forEach { w -> LabeledValue("${w.band} GHz", if (w.enabled) w.ssid else "${w.ssid} (off)") }
    if (!onu.has5ghz && onu.wifi.isNotEmpty()) {
        Text(stringResource(R.string.ui_one_2_4_ghz_radio_one), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    if (onu.desired.changedOnDevice) {
        Text(
            stringResource(R.string.ui_the_wi_fi_name_on_the),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    task?.let {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.last_request), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            StatusChip(it.statusText, if (it.isFailed) Tone.Bad else if (it.isExpired) Tone.Warn else if (it.isQueued || it.isAccepted) Tone.Neutral else Tone.Good)
        }
        if (it.isAccepted) {
            Text(
                stringResource(R.string.ui_accepted_only_means_the_box_said),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
    error?.let { Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error) }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        FilledTonalButton(onClick = vm::refresh, enabled = !busy) { Text(stringResource(R.string.ui_refresh)) }
        if (canWrite && task != null && task.canConfirm) {
            Button(onClick = vm::confirm, enabled = !busy) { Text(stringResource(R.string.ui_it_works)) }
            DangerButton(onClick = vm::reject, enabled = !busy) { Text(stringResource(R.string.ui_it_didn_t_work)) }
        }
        if (canWrite && task != null && task.canCancel) {
            OutlinedButton(onClick = { vm.cancelTask(task.id) }, enabled = !busy) { Text(stringResource(R.string.ui_cancel_request)) }
        }
        if (canWrite) {
            FilledTonalButton(onClick = vm::showPassword, enabled = !busy) { Text(stringResource(R.string.ui_show_wi_fi_password)) }
            Button(onClick = vm::openSheet, enabled = !busy) { Text(stringResource(R.string.ui_change_wi_fi)) }
            FilledTonalButton(onClick = vm::askReboot, enabled = !busy) { Text(stringResource(R.string.ui_reboot_onu)) }
        }
    }
}

/** The Change Wi-Fi sheet: name and password (shown as typed, to avoid typos), and the 5 GHz options only when the ONU has a 5 GHz radio. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChangeWifiSheet(form: WifiForm, has5ghz: Boolean, busy: Boolean, error: String?, vm: WifiViewModel) {
    val both = form.same || !has5ghz
    FormSheet(
        title = stringResource(R.string.ui_change_wi_fi),
        onDismiss = vm::closeSheet,
        confirmLabel = stringResource(if (busy) R.string.ui_sending else R.string.ui_save_and_apply),
        onConfirm = vm::submit,
        confirmEnabled = !busy,
    ) {
            Text(
                stringResource(R.string.ui_saved_encrypted_it_is_put_back),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            OdinTextField(
                form.ssid, vm::onSsid, label = { Text(if (both) stringResource(R.string.ui_wi_fi_name) else stringResource(R.string.ui_2_4_ghz_name)) }, singleLine = true,
                isError = form.errors["ssid"] != null, supportingText = { form.errors["ssid"]?.let { Text(it) } }, modifier = Modifier.fillMaxWidth(),
            )
            OdinTextField(
                form.password, vm::onPassword, label = { Text(if (both) stringResource(R.string.new_password) else stringResource(R.string.ui_2_4_ghz_password)) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
                isError = form.errors["password"] != null, supportingText = { form.errors["password"]?.let { Text(it) } ?: Text(stringResource(R.string.ui_8_to_63_characters)) },
                modifier = Modifier.fillMaxWidth(),
            )
            if (has5ghz) {
                CheckRow(form.same, vm::onSame, stringResource(R.string.same_wifi_both_bands))
                if (!form.same) {
                    OdinTextField(
                        form.ssid5, vm::onSsid5, label = { Text(stringResource(R.string.ui_5_ghz_name)) }, singleLine = true,
                        isError = form.errors["ssid5"] != null, supportingText = { form.errors["ssid5"]?.let { Text(it) } }, modifier = Modifier.fillMaxWidth(),
                    )
                    OdinTextField(
                        form.password5, vm::onPassword5, label = { Text(stringResource(R.string.ui_5_ghz_password)) }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
                        isError = form.errors["password5"] != null, supportingText = { form.errors["password5"]?.let { Text(it) } },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
            error?.let { Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error) }
    }
}

/** The current Wi-Fi password of the house, in the clear: it is the customer's own Wi-Fi key. Closing forgets it. */
@Composable
private fun RevealDialog(reveal: WifiReveal, onClose: () -> Unit) {
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.ui_wi_fi_password)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                reveal.networks.forEach { k ->
                    val band = when (k.band) {
                        "2.4" -> "2.4 GHz"
                        "5" -> "5 GHz"
                        else -> "Wi-Fi"
                    }
                    Text(if (k.ssid.isBlank()) band else "$band: ${k.ssid}", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    SelectionContainer {
                        Text(
                            k.password.ifBlank { stringResource(R.string.ui_no_password_known) },
                            style = MaterialTheme.typography.titleMedium,
                            fontFamily = FontFamily.Monospace,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                    Text(
                        when (k.source) {
                            "onu" -> stringResource(R.string.ui_read_from_the_onu)
                            "saved" -> stringResource(R.string.ui_saved_here)
                            else -> ""
                        },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (reveal.note.isNotBlank()) {
                    Text(reveal.note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        },
        confirmButton = { TextButton(onClick = onClose) { Text(stringResource(R.string.settings_close)) } },
    )
}

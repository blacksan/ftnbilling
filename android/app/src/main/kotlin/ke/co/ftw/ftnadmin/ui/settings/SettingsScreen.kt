package ke.co.ftw.ftnadmin.ui.settings

import ke.co.ftw.ftnadmin.ui.designsystem.component.DangerButton
import androidx.activity.compose.LocalActivity
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Button
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.RadioRow
import ke.co.ftw.ftnadmin.ui.common.userRoleLabel
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.BuildConfig
import ke.co.ftw.ftnadmin.auth.AuthResult
import ke.co.ftw.ftnadmin.core.network.AuthState
import ke.co.ftw.ftnadmin.core.prefs.AppSettings
import ke.co.ftw.ftnadmin.core.prefs.ThemeMode
import ke.co.ftw.ftnadmin.domain.DeviceSession
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatDateTime
import ke.co.ftw.ftnadmin.core.result.vmFactory
import ke.co.ftw.ftnadmin.ui.designsystem.theme.supportsDynamicTheming
import ke.co.ftw.ftnadmin.ui.update.UpdateCard
import kotlinx.coroutines.launch

import ke.co.ftw.ftnadmin.ui.designsystem.component.IconRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.RowGroup
import ke.co.ftw.ftnadmin.ui.designsystem.component.RowTone
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionHeader
import ke.co.ftw.ftnadmin.ui.designsystem.component.SwitchRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.TintedIcon
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import androidx.compose.material3.FilledTonalButton
import androidx.compose.ui.tooling.preview.Preview
/** The label of a theme choice, from strings.xml. */
@Composable
private fun themeLabel(m: ThemeMode): String = stringResource(
    when (m) {
        ThemeMode.System -> R.string.theme_system
        ThemeMode.Light -> R.string.theme_light
        ThemeMode.Dark -> R.string.theme_dark
    },
)

/**
 * Settings: grouped cards of icon rows (the More screen's look) for Account, Signed-in devices, Security, Appearance and
 * Updates. Switches are the shared [SwitchRow]; the theme stays a segmented control (three exclusive choices read best
 * side by side, like a radio group).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(onBack: () -> Unit) {
    val container = LocalContainer.current
    val vm: SettingsViewModel = viewModel(factory = vmFactory { SettingsViewModel(container.auth) })
    val ui by vm.state.collectAsStateWithLifecycle()
    val settings by container.settings.state.collectAsStateWithLifecycle()
    val auth by container.sessions.state.collectAsStateWithLifecycle()
    val activity = LocalActivity.current as? FragmentActivity
    val scope = rememberCoroutineScope()
    var message by remember { mutableStateOf<String?>(null) }
    var confirmRevoke by remember { mutableStateOf<DeviceSession?>(null) }
    var confirmLogout by remember { mutableStateOf(false) }
    var lockDialog by remember { mutableStateOf(false) }
    val lockPrompt = stringResource(R.string.settings_app_lock_prompt)
    val noLock = stringResource(R.string.settings_no_lock)

    fun update(t: (AppSettings) -> AppSettings) {
        scope.launch { container.settings.update(t) }
    }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.action_settings), onBack = onBack) },
    ) { inner ->
        val s = settings
        Column(
            Modifier.fillMaxSize().padding(inner).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(ListGap),
        ) {
            SectionHeader(stringResource(R.string.settings_account))
            val signedIn = (auth as? AuthState.SignedIn)?.user
            val roleText = signedIn?.let { "${it.username} (${userRoleLabel(it.role)})" }
            val accountRows = mutableListOf<@Composable () -> Unit>()
            if (roleText != null) accountRows += { IconRow(OdinIcons.Person, stringResource(R.string.settings_signed_in_as), roleText, onClick = null) }
            accountRows += { IconRow(OdinIcons.Server, stringResource(R.string.settings_server), BuildConfig.API_BASE, onClick = null) }
            accountRows += {
                IconRow(
                    OdinIcons.SignOut, stringResource(R.string.settings_sign_out), stringResource(R.string.settings_sign_out_sub),
                    onClick = { confirmLogout = true }, tone = RowTone.Error,
                )
            }
            RowGroup(rows = accountRows)

            SectionHeader(stringResource(R.string.settings_devices))
            when (val d = ui.devices) {
                Loadable.Loading -> Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
                is Loadable.Failed -> ErrorState(d.message, vm::loadDevices, Modifier.fillMaxWidth())
                is Loadable.Ready -> {
                    val deviceRows = mutableListOf<@Composable () -> Unit>()
                    d.value.forEach { dev -> deviceRows += { DeviceRow(dev, revoking = ui.revoking == dev.id) { confirmRevoke = dev } } }
                    RowGroup(rows = deviceRows)
                }
            }
            (ui.message ?: message)?.let {
                Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            }

            if (s != null) {
                SectionHeader(stringResource(R.string.settings_security))
                val securityRows = mutableListOf<@Composable () -> Unit>()
                securityRows += {
                    SwitchRow(
                        checked = s.biometricEnabled,
                        onChange = { enable ->
                            message = null
                            if (!enable) {
                                update { it.copy(biometricEnabled = false) }
                            } else if (activity != null && container.appLock.canAuthenticate(activity)) {
                                container.appLock.prompt(activity, lockPrompt) { r ->
                                    when (r) {
                                        AuthResult.Success -> update { it.copy(biometricEnabled = true) }
                                        is AuthResult.Failure -> if (!r.canceled) message = r.message
                                    }
                                }
                            } else {
                                message = noLock
                            }
                        },
                        label = stringResource(R.string.settings_app_lock),
                        subtitle = stringResource(R.string.settings_app_lock_sub),
                        icon = OdinIcons.Lock,
                    )
                }
                if (s.biometricEnabled) {
                    securityRows += {
                        IconRow(
                            OdinIcons.Timer, stringResource(R.string.settings_lock_after),
                            stringResource(R.string.settings_lock_after_value, s.lockTimeoutMin), onClick = { lockDialog = true },
                        )
                    }
                }
                securityRows += {
                    SwitchRow(
                        checked = s.flagSecure,
                        onChange = { on -> update { it.copy(flagSecure = on) } },
                        label = stringResource(R.string.settings_hide_screens),
                        subtitle = stringResource(R.string.settings_hide_screens_sub),
                        icon = OdinIcons.EyeOff,
                    )
                }
                RowGroup(rows = securityRows)

                SectionHeader(stringResource(R.string.settings_appearance))
                val looksRows = mutableListOf<@Composable () -> Unit>()
                looksRows += { ThemeRow(s.themeMode) { m -> update { it.copy(themeMode = m) } } }
                if (supportsDynamicTheming()) {
                    looksRows += {
                        SwitchRow(
                            checked = s.dynamicColor,
                            onChange = { on -> update { it.copy(dynamicColor = on) } },
                            label = stringResource(R.string.settings_wallpaper),
                            subtitle = stringResource(R.string.settings_wallpaper_sub),
                            icon = OdinIcons.Wallpaper,
                        )
                    }
                }
                RowGroup(rows = looksRows)
            }
            // The version is shown once, under Updates ("Installed version", with the build number).
            UpdatesSection(s)
        }
    }

    if (lockDialog) {
        AlertDialog(
            onDismissRequest = { lockDialog = false },
            title = { Text(stringResource(R.string.settings_lock_after)) },
            text = {
                Column(Modifier.selectableGroup()) {
                    listOf(1, 2, 5, 15).forEach { m ->
                        RadioRow(
                            selected = settings?.lockTimeoutMin == m,
                            onSelect = {
                                update { it.copy(lockTimeoutMin = m) }
                                lockDialog = false
                            },
                        ) {
                            Text(stringResource(R.string.settings_minutes, m), color = MaterialTheme.colorScheme.onSurface)
                        }
                    }
                }
            },
            confirmButton = { TextButton(onClick = { lockDialog = false }) { Text(stringResource(R.string.settings_close)) } },
        )
    }
    confirmRevoke?.let { dev ->
        AlertDialog(
            onDismissRequest = { confirmRevoke = null },
            title = { Text(if (dev.current) stringResource(R.string.settings_sign_out_phone_title) else stringResource(R.string.settings_revoke_title, dev.name)) },
            text = { Text(stringResource(R.string.settings_revoke_body)) },
            confirmButton = {
                TextButton(onClick = {
                    confirmRevoke = null
                    if (dev.current) container.logout() else vm.revoke(dev.id)
                }) { Text(stringResource(if (dev.current) R.string.settings_sign_out else R.string.settings_revoke)) }
            },
            dismissButton = { TextButton(onClick = { confirmRevoke = null }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
    if (confirmLogout) {
        AlertDialog(
            onDismissRequest = { confirmLogout = false },
            title = { Text(stringResource(R.string.settings_sign_out_title)) },
            text = { Text(stringResource(R.string.settings_sign_out_body)) },
            confirmButton = {
                TextButton(onClick = {
                    confirmLogout = false
                    container.logout()
                }) { Text(stringResource(R.string.settings_sign_out)) }
            },
            dismissButton = { TextButton(onClick = { confirmLogout = false }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

/** Theme: icon, title and note, then the three choices as a segmented control (one exclusive choice, side by side). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ThemeRow(mode: ThemeMode, onPick: (ThemeMode) -> Unit) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            TintedIcon(OdinIcons.Palette, MaterialTheme.colorScheme.primary)
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.settings_theme), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
                Text(stringResource(R.string.settings_theme_sub), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
            ThemeMode.entries.forEachIndexed { index, m ->
                SegmentedButton(
                    selected = mode == m,
                    onClick = { onPick(m) },
                    shape = SegmentedButtonDefaults.itemShape(index, ThemeMode.entries.size),
                    label = { Text(themeLabel(m), maxLines = 1, softWrap = false) },
                )
            }
        }
    }
}

/** Update check: version, the automatic-check switch, last check, "Check for updates" and the update card. */
@Composable
private fun UpdatesSection(s: AppSettings?) {
    val container = LocalContainer.current
    val updates = container.updates
    val state by updates.state.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    SectionHeader(stringResource(R.string.settings_updates))
    val version = stringResource(R.string.settings_version_value, BuildConfig.VERSION_NAME, BuildConfig.VERSION_CODE)
    val rows = mutableListOf<@Composable () -> Unit>({ IconRow(OdinIcons.Info, stringResource(R.string.settings_version), version, onClick = null) })
    if (state.enabled && s != null) {
        rows += {
            SwitchRow(
                checked = s.updateCheckEnabled,
                onChange = { on -> scope.launch { container.settings.update { it.copy(updateCheckEnabled = on) } } },
                label = stringResource(R.string.settings_auto_check),
                subtitle = stringResource(R.string.settings_auto_check_sub),
                icon = OdinIcons.Sync,
            )
        }
        val last = if (s.updateLastCheckAt > 0) formatCheckTime(s.updateLastCheckAt) else stringResource(R.string.settings_never)
        rows += {
            IconRow(
                OdinIcons.Update, stringResource(R.string.settings_last_check),
                listOf(last, s.updateLastResult).filter { it.isNotBlank() }.joinToString("\n"), onClick = null, subtitleMaxLines = Int.MAX_VALUE,
            )
        }
    }
    RowGroup(rows = rows)
    if (!state.enabled) {
        Text(
            stringResource(R.string.settings_updates_off),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        return
    }
    if (state.available == null) {
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        FilledTonalButton(onClick = updates::checkNow, enabled = !state.busy) { Text(stringResource(R.string.check_for_updates)) }
        if (state.checking) LoadingSpinner(Modifier.padding(start = 12.dp))
    }
    if (state.available != null) UpdateCard(state, updates)
}

private fun formatCheckTime(epochMillis: Long): String =
    android.text.format.DateUtils.getRelativeTimeSpanString(
        epochMillis,
        System.currentTimeMillis(),
        android.text.format.DateUtils.MINUTE_IN_MILLIS,
    ).toString()

/** A signed-in device in the group: phone icon, name with This phone / Revoked pills, when it was seen, and Revoke. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeviceRow(d: DeviceSession, revoking: Boolean, onRevoke: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 66.dp).padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        TintedIcon(OdinIcons.Device, if (d.revokedAt != null) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                d.name.ifBlank { d.model.ifBlank { stringResource(R.string.settings_unknown_device) } },
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (d.current || d.revokedAt != null) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (d.current) StatusChip(stringResource(R.string.settings_this_phone), Tone.Good)
                    if (d.revokedAt != null) StatusChip(stringResource(R.string.settings_revoked), Tone.Bad)
                }
            }
            val seen = ageText(d.lastSeenAt)
            Text(
                if (d.lastIp.isNotBlank()) stringResource(R.string.settings_last_seen_from, seen, d.lastIp) else stringResource(R.string.settings_last_seen, seen),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                if (d.appVersion.isNotBlank()) {
                    stringResource(R.string.settings_first_signed_in_app, formatDateTime(d.createdAt), d.appVersion)
                } else {
                    stringResource(R.string.settings_first_signed_in, formatDateTime(d.createdAt))
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        // The current phone is signed out with the Account "Sign out" row.
        if (d.revokedAt == null && !d.current) {
            if (revoking) {
                LoadingSpinner(Modifier.padding(8.dp))
            } else {
                DangerButton(onClick = onRevoke) { Text(stringResource(R.string.settings_revoke), maxLines = 1, softWrap = false) }
            }
        }
    }
}

// ---- 360 dp previews (the parts that need no app container) ----

@Composable
private fun SettingsPreviewBody() {
    Column(
        Modifier.fillMaxWidth().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(ListGap),
    ) {
        SectionHeader(stringResource(R.string.settings_account))
        RowGroup(
            rows = listOf<@Composable () -> Unit>(
                { IconRow(OdinIcons.Person, stringResource(R.string.settings_signed_in_as), "admin (Owner)", onClick = null) },
                { IconRow(OdinIcons.Server, stringResource(R.string.settings_server), "https://odin.co.ke", onClick = null) },
                { IconRow(OdinIcons.SignOut, stringResource(R.string.settings_sign_out), "Sign this phone out and delete its saved session", onClick = {}, tone = RowTone.Error) },
            ),
        )
        SectionHeader(stringResource(R.string.settings_security))
        RowGroup(
            rows = listOf<@Composable () -> Unit>(
                { SwitchRow(true, {}, "App lock", subtitle = stringResource(R.string.settings_app_lock_sub), icon = OdinIcons.Lock) },
                { IconRow(OdinIcons.Timer, stringResource(R.string.settings_lock_after), "1 min in background", onClick = {}) },
                { SwitchRow(true, {}, "Hide content from screenshots", subtitle = stringResource(R.string.settings_hide_screens_sub), icon = OdinIcons.EyeOff) },
            ),
        )
        SectionHeader(stringResource(R.string.settings_appearance))
        RowGroup(rows = listOf<@Composable () -> Unit>({ ThemeRow(ThemeMode.System) {} }))
    }
}

@Preview(name = "Settings, 360 dp, dark", widthDp = 360, heightDp = 760)
@Composable
private fun SettingsDarkPreview() {
    AppTheme(darkTheme = true) { androidx.compose.material3.Surface(color = MaterialTheme.colorScheme.background) { SettingsPreviewBody() } }
}

@Preview(name = "Settings, 360 dp, light", widthDp = 360, heightDp = 760)
@Composable
private fun SettingsLightPreview() {
    AppTheme(darkTheme = false) { androidx.compose.material3.Surface(color = MaterialTheme.colorScheme.background) { SettingsPreviewBody() } }
}

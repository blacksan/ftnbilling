package ke.co.ftw.ftnadmin.ui.alerts

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.ui.designsystem.component.EmptyState
import ke.co.ftw.ftnadmin.ui.designsystem.component.FormSheet
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.RadioRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionHeader
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import ke.co.ftw.ftnadmin.ui.common.alertStateLabel
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.domain.Alert
import ke.co.ftw.ftnadmin.domain.AlertMute
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.ageText
import ke.co.ftw.ftnadmin.ui.common.formatDateTime
import ke.co.ftw.ftnadmin.core.result.vmFactory

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AlertsScreen(user: UserInfo, onBack: () -> Unit) {
    val container = LocalContainer.current
    val vm: AlertsViewModel = viewModel(factory = vmFactory { AlertsViewModel(container.alerts) })
    val ui by vm.state.collectAsStateWithLifecycle()
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(ui.message) {
        ui.message?.let {
            snack.showSnackbar(it)
            vm.clearMessage()
        }
    }
    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(R.string.alerts), onBack = onBack) },
        snackbarHost = { SnackbarHost(snack) },
    ) { inner ->
        when (val a = ui.alerts) {
            Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
            is Loadable.Failed -> ErrorState(a.message, vm::retry, Modifier.padding(inner))
            is Loadable.Ready -> PullToRefreshBox(ui.refreshing, vm::refresh, Modifier.padding(inner).fillMaxSize()) {
                LazyColumn(
                    Modifier.fillMaxSize(),
                    contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(ListGap),
                ) {
                    item { SectionHeader(stringResource(R.string.active)) }
                    if (a.value.active.isEmpty()) {
                        item { EmptyState(stringResource(R.string.nothing_wrong), icon = OdinIcons.Check) }
                    }
                    items(a.value.active, key = { "a-" + it.key }) { al ->
                        AlertCard(al, muted = a.value.mutes.any { it.routerKey == al.routerKey }, canMute = user.canWrite) { vm.openMute(al.routerKey, al.routerLabel) }
                    }
                    if (a.value.mutes.isNotEmpty()) {
                        item { SectionHeader(stringResource(R.string.muted_routers)) }
                        val names = (a.value.active + a.value.history).associate { it.routerKey to it.routerLabel }
                        items(a.value.mutes, key = { "m-" + it.routerKey }) { m ->
                            MuteRow(m, names[m.routerKey]?.ifBlank { null } ?: m.routerKey, user.canWrite) { vm.mute(m.routerKey, 0) }
                        }
                    }
                    if (a.value.history.isNotEmpty()) {
                        item { SectionHeader(stringResource(R.string.recent_history)) }
                        items(a.value.history, key = { "h-" + it.key + it.since }) { al -> AlertCard(al, muted = false, canMute = false) {} }
                    }
                }
            }
        }
    }

    ui.muteSite?.let { (siteId, name) ->
        // How long to mute: a choice, then Mute (the sheet every form uses).
        var minutes by remember(siteId) { mutableStateOf(MUTE_CHOICES.first().first) }
        FormSheet(
            title = stringResource(R.string.mute_alerts_for, name.ifBlank { stringResource(R.string.this_router) }),
            onDismiss = vm::dismissMute,
            confirmLabel = stringResource(R.string.mute),
            onConfirm = { vm.mute(siteId, minutes) },
            confirmEnabled = !ui.busy,
        ) {
            Column(Modifier.selectableGroup()) {
                MUTE_CHOICES.forEach { (min, label) ->
                    RadioRow(selected = minutes == min, onSelect = { minutes = min }) {
                        Text(label, style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onSurface)
                    }
                }
            }
        }
    }
}

@Composable
private fun AlertCard(a: Alert, muted: Boolean, canMute: Boolean, onMute: () -> Unit) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = androidx.compose.ui.Alignment.Top) {
                Text(a.label.ifBlank { a.rule }, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface, modifier = Modifier.weight(1f))
                if (muted) StatusChip(stringResource(R.string.muted), Tone.Neutral, Modifier.weight(1f, fill = false)) else StatusChip(alertStateLabel(a.state.ifBlank { "open" }), Tone.Warn, Modifier.weight(1f, fill = false))
            }
            if (a.routerLabel.isNotBlank()) Text(a.routerLabel, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
            if (a.detail.isNotBlank()) Text(a.detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(stringResource(R.string.since_age, formatDateTime(a.since), ageText(a.since)), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (canMute && a.routerKey.isNotBlank() && !muted) TextButton(onClick = onMute) { Text(stringResource(R.string.mute_this_router)) }
        }
    }
}

@Composable
private fun MuteRow(m: AlertMute, name: String, canUnmute: Boolean, onUnmute: () -> Unit) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
        // The text takes the room the button leaves, so Unmute is never squeezed out by a long router name.
        Text(
            "$name until ${formatDateTime(m.until)}",
            color = MaterialTheme.colorScheme.onSurface,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.weight(1f).padding(end = 8.dp),
        )
        if (canUnmute) TextButton(onClick = onUnmute) { Text(stringResource(R.string.unmute)) }
    }
}

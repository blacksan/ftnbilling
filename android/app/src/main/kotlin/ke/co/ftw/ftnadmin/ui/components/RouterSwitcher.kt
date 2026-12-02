package ke.co.ftw.ftnadmin.ui.components

import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalFloatingBarInsets
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillIconButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillTitleText
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.color
import ke.co.ftw.ftnadmin.ui.designsystem.component.pillSubtitleStyle
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.add
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.ScaffoldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.material3.minimumInteractiveComponentSize
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.domain.Site
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

/** Status dot colour: green online, red offline. */
@Composable
fun statusDotColor(online: Boolean?): Color = when (online) {
    true -> AppTheme.extended.success
    false -> MaterialTheme.colorScheme.error
    null -> MaterialTheme.colorScheme.outline
}

/** The dot says its state to TalkBack; where it sits beside the same word, pass [describe] = false. */
@Composable
fun StatusDot(online: Boolean?, modifier: Modifier = Modifier, size: androidx.compose.ui.unit.Dp = 10.dp, describe: Boolean = true) {
    val words = stringResource(onlineStateRes(online))
    val m = if (describe) modifier.semantics { contentDescription = words } else modifier
    Surface(m.size(size), shape = CircleShape, color = statusDotColor(online)) {}
}

/** The word for an online state: Online, Offline, or Unknown when not known. */
fun onlineStateRes(online: Boolean?): Int = when (online) {
    true -> R.string.state_online
    false -> R.string.state_offline
    null -> R.string.state_unknown
}

/** Bell with the open-alert count of the selected router (or all routers): a gold badge when any are open. */
@Composable
private fun AlertsBell(onClick: () -> Unit) {
    val ctx = LocalContainer.current.routerContext
    val routers by ctx.routers.collectAsStateWithLifecycle()
    val selection by ctx.selection.collectAsStateWithLifecycle()
    val count = (routers as? Loadable.Ready)?.value.orEmpty().filter { selection == null || it.key == selection }.sumOf { it.openAlerts }
    PillIconButton(onClick = onClick) {
        BadgedBox(
            badge = {
                if (count > 0) {
                    Badge(containerColor = MaterialTheme.colorScheme.secondary, contentColor = MaterialTheme.colorScheme.onSecondary) {
                        Text(if (count > 99) "99+" else count.toString())
                    }
                }
            },
        ) {
            Icon(
                OdinIcons.Bell,
                contentDescription = if (count > 0) pluralStringResource(R.plurals.alerts_open_desc, count, count) else stringResource(R.string.alerts),
            )
        }
    }
}

/**
 * Centre of the tab header: the tab title, and under it the selected router (status dot, name, drop-down arrow).
 * Tapping it opens the router switcher; the choice is saved through [ke.co.ftw.ftnadmin.data.routers.RouterContext].
 */
@Composable
private fun RouterSwitcherTitle(title: String) {
    val ctx = LocalContainer.current.routerContext
    val routers by ctx.routers.collectAsStateWithLifecycle()
    val selection by ctx.selection.collectAsStateWithLifecycle()
    var open by remember { mutableStateOf(false) }
    val list: List<Site> = (routers as? Loadable.Ready)?.value.orEmpty()
    val current = list.firstOrNull { it.key == selection }
    val allOnline: Boolean? = if (list.isEmpty()) null else list.all { it.online }
    val label = current?.label ?: stringResource(R.string.all_routers)
    val stateWord = stringResource(onlineStateRes(current?.online ?: allOnline))
    val switchDesc = stringResource(R.string.router_switcher_desc, label, stateWord)
    val expanded = stringResource(R.string.state_expanded)
    val collapsed = stringResource(R.string.state_collapsed)

    Box {
        Column(
            Modifier
                .minimumInteractiveComponentSize()
                .clip(MaterialTheme.shapes.small)
                .clickable(role = Role.Button) { open = true }
                .semantics { stateDescription = if (open) expanded else collapsed }
                .padding(horizontal = 8.dp, vertical = 2.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            PillTitleText(title)
            Row(
                Modifier.semantics { contentDescription = switchDesc },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                StatusDot(current?.online ?: allOnline, size = 7.dp, describe = false)
                Text(
                    label,
                    style = pillSubtitleStyle(),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Icon(Icons.Default.ArrowDropDown, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(16.dp))
            }
        }
        RouterMenu(open, onDismiss = { open = false }, list = list, selection = selection, allOnline = allOnline, onSelect = ctx::select)
    }
}

@Composable
private fun RouterMenu(
    open: Boolean,
    onDismiss: () -> Unit,
    list: List<Site>,
    selection: String?,
    allOnline: Boolean?,
    onSelect: (String?) -> Unit,
) {
    DropdownMenu(expanded = open, onDismissRequest = onDismiss) {
        DropdownMenuItem(
            text = { Text(stringResource(R.string.all_routers), fontWeight = FontWeight.Bold) },
            leadingIcon = { StatusDot(allOnline) },
            trailingIcon = { if (selection == null) Icon(Icons.Default.Check, contentDescription = stringResource(R.string.selected)) },
            onClick = {
                onSelect(null)
                onDismiss()
            },
        )
        list.forEach { r ->
            DropdownMenuItem(
                text = { Text(r.label, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                leadingIcon = { StatusDot(r.online) },
                trailingIcon = { if (r.key == selection) Icon(Icons.Default.Check, contentDescription = stringResource(R.string.selected)) },
                onClick = {
                    onSelect(r.key)
                    onDismiss()
                },
            )
        }
    }
}

/** Header of the five tabs: a floating pill with the brand mark, the title over the router switcher, and the alerts bell. */
@Composable
fun TabTopBar(title: String, onAlerts: () -> Unit) {
    PillTopBar(
        center = { RouterSwitcherTitle(title) },
        actions = { AlertsBell(onAlerts) },
    )
}

/**
 * Scaffold for the five tabs. The navigation bar sits outside it: only the side insets are taken here, plus the space of the
 * floating bottom bar ([LocalFloatingBarInsets]) so content, FABs and snackbars stay above it. The header handles the status bar.
 */
@Composable
fun TabScaffold(
    title: String,
    onAlerts: () -> Unit,
    modifier: Modifier = Modifier,
    snackbarHost: @Composable () -> Unit = {},
    floatingActionButton: @Composable () -> Unit = {},
    content: @Composable (androidx.compose.foundation.layout.PaddingValues) -> Unit,
) {
    Scaffold(
        modifier = modifier,
        containerColor = MaterialTheme.colorScheme.background,
        contentWindowInsets = ScaffoldDefaults.contentWindowInsets.only(WindowInsetsSides.Horizontal).add(LocalFloatingBarInsets.current),
        topBar = { TabTopBar(title, onAlerts) },
        snackbarHost = snackbarHost,
        floatingActionButton = floatingActionButton,
        content = content,
    )
}

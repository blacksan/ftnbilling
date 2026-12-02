package ke.co.ftw.ftnadmin.ui.customers

import androidx.compose.foundation.layout.Arrangement
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.cardEdges
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.background
import androidx.compose.ui.tooling.preview.Preview
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.EmptyState
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.domain.Account
import ke.co.ftw.ftnadmin.ui.designsystem.component.MonoText
import ke.co.ftw.ftnadmin.ui.common.formatPhone
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.components.TabScaffold
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.common.expiryText
import ke.co.ftw.ftnadmin.core.result.vmFactory

fun accountTone(a: Account): Tone = when {
    a.macConflict -> Tone.Bad
    a.suspended || a.state == "suspended" -> Tone.Bad
    a.state == "active" -> Tone.Good
    a.state == "expired" -> Tone.Warn
    else -> Tone.Neutral
}

fun accountStateLabel(a: Account): String = when {
    a.macConflict -> "MAC conflict"
    a.suspended -> "Suspended"
    else -> a.state.replaceFirstChar { it.uppercase() }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun CustomersScreen(user: UserInfo, onAlerts: () -> Unit, onOpen: (String) -> Unit, onAdd: () -> Unit) {
    val container = LocalContainer.current
    val vm: CustomersViewModel = viewModel(
        factory = vmFactory { CustomersViewModel(container.accounts, selection = container.routerContext.selection) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()

    LaunchedEffect(listState, ui.items.size) {
        snapshotFlow { listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0 }.collect { last ->
            if (last >= ui.items.size - 5) vm.loadMore()
        }
    }

    TabScaffold(
        title = stringResource(R.string.tab_customers),
        onAlerts = onAlerts,
        floatingActionButton = {
            if (user.canWrite) {
                ExtendedFloatingActionButton(
                    onClick = onAdd,
                    icon = { Icon(OdinIcons.Plus, contentDescription = null) },
                    text = { Text(stringResource(R.string.add_customer), maxLines = 1, softWrap = false) },
                    containerColor = MaterialTheme.colorScheme.primary,
                    contentColor = MaterialTheme.colorScheme.onPrimary,
                )
            }
        },
    ) { inner ->
        // One scrolling list: search and chips are its first rows, so large fonts never squeeze the customers out of view.
        PullToRefreshBox(isRefreshing = ui.refreshing, onRefresh = vm::refresh, modifier = Modifier.padding(inner).fillMaxSize()) {
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(start = 16.dp, end = 16.dp, top = ListGap, bottom = 96.dp),
                verticalArrangement = Arrangement.spacedBy(ListGap),
            ) {
                item {
                    OutlinedTextField(
                        value = ui.query,
                        onValueChange = vm::onQuery,
                        placeholder = { Text(stringResource(R.string.search_customers), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
                        trailingIcon = {
                            if (ui.query.isNotEmpty()) {
                                IconButton(onClick = { vm.onQuery("") }) { Icon(Icons.Default.Clear, contentDescription = stringResource(R.string.clear_search)) }
                            }
                        },
                        singleLine = true,
                        // Search pill of the design: card colour, no outline until focused.
                        shape = CircleShape,
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                            unfocusedContainerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                            unfocusedBorderColor = Color.Transparent,
                        ),
                        modifier = Modifier.fillMaxWidth().cardEdges(CircleShape),
                    )
                }
                item {
                    // All, Active, Expired, New on one row at 360 dp (no scrolling); a large font wraps them instead.
                    // Suspended customers have no chip: they are under All, with their Suspended pill, and search finds them.
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        CUSTOMER_FILTERS.forEach { f ->
                            PillChip(
                                selected = ui.stateFilter == f.state,
                                onClick = { vm.onStateFilter(if (f.state != null && ui.stateFilter == f.state) null else f.state) },
                                label = { ChipLabel(f.label) },
                            )
                        }
                    }
                }
                when {
                    ui.loading -> item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { LoadingSpinner() } }
                    ui.error != null && ui.items.isEmpty() -> item {
                        Column(Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text(ui.error!!, style = MaterialTheme.typography.bodyLarge, textAlign = TextAlign.Center)
                            Button(onClick = vm::retry) { Text(stringResource(R.string.action_try_again)) }
                        }
                    }
                    ui.items.isEmpty() -> item {
                        EmptyState(
                            stringResource(if (ui.query.isBlank() && ui.stateFilter == null) R.string.no_customers_yet else R.string.no_customers_match),
                            icon = OdinIcons.Customers,
                        )
                    }
                    else -> {
                        items(ui.items, key = { it.id }) { a -> AccountRow(a) { onOpen(a.id) } }
                        if (ui.loadingMore) {
                            item { Row(Modifier.fillMaxWidth().padding(8.dp), horizontalArrangement = Arrangement.Center) { LoadingSpinner() } }
                        }
                        ui.error?.let { e -> item { Text(e, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) } }
                    }
                }
            }
        }
    }
}

@Composable
fun AccountRow(a: Account, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.Top) {
                Text(a.headline, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                StatusChip(accountStateLabel(a), accountTone(a), Modifier.weight(1f, fill = false))
            }
            if (a.placeLine.isNotBlank()) Text(a.placeLine, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (a.phone.isNotBlank()) MonoText(formatPhone(a.phone), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(
                listOfNotNull(a.routerLabel.takeIf { it.isNotBlank() }, a.pkg?.name, if (a.expiresAt != null) expiryText(a.expiresAt) else null).joinToString("  |  "),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** The Customers list as laid out on screen (search pill, the four filter chips, rows), for the 360 dp previews. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CustomersPreviewBody() {
    val rows = listOf(
        Account(id = "1", tenant = "Brian Kariuki", unit = "607", code = "9JG9YZ", state = "active"),
        Account(id = "2", tenant = "Amina Hassan", unit = "304", code = "K2P7QX", state = "expired"),
        Account(id = "3", tenant = "Otieno Odhiambo", unit = "102", code = "T8M3RC", state = "active", suspended = true),
        Account(id = "4", tenant = "Njeri Mwangi", unit = "511", code = "W4H6ZB", state = "new"),
    )
    Column(Modifier.background(MaterialTheme.colorScheme.background).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedTextField(
            value = "",
            onValueChange = {},
            placeholder = { Text(stringResource(R.string.search_customers), maxLines = 1, overflow = TextOverflow.Ellipsis) },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
            singleLine = true,
            shape = CircleShape,
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                unfocusedContainerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                unfocusedBorderColor = Color.Transparent,
            ),
            modifier = Modifier.fillMaxWidth().cardEdges(CircleShape),
        )
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            CUSTOMER_FILTERS.forEach { f -> PillChip(selected = f.state == null, onClick = {}, label = { ChipLabel(f.label) }) }
        }
        rows.forEach { AccountRow(it) {} }
    }
}

@Preview(name = "Customers, 360 dp, dark", widthDp = 360, heightDp = 720)
@Composable
private fun CustomersDarkPreview() {
    AppTheme(darkTheme = true) { CustomersPreviewBody() }
}

@Preview(name = "Customers, 360 dp, light", widthDp = 360, heightDp = 720)
@Composable
private fun CustomersLightPreview() {
    AppTheme(darkTheme = false) { CustomersPreviewBody() }
}

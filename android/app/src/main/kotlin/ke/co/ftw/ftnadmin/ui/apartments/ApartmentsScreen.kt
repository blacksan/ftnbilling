package ke.co.ftw.ftnadmin.ui.apartments

import android.app.Activity
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import ke.co.ftw.ftnadmin.ui.designsystem.component.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.Surface
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.ListGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardPadding
import ke.co.ftw.ftnadmin.ui.designsystem.component.CheckRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.domain.Apartment
import ke.co.ftw.ftnadmin.domain.ApartmentContact
import ke.co.ftw.ftnadmin.domain.GpsPoint
import ke.co.ftw.ftnadmin.ui.designsystem.component.AppTopBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.CenteredLoading
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.EmptyState
import ke.co.ftw.ftnadmin.ui.designsystem.component.ErrorState
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.core.result.vmFactory
import ke.co.ftw.ftnadmin.ui.customers.AccountRow

// ---- list ---------------------------------------------------------------------------------------

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ApartmentsScreen(user: UserInfo, onBack: () -> Unit, onOpen: (String) -> Unit, onAdd: () -> Unit) {
    val container = LocalContainer.current
    val vm: ApartmentsViewModel = viewModel(factory = vmFactory { ApartmentsViewModel(container.apartments) })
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
        topBar = { AppTopBar(stringResource(R.string.apartments), onBack = onBack) },
        snackbarHost = { SnackbarHost(snack) },
        floatingActionButton = {
            if (user.canWrite) {
                ExtendedFloatingActionButton(
                    onClick = onAdd,
                    icon = { Icon(OdinIcons.Plus, contentDescription = null) },
                    text = { Text(stringResource(R.string.new_apartment), maxLines = 1, softWrap = false) },
                    containerColor = MaterialTheme.colorScheme.primaryContainer,
                    contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                )
            }
        },
    ) { inner ->
        // One scrolling list: the search field is its first row, so large fonts never squeeze the apartments out of view.
        PullToRefreshBox(isRefreshing = ui.refreshing, onRefresh = vm::refresh, modifier = Modifier.padding(inner).fillMaxSize()) {
            LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = ListGap, bottom = 96.dp),
                verticalArrangement = Arrangement.spacedBy(ListGap),
            ) {
                item {
                    OdinTextField(
                        value = ui.query,
                        onValueChange = vm::onQuery,
                        placeholder = { Text(stringResource(R.string.search_apartments), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingText = { Text(stringResource(R.string.search_apartments_hint)) },
                        leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
                        trailingIcon = {
                            if (ui.query.isNotEmpty()) {
                                IconButton(onClick = { vm.onQuery("") }) { Icon(Icons.Default.Clear, contentDescription = stringResource(R.string.clear_search)) }
                            }
                        },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                when (val items = ui.items) {
                    Loadable.Loading -> item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { LoadingSpinner() } }
                    is Loadable.Failed -> item {
                        Column(Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text(items.message, style = MaterialTheme.typography.bodyLarge, textAlign = TextAlign.Center)
                            Button(onClick = vm::retry) { Text(stringResource(R.string.action_try_again)) }
                        }
                    }
                    is Loadable.Ready -> if (items.value.isEmpty()) {
                        item {
                            EmptyState(
                                stringResource(if (ui.query.isBlank()) R.string.no_apartments_hint else R.string.no_apartment_matches),
                                icon = OdinIcons.Building,
                            )
                        }
                    } else {
                        items(items.value, key = { it.id }) { a -> ApartmentRow(a) { onOpen(a.id) } }
                    }
                }
            }
        }
    }
}

@Composable
private fun ApartmentRow(a: Apartment, onClick: () -> Unit) {
    Card(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text(a.name, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f).padding(end = 8.dp))
                if (a.routers.isEmpty()) StatusChip(stringResource(R.string.no_router), Tone.Warn, Modifier.weight(1f, fill = false)) else StatusChip(stringResource(R.string.n_online, a.onlineNow), if (a.onlineNow > 0) Tone.Good else Tone.Neutral, Modifier.weight(1f, fill = false))
            }
            // An address must stay readable: it wraps.
            if (a.address.isNotBlank()) Text(a.address, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
            a.gps?.let { ViewOnMapChip(a.name, it) }
            Text(
                listOf(a.routers.joinToString(", ") { it.label }.ifBlank { stringResource(R.string.no_router_linked) }, stringResource(R.string.houses_active_of, a.accountsActive, a.accountsTotal)).joinToString("  |  "),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

// ---- detail -------------------------------------------------------------------------------------

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ApartmentDetailScreen(
    id: String,
    user: UserInfo,
    onBack: () -> Unit,
    onEdit: (String) -> Unit,
    onOpenAccount: (String) -> Unit,
    onOpenRouter: (String) -> Unit,
) {
    val container = LocalContainer.current
    val vm: ApartmentDetailViewModel = viewModel(
        key = "apartment-$id",
        factory = vmFactory { ApartmentDetailViewModel(id, container.apartments, container.sites) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(ui.message) {
        ui.message?.let {
            snack.showSnackbar(it)
            vm.clearMessage()
        }
    }
    LaunchedEffect(ui.deleted) { if (ui.deleted) onBack() }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            AppTopBar(
                (ui.apartment as? Loadable.Ready)?.value?.name ?: stringResource(R.string.apartment),
                onBack = onBack,
                actions = { if (user.canWrite) TextButton(onClick = { onEdit(id) }) { Text(stringResource(R.string.ui_edit)) } },
            )
        },
        snackbarHost = { SnackbarHost(snack) },
    ) { inner ->
        when (val a = ui.apartment) {
            Loadable.Loading -> CenteredLoading(Modifier.padding(inner))
            is Loadable.Failed -> ErrorState(a.message, vm::load, Modifier.padding(inner))
            is Loadable.Ready -> Column(
                Modifier.padding(inner).fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                val apt = a.value
                SectionCard(stringResource(R.string.ui_overview)) {
                    if (apt.address.isNotBlank()) LabeledValue(stringResource(R.string.ui_address), apt.address)
                    LabeledValue(stringResource(R.string.filter_houses), "${apt.accountsActive} active of ${apt.accountsTotal}")
                    LabeledValue(stringResource(R.string.ui_online_now), apt.onlineNow.toString())
                    if (apt.notes.isNotBlank()) LabeledValue(stringResource(R.string.label_notes), apt.notes)
                    val point = apt.gps
                    if (point != null) {
                        LabeledValue(stringResource(R.string.ui_gps_2), point.text)
                        ViewOnMapChip(apt.name, point)
                    } else {
                        LabeledValue(stringResource(R.string.ui_gps_2), "Not recorded")
                    }
                }
                SectionCard(stringResource(R.string.ui_routers)) {
                    if (apt.routers.isEmpty()) {
                        Text(
                            stringResource(R.string.ui_no_router_serves_this_apartment_so),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                    apt.routers.forEach { r ->
                        // A list row: the router name and house count start-aligned, Unlink at the end.
                        ListItem(
                            headlineContent = { Text(r.label) },
                            supportingContent = { Text(pluralStringResource(R.plurals.houses_count, r.accounts, r.accounts)) },
                            trailingContent = if (user.canWrite) {
                                { TextButton(onClick = { vm.askUnlink(r.key) }, enabled = !ui.busy) { Text(stringResource(R.string.unlink)) } }
                            } else null,
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            modifier = Modifier.clickable(role = Role.Button, onClick = { onOpenRouter(r.key) }),
                        )
                    }
                    if (user.canWrite && ui.linkable.isNotEmpty()) {
                        Text(stringResource(R.string.link_a_router), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            ui.linkable.forEach { s ->
                                AssistChip(
                                    onClick = { vm.link(s.key) },
                                    enabled = !ui.busy,
                                    leadingIcon = { Icon(OdinIcons.Plus, contentDescription = null) },
                                    label = { Text(s.label) },
                                )
                            }
                        }
                    }
                }
                SectionCard(stringResource(R.string.ui_people)) {
                    ContactBlock("Caretaker", apt.caretaker)
                    ContactBlock("Landlord / agent", apt.landlord)
                }
                // The houses sit inside their card, not loose below an empty header.
                SectionCard(stringResource(R.string.houses_n, apt.accounts.size)) {
                    if (apt.accounts.isEmpty()) Text(stringResource(R.string.no_houses_yet), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    apt.accounts.forEach { acc -> AccountRow(acc) { onOpenAccount(acc.id) } }
                }
                if (user.isOwner) {
                    OutlinedButton(
                        onClick = { vm.askDelete(true) },
                        enabled = !ui.busy,
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(stringResource(R.string.remove_apartment)) }
                }
            }
        }
    }

    ui.confirmUnlink?.let { rid ->
        val name = (ui.apartment as? Loadable.Ready)?.value?.routers?.firstOrNull { it.key == rid }?.label.orEmpty()
        AlertDialog(
            onDismissRequest = { vm.askUnlink(null) },
            title = { Text("Unlink $name?") },
            text = { Text(stringResource(R.string.ui_the_router_stops_serving_this_apartment)) },
            confirmButton = { TextButton(onClick = vm::unlink, colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error)) { Text(stringResource(R.string.unlink)) } },
            dismissButton = { TextButton(onClick = { vm.askUnlink(null) }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
    if (ui.confirmDelete) {
        AlertDialog(
            onDismissRequest = { vm.askDelete(false) },
            title = { Text(stringResource(R.string.ui_remove_this_apartment)) },
            text = { Text(stringResource(R.string.ui_only_possible_when_no_customer_open)) },
            confirmButton = { TextButton(onClick = vm::delete, colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error)) { Text(stringResource(R.string.remove)) } },
            dismissButton = { TextButton(onClick = { vm.askDelete(false) }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

/** "View on map": opens the building's point in the phone's maps app. */
@Composable
fun ViewOnMapChip(name: String, point: GpsPoint, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    AssistChip(
        onClick = { openMap(context, name, point) },
        label = { Text(stringResource(R.string.view_on_map)) },
        leadingIcon = { Icon(OdinIcons.Pin, contentDescription = null) },
        modifier = modifier,
    )
}

/**
 * Opens a maps app on the point with a labelled pin (`geo:` URI). When no app handles `geo:`, falls back to the
 * Google Maps web link, which the browser opens. A phone with neither must not crash the screen. Returns whether
 * something opened.
 */
internal fun openMap(context: Context, name: String, point: GpsPoint): Boolean {
    fun view(uri: String): Boolean {
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(uri))
        if (context !is Activity) intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        return try {
            context.startActivity(intent)
            true
        } catch (_: ActivityNotFoundException) {
            false
        } catch (_: SecurityException) {
            false
        }
    }
    return view(point.geoUri(name)) || view(point.webUrl)
}

/** Name, phones with tap-to-call and WhatsApp, email and notes of a caretaker or landlord. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ContactBlock(title: String, c: ApartmentContact) {
    val uri = LocalUriHandler.current
    // A phone with no dialer or WhatsApp installed must not crash the screen.
    fun open(target: String) {
        runCatching { uri.openUri(target) }
    }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(title, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (c.isEmpty) {
            Text(stringResource(R.string.ui_not_recorded), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            return@Column
        }
        if (c.name.isNotBlank()) Text(c.name, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            c.telUri?.let { FilledTonalButton(onClick = { open(it) }) { Text("Call ${c.phone}", maxLines = 1) } }
            if (c.whatsappUrl.isNotBlank()) FilledTonalButton(onClick = { open(c.whatsappUrl) }) { Text(stringResource(R.string.label_whatsapp), maxLines = 1) }
            if (c.phone2.isNotBlank()) FilledTonalButton(onClick = { open("tel:${c.phone2}") }) { Text("Call ${c.phone2}", maxLines = 1) }
        }
        if (c.email.isNotBlank()) Text(c.email, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
        if (c.notes.isNotBlank()) Text(c.notes, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

// ---- create / edit ------------------------------------------------------------------------------

@Composable
fun ApartmentFormScreen(id: String?, onBack: () -> Unit, onSaved: (String) -> Unit) {
    val container = LocalContainer.current
    val vm: ApartmentFormViewModel = viewModel(
        key = "apartment-form-${id.orEmpty()}",
        factory = vmFactory { ApartmentFormViewModel(id, container.apartments, container.sites) },
    )
    val ui by vm.state.collectAsStateWithLifecycle()
    LaunchedEffect(ui.savedId) { ui.savedId?.let(onSaved) }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = { AppTopBar(stringResource(if (ui.isNew) R.string.new_apartment else R.string.edit_apartment), onBack = onBack) },
        // Save sits above the navigation bar and the keyboard (edge to edge: nothing pads for them unless asked).
        bottomBar = {
            Surface(tonalElevation = 3.dp) {
                Button(
                    onClick = vm::save,
                    enabled = ui.canSave,
                    modifier = Modifier.fillMaxWidth().navigationBarsPadding().imePadding().padding(16.dp),
                ) { Text(stringResource(if (ui.saving) R.string.saving else R.string.action_save)) }
            }
        },
    ) { inner ->
        if (ui.loading) {
            CenteredLoading(Modifier.padding(inner))
        } else {
            Column(
                Modifier.padding(inner).fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                OdinTextField(
                    ui.form.name, vm::onName, label = { Text(stringResource(R.string.apartment_name)) }, singleLine = true,
                    isError = ui.fieldErrors.containsKey("name"), supportingText = { ui.fieldErrors["name"]?.let { Text(it) } },
                    modifier = Modifier.fillMaxWidth(),
                )
                OdinTextField(ui.form.address, vm::onAddress, label = { Text(stringResource(R.string.ui_address_or_area)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OdinTextField(ui.form.notes, vm::onNotes, label = { Text(stringResource(R.string.label_notes)) }, modifier = Modifier.fillMaxWidth())
                OdinTextField(
                    ui.gpsText, vm::onGps, label = { Text(stringResource(R.string.ui_gps_location_optional)) }, singleLine = true,
                    placeholder = { Text("-1.2921, 36.8219") },
                    isError = ui.fieldErrors.containsKey("gps") || ui.fieldErrors.containsKey("lat") || ui.fieldErrors.containsKey("lng"),
                    supportingText = {
                        Text(
                            ui.fieldErrors["gps"] ?: ui.fieldErrors["lat"] ?: ui.fieldErrors["lng"]
                                ?: stringResource(R.string.ui_paste_the_coordinates_or_a_google),
                        )
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
                if (ui.isNew) {
                    SectionCard(stringResource(R.string.ui_routers_that_serve_it)) {
                        if (ui.allRouters.isEmpty()) Text(stringResource(R.string.no_routers_yet), color = MaterialTheme.colorScheme.onSurfaceVariant)
                        ui.allRouters.forEach { r ->
                            CheckRow(r.key in ui.routerIds, { vm.toggleRouter(r.key) }, r.label)
                        }
                    }
                }
                ContactFields(stringResource(R.string.ui_caretaker_optional), "caretaker", ui.form.caretaker, ui.fieldErrors, vm::onCaretaker)
                ContactFields(stringResource(R.string.ui_landlord_optional), "landlord", ui.form.landlord, ui.fieldErrors, vm::onLandlord)
                ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
            }
        }
    }
}

@Composable
private fun ContactFields(
    title: String,
    key: String,
    c: ApartmentContact,
    errors: Map<String, String>,
    onChange: (ApartmentContact) -> Unit,
) {
    SectionCard(title) {
        OdinTextField(c.name, { onChange(c.copy(name = it)) }, label = { Text(stringResource(R.string.label_name)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OdinTextField(
            c.phone, { onChange(c.copy(phone = it)) }, label = { Text(stringResource(R.string.label_phone)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
            isError = errors.containsKey("$key.phone"), supportingText = { Text(errors["$key.phone"] ?: stringResource(R.string.ui_07_or_254_saved_as_254)) },
            modifier = Modifier.fillMaxWidth(),
        )
        OdinTextField(
            c.phone2, { onChange(c.copy(phone2 = it)) }, label = { Text(stringResource(R.string.ui_alternative_phone)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
            isError = errors.containsKey("$key.phone2"), supportingText = { errors["$key.phone2"]?.let { Text(it) } },
            modifier = Modifier.fillMaxWidth(),
        )
        OdinTextField(
            c.email, { onChange(c.copy(email = it)) }, label = { Text(stringResource(R.string.ui_email_optional)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
            isError = errors.containsKey("$key.email"), supportingText = { errors["$key.email"]?.let { Text(it) } },
            modifier = Modifier.fillMaxWidth(),
        )
        OdinTextField(c.notes, { onChange(c.copy(notes = it)) }, label = { Text(stringResource(R.string.label_notes)) }, modifier = Modifier.fillMaxWidth())
    }
}

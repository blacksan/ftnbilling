package ke.co.ftw.ftnadmin.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.data.equipment.matchingOnus
import ke.co.ftw.ftnadmin.data.equipment.onuSubtitle
import ke.co.ftw.ftnadmin.data.onu.RegisterItem
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinSheet
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.theme.GeistMono

/**
 * Read-only field that shows the chosen ONU of the register (serial, then WAN MAC and model) and opens the chooser on tap. A house's
 * device is always chosen here, never typed. Same pattern as [ApartmentField].
 */
@Composable
fun OnuField(
    selected: RegisterItem?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isError: Boolean = false,
) {
    val fieldDesc = stringResource(R.string.onu_field_desc, selected?.primary ?: stringResource(R.string.none))
    val openLabel = stringResource(R.string.choose_the_onu)
    Box(modifier.fillMaxWidth()) {
        OdinTextField(
            value = selected?.primary.orEmpty(),
            onValueChange = {},
            readOnly = true,
            singleLine = true,
            isError = isError,
            label = { Text(stringResource(R.string.onu_from_the_register)) },
            placeholder = { Text(stringResource(R.string.choose_the_onu)) },
            supportingText = {
                Text(
                    selected?.onuSubtitle ?: stringResource(R.string.onu_choose_hint),
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            },
            trailingIcon = { Icon(Icons.Default.ArrowDropDown, contentDescription = null) },
            enabled = enabled,
            modifier = Modifier.fillMaxWidth(),
        )
        Box(
            Modifier.matchParentSize()
                .clip(MaterialTheme.shapes.extraSmall)
                .semantics { contentDescription = fieldDesc }
                .clickable(enabled = enabled, onClickLabel = openLabel, role = Role.DropdownList, onClick = onClick),
        )
    }
}

/**
 * Bottom sheet listing the [onus] a house can be given (in stock, with a WAN MAC), searchable by serial or MAC (partial, any case,
 * with or without colons). Tapping a row calls [onSelect]; the search's only match is picked with the keyboard's search key.
 */
@Composable
fun OnuPickerSheet(
    onus: List<RegisterItem>,
    selectedId: String?,
    onSelect: (RegisterItem) -> Unit,
    onDismiss: () -> Unit,
) {
    var query by remember { mutableStateOf("") }
    val shown = onus.matchingOnus(query)
    OdinSheet(onDismiss = onDismiss, title = stringResource(R.string.choose_the_onu), scroll = false) {
        OdinTextField(
            value = query,
            onValueChange = { query = it },
            singleLine = true,
            placeholder = { Text(stringResource(R.string.onu_picker_search_hint), maxLines = 1, overflow = TextOverflow.Ellipsis) },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { shown.singleOrNull()?.let(onSelect) }),
            modifier = Modifier.fillMaxWidth(),
        )
        when {
            onus.isEmpty() -> Text(stringResource(R.string.no_onu_in_stock), color = MaterialTheme.colorScheme.onSurfaceVariant)
            shown.isEmpty() -> Text(stringResource(R.string.onu_picker_no_matches), color = MaterialTheme.colorScheme.onSurfaceVariant)
            else -> LazyColumn(Modifier.heightIn(max = 520.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                items(shown, key = { it.id }) { o -> OnuRow(o, selected = o.id == selectedId, onClick = { onSelect(o) }) }
            }
        }
    }
}

@Composable
private fun OnuRow(o: RegisterItem, selected: Boolean, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    OdinCard(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) scheme.primaryContainer else scheme.surfaceContainerHighest,
            contentColor = if (selected) scheme.onPrimaryContainer else scheme.onSurface,
        ),
        border = if (selected) BorderStroke(2.dp, scheme.primary) else null,
    ) {
        Row(Modifier.padding(14.dp).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(o.primary.ifBlank { stringResource(R.string.no_serial) }, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(o.mac, style = MaterialTheme.typography.bodyMedium.copy(fontFamily = GeistMono), maxLines = 1)
                Text(
                    o.model.ifBlank { stringResource(R.string.model_not_recorded) },
                    style = MaterialTheme.typography.bodySmall,
                    color = if (selected) scheme.onPrimaryContainer else scheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (selected) Icon(OdinIcons.Check, contentDescription = stringResource(R.string.selected))
        }
    }
}

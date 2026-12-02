package ke.co.ftw.ftnadmin.ui.designsystem.component

import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

// Check these at font scale 1.0 and 1.3 in Android Studio: nothing may wrap letter by letter.

@Composable
private fun ChipsSample() {
    AppTheme {
        Surface {
            ChipRow {
                listOf("All", "Active", "Expired", "Suspended", "New").forEach {
                    PillChip(selected = it == "All", onClick = {}, label = { ChipLabel(it) })
                }
            }
        }
    }
}

@Preview(widthDp = 360, fontScale = 1.0f, showBackground = true)
@Composable
private fun ChipsNormal() = ChipsSample()

@Preview(widthDp = 360, fontScale = 1.3f, showBackground = true)
@Composable
private fun ChipsLarge() = ChipsSample()

@Composable
private fun CardsSample() {
    AppTheme {
        Surface {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                StatCard(stringResource(R.string.ui_throughput), "123.4", Modifier.fillMaxWidth(), unit = "Mbps", sub = "Up 22.1 Mbps", tone = CardTone.Brand, spark = listOf(1.0, 3.0, 2.0, 5.0, 4.0))
                StatCard(stringResource(R.string.ui_online_houses), "27", Modifier.fillMaxWidth(), unit = "of 40", tone = CardTone.Feature)
            }
        }
    }
}

@Preview(widthDp = 360, fontScale = 1.0f, showBackground = true)
@Composable
private fun CardsNormal() = CardsSample()

@Preview(widthDp = 360, fontScale = 1.5f, showBackground = true)
@Composable
private fun CardsLarge() = CardsSample()

// ---- UI consistency previews (360 dp, dark and light) ----

/** The body of a form sheet (what FormSheet shows on its sheet colour): title, OdinTextFields, Cancel and confirm. */
@Composable
private fun FormSheetBodySample() {
    androidx.compose.material3.Surface(color = androidx.compose.material3.MaterialTheme.colorScheme.surfaceContainerLow) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(ListGap)) {
            androidx.compose.material3.Text("Add an ONU", style = androidx.compose.material3.MaterialTheme.typography.titleLarge)
            OdinTextField("ZTEG12345678", {}, label = { androidx.compose.material3.Text("Serial number") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OdinTextField("", {}, label = { androidx.compose.material3.Text("WAN MAC") }, singleLine = true, isError = true,
                supportingText = { androidx.compose.material3.Text("Enter a MAC like AA:BB:CC:DD:EE:FF") }, modifier = Modifier.fillMaxWidth())
            OdinTextField("", {}, label = { androidx.compose.material3.Text("Model") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            androidx.compose.foundation.layout.Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, androidx.compose.ui.Alignment.End)) {
                androidx.compose.material3.TextButton(onClick = {}) { androidx.compose.material3.Text("Cancel") }
                androidx.compose.material3.Button(onClick = {}) { androidx.compose.material3.Text("Save") }
            }
        }
    }
}

@Preview(name = "Form sheet, 360 dp, dark", widthDp = 360)
@Composable
private fun FormSheetDark() = AppTheme(darkTheme = true) { FormSheetBodySample() }

@Preview(name = "Form sheet, 360 dp, light", widthDp = 360)
@Composable
private fun FormSheetLight() = AppTheme(darkTheme = false) { FormSheetBodySample() }

@Composable
private fun EmptyStateSample() {
    Surface(color = androidx.compose.material3.MaterialTheme.colorScheme.background) {
        EmptyState("No customers yet", body = "Add a customer with the + button.", icon = OdinIcons.Customers)
    }
}

@Preview(name = "Empty state, 360 dp, dark", widthDp = 360)
@Composable
private fun EmptyStateDark() = AppTheme(darkTheme = true) { EmptyStateSample() }

@Preview(name = "Empty state, 360 dp, light", widthDp = 360)
@Composable
private fun EmptyStateLight() = AppTheme(darkTheme = false) { EmptyStateSample() }

@Composable
private fun EquipmentTabsSample() {
    Surface(color = androidx.compose.material3.MaterialTheme.colorScheme.background) {
        ke.co.ftw.ftnadmin.ui.equipment.EquipmentTabChips(
            ke.co.ftw.ftnadmin.ui.equipment.EquipmentTab.Onu,
            ke.co.ftw.ftnadmin.ui.equipment.EquipmentTabCounts(routers = 3, olts = 1, onus = 24, other = 5),
        ) {}
    }
}

@Preview(name = "Equipment tabs, 360 dp, dark", widthDp = 360)
@Composable
private fun EquipmentTabsDark() = AppTheme(darkTheme = true) { EquipmentTabsSample() }

@Preview(name = "Equipment tabs, 360 dp, light", widthDp = 360)
@Composable
private fun EquipmentTabsLight() = AppTheme(darkTheme = false) { EquipmentTabsSample() }

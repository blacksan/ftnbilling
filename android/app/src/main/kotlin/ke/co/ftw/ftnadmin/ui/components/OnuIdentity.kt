package ke.co.ftw.ftnadmin.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.data.onu.SerialIdentity
import ke.co.ftw.ftnadmin.data.onu.boundSummary
import ke.co.ftw.ftnadmin.data.onu.isCleanlyLinked
import ke.co.ftw.ftnadmin.ui.designsystem.component.MonoText
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone

/**
 * What the server says about an ONU's serial-first identity, under its serial: the DeviceID, the reconciler class and
 * identity state as chips, and how it was bound. Shows nothing for an older server that sends none of it.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun OnuIdentityDetails(identity: SerialIdentity, modifier: Modifier = Modifier) {
    val bound = identity.boundSummary
    if (identity.deviceId.isBlank() && identity.identClass.isBlank() && identity.identState.isBlank() && bound.isBlank()) return
    Column(modifier, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        if (identity.deviceId.isNotBlank()) {
            MonoText(identity.deviceId, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (identity.identClass.isNotBlank() || identity.identState.isNotBlank()) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                if (identity.identClass.isNotBlank()) {
                    StatusChip(identity.identClassTitle.ifBlank { identity.identClass }, if (identity.isCleanlyLinked) Tone.Good else Tone.Warn)
                }
                if (identity.identState.isNotBlank()) StatusChip(stringResource(R.string.ident_state_chip, identity.identState), Tone.Neutral)
            }
        }
        if (bound.isNotBlank()) {
            Text(stringResource(R.string.ident_bound, bound), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

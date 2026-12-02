package ke.co.ftw.ftnadmin.ui.lock

import ke.co.ftw.ftnadmin.R
import androidx.compose.ui.res.stringResource
import androidx.activity.compose.LocalActivity
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.fragment.app.FragmentActivity
import ke.co.ftw.ftnadmin.auth.AuthResult
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.SecureScreen
import kotlinx.coroutines.launch

private const val FAILURES_BEFORE_WIPE_OFFER = 3

@Composable
fun LockScreen() {
    SecureScreen()
    val container = LocalContainer.current
    val activity = LocalActivity.current as? FragmentActivity
    val scope = rememberCoroutineScope()
    var failures by rememberSaveable { mutableIntStateOf(0) }
    var message by rememberSaveable { mutableStateOf<String?>(null) }
    var confirmWipe by rememberSaveable { mutableStateOf(false) }

    fun prompt() {
        val host = activity ?: return
        if (!container.appLock.canAuthenticate(host)) {
            message = "No screen lock or biometric is available on this device, so the app cannot be unlocked."
            failures = FAILURES_BEFORE_WIPE_OFFER
            return
        }
        container.appLock.unlockWithPrompt(host) { result ->
            if (result is AuthResult.Failure) {
                failures++
                message = result.message
            }
        }
    }

    LaunchedEffect(Unit) { prompt() }

    Column(
        Modifier.fillMaxSize().safeDrawingPadding().padding(32.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(OdinIcons.Lock, contentDescription = null, modifier = Modifier.size(56.dp), tint = MaterialTheme.colorScheme.primary)
        Spacer(Modifier.height(16.dp))
        Text(stringResource(R.string.ui_odin_connect_is_locked), style = MaterialTheme.typography.headlineSmall)
        message?.let {
            Spacer(Modifier.height(8.dp))
            Text(it, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.error)
        }
        Spacer(Modifier.height(24.dp))
        Button(onClick = ::prompt) { Text(stringResource(R.string.ui_unlock)) }
        if (failures >= FAILURES_BEFORE_WIPE_OFFER) {
            TextButton(onClick = { confirmWipe = true }) { Text(stringResource(R.string.ui_wipe_app_data_2)) }
        }
    }

    if (confirmWipe) {
        AlertDialog(
            onDismissRequest = { confirmWipe = false },
            title = { Text(stringResource(R.string.ui_wipe_app_data)) },
            text = {
                Text(
                    stringResource(R.string.ui_this_signs_you_out_and_removes) +
                        stringResource(R.string.ui_revoke_this_device_in_settings_on),
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    confirmWipe = false
                    scope.launch { container.wipe() }
                }) { Text(stringResource(R.string.ui_wipe)) }
            },
            dismissButton = { TextButton(onClick = { confirmWipe = false }) { Text(stringResource(R.string.action_cancel)) } },
        )
    }
}

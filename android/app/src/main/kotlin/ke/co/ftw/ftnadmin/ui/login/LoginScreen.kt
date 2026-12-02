package ke.co.ftw.ftnadmin.ui.login

import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldColors
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.BuildConfig
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.mark.OdinLiveMark
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinTextField
import ke.co.ftw.ftnadmin.ui.designsystem.component.SecureScreen
import ke.co.ftw.ftnadmin.core.result.vmFactory
import ke.co.ftw.ftnadmin.ui.designsystem.theme.FieldShape
import java.net.URI

@Composable
fun LoginScreen() {
    SecureScreen()
    val container = LocalContainer.current
    val vm: LoginViewModel = viewModel(factory = vmFactory { LoginViewModel(container.auth, container.sessions.signOutReason()) })
    val state by vm.state.collectAsStateWithLifecycle()
    LoginContent(
        state = state,
        onUsername = vm::onUsername,
        onPassword = vm::onPassword,
        onTotp = vm::onTotp,
        onRecovery = vm::onRecovery,
        onSetupCode = vm::onSetupCode,
        onToggleMode = vm::toggleMode,
        onToggleSetup = vm::toggleSetupCode,
        onSubmit = vm::submit,
        serverHost = serverHost(BuildConfig.API_BASE),
    )
}

/** Host part of the server address for the sign-in header ("odin.co.ke"); the address itself when it does not parse. */
internal fun serverHost(base: String): String = runCatching { URI(base).host }.getOrNull()?.takeIf { it.isNotBlank() } ?: base

/** Brand block: the globe-and-bolt mark over "odin" and a letter-spaced "CONNECT", read by TalkBack as one heading. */
@Composable
private fun BrandLockup() {
    Column(
        Modifier.fillMaxWidth().clearAndSetSemantics {
            contentDescription = "Odin Connect"
            heading()
        },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        // The living mark at the static mark's proportions (ring 311 of 400 units), with every city light.
        OdinLiveMark(size = 150.dp, ringDiameter = 150.dp * (311f / 400f), allLights = true)
        Text(stringResource(R.string.ui_odin), style = MaterialTheme.typography.displayMedium, color = MaterialTheme.colorScheme.onSurface)
        Text(
            stringResource(R.string.ui_connect),
            style = MaterialTheme.typography.labelLarge.copy(letterSpacing = 6.sp),
            color = MaterialTheme.colorScheme.primary,
        )
    }
}

@Composable
fun LoginContent(
    state: LoginUiState,
    onUsername: (String) -> Unit,
    onPassword: (String) -> Unit,
    onTotp: (String) -> Unit,
    onRecovery: (String) -> Unit,
    onSetupCode: (String) -> Unit,
    onToggleMode: () -> Unit,
    onToggleSetup: () -> Unit,
    onSubmit: () -> Unit,
    serverHost: String = "",
) {
    Scaffold(containerColor = MaterialTheme.colorScheme.background) { inner ->
        Column(
            Modifier.fillMaxSize().padding(inner).safeDrawingPadding().imePadding()
                .verticalScroll(rememberScrollState()).padding(horizontal = 28.dp, vertical = 24.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            BrandLockup()
            Spacer(Modifier.height(4.dp))
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    stringResource(R.string.ui_admin_sign_in),
                    style = MaterialTheme.typography.headlineSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.semantics { heading() },
                )
                if (serverHost.isNotBlank()) {
                    Text(serverHost, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
                }
            }
            Spacer(Modifier.height(4.dp))

            OdinTextField(
                value = state.username,
                onValueChange = onUsername,
                label = { Text(stringResource(R.string.username)) },
                singleLine = true,
                enabled = !state.busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text, imeAction = ImeAction.Next),
                containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            )
            OdinTextField(
                value = state.password,
                onValueChange = onPassword,
                label = { Text(stringResource(R.string.password)) },
                singleLine = true,
                enabled = !state.busy,
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Next),
                containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            )
            if (state.mode == FactorMode.Totp) {
                OdinTextField(
                    value = state.totp,
                    onValueChange = onTotp,
                    label = { Text(stringResource(R.string.ui_authenticator_code)) },
                    supportingText = { Text(stringResource(R.string.ui_6_digits_from_your_authenticator_app)) },
                    singleLine = true,
                    enabled = !state.busy,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onSubmit() }),
                    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                OdinTextField(
                    value = state.recoveryCode,
                    onValueChange = onRecovery,
                    label = { Text(stringResource(R.string.ui_recovery_code)) },
                    supportingText = { Text(stringResource(R.string.ui_one_of_your_saved_single_use)) },
                    singleLine = true,
                    enabled = !state.busy,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onSubmit() }),
                    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            TextButton(onClick = onToggleMode, enabled = !state.busy) {
                Text(if (state.mode == FactorMode.Totp) stringResource(R.string.ui_use_a_recovery_code_instead) else stringResource(R.string.ui_use_the_authenticator_code_instead))
            }
            if (state.showSetupCode) {
                OdinTextField(
                    value = state.setupCode,
                    onValueChange = onSetupCode,
                    label = { Text(stringResource(R.string.ui_setup_code_first_sign_in_only)) },
                    singleLine = true,
                    enabled = !state.busy,
                    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                TextButton(onClick = onToggleSetup, enabled = !state.busy) { Text(stringResource(R.string.ui_i_have_a_setup_code)) }
            }

            state.error?.let {
                Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
            }

            Button(
                onClick = onSubmit,
                enabled = state.canSubmit,
                shape = FieldShape,
                modifier = Modifier.fillMaxWidth().height(56.dp),
            ) {
                Text(if (state.busy) stringResource(R.string.ui_signing_in) else stringResource(R.string.ui_sign_in))
            }
        }
    }
}

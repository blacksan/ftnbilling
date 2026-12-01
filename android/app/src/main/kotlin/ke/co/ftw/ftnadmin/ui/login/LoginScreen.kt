package ke.co.ftw.ftnadmin.ui.login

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
import ke.co.ftw.ftnadmin.ui.common.LocalContainer
import ke.co.ftw.ftnadmin.ui.common.OdinLiveMark
import ke.co.ftw.ftnadmin.ui.common.SecureScreen
import ke.co.ftw.ftnadmin.ui.common.vmFactory
import ke.co.ftw.ftnadmin.ui.theme.FieldShape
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

/** Filled field of the sign-in form: card colour, no underline, 18 dp corners. */
@Composable
private fun fieldColors(): TextFieldColors {
    val s = MaterialTheme.colorScheme
    return TextFieldDefaults.colors(
        focusedContainerColor = s.surfaceContainerLow,
        unfocusedContainerColor = s.surfaceContainerLow,
        disabledContainerColor = s.surfaceContainerLow,
        errorContainerColor = s.surfaceContainerLow,
        // A primary underline shows focus and a red one shows an error; at rest the field has none.
        focusedIndicatorColor = s.primary,
        unfocusedIndicatorColor = Color.Transparent,
        disabledIndicatorColor = Color.Transparent,
        errorIndicatorColor = s.error,
    )
}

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
        Text("odin", style = MaterialTheme.typography.displayMedium, color = MaterialTheme.colorScheme.onSurface)
        Text(
            "CONNECT",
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
                    "Admin sign-in",
                    style = MaterialTheme.typography.headlineSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.semantics { heading() },
                )
                if (serverHost.isNotBlank()) {
                    Text(serverHost, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
                }
            }
            Spacer(Modifier.height(4.dp))

            TextField(
                value = state.username,
                onValueChange = onUsername,
                label = { Text("Username") },
                singleLine = true,
                enabled = !state.busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text, imeAction = ImeAction.Next),
                shape = FieldShape,
                colors = fieldColors(),
                modifier = Modifier.fillMaxWidth(),
            )
            TextField(
                value = state.password,
                onValueChange = onPassword,
                label = { Text("Password") },
                singleLine = true,
                enabled = !state.busy,
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Next),
                shape = FieldShape,
                colors = fieldColors(),
                modifier = Modifier.fillMaxWidth(),
            )
            if (state.mode == FactorMode.Totp) {
                TextField(
                    value = state.totp,
                    onValueChange = onTotp,
                    label = { Text("Authenticator code") },
                    supportingText = { Text("6 digits from your authenticator app") },
                    singleLine = true,
                    enabled = !state.busy,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onSubmit() }),
                    shape = FieldShape,
                    colors = fieldColors(),
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                TextField(
                    value = state.recoveryCode,
                    onValueChange = onRecovery,
                    label = { Text("Recovery code") },
                    supportingText = { Text("One of your saved single-use codes") },
                    singleLine = true,
                    enabled = !state.busy,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onSubmit() }),
                    shape = FieldShape,
                    colors = fieldColors(),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            TextButton(onClick = onToggleMode, enabled = !state.busy) {
                Text(if (state.mode == FactorMode.Totp) "Use a recovery code instead" else "Use the authenticator code instead")
            }
            if (state.showSetupCode) {
                TextField(
                    value = state.setupCode,
                    onValueChange = onSetupCode,
                    label = { Text("Setup code (first sign-in only)") },
                    singleLine = true,
                    enabled = !state.busy,
                    shape = FieldShape,
                    colors = fieldColors(),
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                TextButton(onClick = onToggleSetup, enabled = !state.busy) { Text("I have a setup code") }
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
                Text(if (state.busy) "Signing in..." else "Sign in")
            }
        }
    }
}

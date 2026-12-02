package ke.co.ftw.ftnadmin.ui.app

import android.app.KeyguardManager
import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.compositionLocalOf
import ke.co.ftw.ftnadmin.AppContainer

val LocalContainer = compositionLocalOf<AppContainer> { error("AppContainer not provided") }

/** Keeps FLAG_SECURE on while this screen is shown, whatever the user setting says. */
@Composable
fun SecureScreen() {
    val security = LocalContainer.current.windowSecurity
    DisposableEffect(security) {
        security.acquire()
        onDispose { security.release() }
    }
}

fun Context.isDeviceSecure(): Boolean = getSystemService(KeyguardManager::class.java)?.isDeviceSecure == true

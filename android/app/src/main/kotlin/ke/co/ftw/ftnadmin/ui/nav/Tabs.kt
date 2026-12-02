package ke.co.ftw.ftnadmin.ui.nav

import androidx.annotation.StringRes
import androidx.compose.runtime.getValue
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.navigation.NavDestination
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavDestination.Companion.hierarchy
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import kotlin.reflect.KClass

internal enum class Tab(val route: Any, val type: KClass<*>, @StringRes val label: Int, val icon: ImageVector) {
    Home(HomeRoute, HomeRoute::class, R.string.tab_home, OdinIcons.Home),
    Network(NetworkRoute, NetworkRoute::class, R.string.tab_network, OdinIcons.Network),
    Customers(CustomersRoute, CustomersRoute::class, R.string.tab_customers, OdinIcons.Customers),
    Payments(PaymentsRoute(), PaymentsRoute::class, R.string.tab_payments, OdinIcons.Payments),
    More(MoreRoute, MoreRoute::class, R.string.tab_more, OdinIcons.More),
}

/** Index of the tab this destination belongs to, or -1 for the screens outside the five tabs. */
internal fun NavDestination?.tabIndex(): Int =
    if (this == null) -1 else Tab.entries.indexOfFirst { t -> hierarchy.any { it.hasRoute(t.type) } }

/** Bottom-bar and tab-slide timing (mock-up: .42 s on the emphasized curve, fades a little shorter). */
internal const val MOVE_MS = 420
internal const val FADE_MS = 300

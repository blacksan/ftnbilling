package ke.co.ftw.ftnadmin.ui.nav

import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.add
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteScaffold
import androidx.compose.material3.adaptive.navigationsuite.NavigationSuiteType
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.foundation.text.TextAutoSize
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavDestination
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavDestination.Companion.hierarchy
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.alerts.AlertsScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentDetailScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentFormScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentsScreen
import ke.co.ftw.ftnadmin.ui.designsystem.component.FloatingPill
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.LocalFloatingBarInsets
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinEmphasizedEasing
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.component.isDark
import ke.co.ftw.ftnadmin.ui.customers.CustomerDetailScreen
import ke.co.ftw.ftnadmin.ui.customers.CustomersScreen
import ke.co.ftw.ftnadmin.ui.customers.add.AddCustomerScreen
import ke.co.ftw.ftnadmin.ui.home.HomeScreen
import ke.co.ftw.ftnadmin.ui.more.AddRouterScreen
import ke.co.ftw.ftnadmin.ui.more.EditRouterScreen
import ke.co.ftw.ftnadmin.ui.more.MoreScreen
import ke.co.ftw.ftnadmin.ui.network.NetworkLinks
import ke.co.ftw.ftnadmin.ui.network.NetworkScreen
import ke.co.ftw.ftnadmin.ui.newdevices.NewDevicesScreen
import ke.co.ftw.ftnadmin.ui.payments.PaymentFilter
import ke.co.ftw.ftnadmin.ui.payments.PaymentsScreen
import ke.co.ftw.ftnadmin.ui.routers.RouterDetailScreen
import ke.co.ftw.ftnadmin.ui.routers.setup.SetupScreen
import ke.co.ftw.ftnadmin.ui.settings.SettingsScreen
import kotlin.reflect.KClass

/**
 * Adaptive shell. Phones get the floating pill bar of the Odin Connect design over the content; from 600 dp wide the
 * NavigationSuiteScaffold rail is used as before. Neither shows on the screens outside the five tabs.
 */
@Composable
fun MainShell(user: UserInfo) {
    val container = LocalContainer.current
    LaunchedEffect(Unit) { container.routerContext.refresh() }

    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val destination = entry?.destination
    fun isSelected(t: Tab) = destination?.hierarchy?.any { it.hasRoute(t.type) } == true
    val showBars = Tab.entries.any(::isSelected)
    val wide = LocalConfiguration.current.screenWidthDp >= 600
    val layout = if (showBars && wide) NavigationSuiteType.NavigationRail else NavigationSuiteType.None
    val floating = showBars && !wide

    fun go(tab: Tab) = nav.navigate(tab.route) {
        popUpTo(nav.graph.findStartDestination().id) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }

    NavigationSuiteScaffold(
        navigationSuiteItems = {
            Tab.entries.forEach { t ->
                val selected = isSelected(t)
                item(
                    selected = selected,
                    onClick = { go(t) },
                    icon = { Icon(t.icon, contentDescription = null) },
                    // One weight for every state, so the label does not change width when the tab is selected; the indicator shows selection.
                    label = { Text(stringResource(t.label), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                )
            }
        },
        layoutType = layout,
        containerColor = MaterialTheme.colorScheme.background,
    ) {
        // The rail does not take the bottom inset, so content keeps clear of the gesture bar. On phones the floating bar
        // floats over the content, and the tab screens keep clear of it through LocalFloatingBarInsets.
        val bottomInset = if (layout == NavigationSuiteType.NavigationRail) Modifier.navigationBarsPadding() else Modifier
        val barInsets = if (floating) {
            WindowInsets.navigationBars.only(WindowInsetsSides.Bottom).add(WindowInsets(bottom = FloatingBarClearance))
        } else {
            WindowInsets(0.dp, 0.dp, 0.dp, 0.dp)
        }
        CompositionLocalProvider(LocalFloatingBarInsets provides barInsets) {
            Box(Modifier.fillMaxSize().then(bottomInset)) {
                Destinations(nav, user)
                AnimatedVisibility(
                    visible = floating,
                    modifier = Modifier.align(Alignment.BottomCenter),
                    enter = slideInVertically(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { it } + fadeIn(tween(FADE_MS)),
                    exit = slideOutVertically(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { it } + fadeOut(tween(FADE_MS)),
                ) {
                    FloatingNavBar(selected = Tab.entries.firstOrNull(::isSelected), onSelect = ::go)
                }
            }
        }
    }
}

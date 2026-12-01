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
import ke.co.ftw.ftnadmin.ui.theme.AppTheme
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
import ke.co.ftw.ftnadmin.ui.common.FloatingPill
import ke.co.ftw.ftnadmin.ui.common.LocalContainer
import ke.co.ftw.ftnadmin.ui.common.LocalFloatingBarInsets
import ke.co.ftw.ftnadmin.ui.common.OdinEmphasizedEasing
import ke.co.ftw.ftnadmin.ui.common.OdinIcons
import ke.co.ftw.ftnadmin.ui.common.isDark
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

private enum class Tab(val route: Any, val type: KClass<*>, @StringRes val label: Int, val icon: ImageVector) {
    Home(HomeRoute, HomeRoute::class, R.string.tab_home, OdinIcons.Home),
    Network(NetworkRoute, NetworkRoute::class, R.string.tab_network, OdinIcons.Network),
    Customers(CustomersRoute, CustomersRoute::class, R.string.tab_customers, OdinIcons.Customers),
    Payments(PaymentsRoute(), PaymentsRoute::class, R.string.tab_payments, OdinIcons.Payments),
    More(MoreRoute, MoreRoute::class, R.string.tab_more, OdinIcons.More),
}

/** Index of the tab this destination belongs to, or -1 for the screens outside the five tabs. */
private fun NavDestination?.tabIndex(): Int =
    if (this == null) -1 else Tab.entries.indexOfFirst { t -> hierarchy.any { it.hasRoute(t.type) } }

/** Bottom-bar and tab-slide timing (mock-up: .42 s on the emphasized curve, fades a little shorter). */
private const val MOVE_MS = 420
private const val FADE_MS = 300

/*
 * Bottom bar sizing at 360 dp wide, 1.0 font scale:
 *   bar = 360 - 2 x 12 side margin = 336; inside its 8 dp padding = 320
 *   four unselected tabs = 4 x (10 + 28 + 10) = 192 (the 48 dp minimum touch target)
 *   selected tab budget = 320 - 192 = 128 = 12 + 28 icon + 6 gap + label + 12  ->  label <= 70 dp
 *   "Customers" in Outfit SemiBold: 74 dp at 15 sp, so about 69 dp at 14 sp: fits. At the 1.15 font-scale cap (16.1 sp) it
 *   would need ~79 dp, so autoSize steps it down (12 sp x 1.15 = 13.8 sp, ~68 dp) before any ellipsis.
 */
private val BAR_SIDE = 12.dp
private val SELECTED_PAD = 12.dp
private val UNSELECTED_PAD = 10.dp
private val LABEL_GAP = 6.dp
private val LABEL_SIZE = 14.sp
private const val MAX_LABEL_FONT_SCALE = 1.15f

/** Space kept under tab content for the floating bar: 18 dp gap + 68 dp bar + 10 dp breathing room. */
private val FloatingBarClearance = 96.dp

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

/**
 * The phone bottom bar: a floating pill 12 dp from the sides and 18 dp above the gesture bar. Every tab shows its duotone
 * icon; only the selected one shows its label, in a filled pill. TalkBack reads each item as a tab with its name.
 */
@Composable
private fun FloatingNavBar(selected: Tab?, onSelect: (Tab) -> Unit, modifier: Modifier = Modifier) {
    FloatingPill(
        modifier
            .navigationBarsPadding()
            .padding(start = BAR_SIDE, end = BAR_SIDE, bottom = 18.dp)
            .selectableGroup(),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Tab.entries.forEach { t ->
                val on = t == selected
                // The selected item takes what is left after the four 48 dp tabs; its label shrinks (then, as a last
                // resort, ends in an ellipsis) instead of pushing the other tabs out of the bar.
                NavPillItem(t, on, onClick = { onSelect(t) }, modifier = if (on) Modifier.weight(1f, fill = false) else Modifier)
            }
        }
    }
}

@Composable
private fun NavPillItem(tab: Tab, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val s = MaterialTheme.colorScheme
    val dark = s.isDark()
    val pill = if (dark) s.primary else s.inverseSurface
    val onPill = if (dark) s.onPrimary else s.inverseOnSurface
    val bg by animateColorAsState(if (selected) pill else pill.copy(alpha = 0f), tween(FADE_MS), label = "navPill")
    val fg by animateColorAsState(if (selected) onPill else s.onSurfaceVariant, tween(FADE_MS), label = "navContent")
    val padding by animateDpAsState(if (selected) SELECTED_PAD else UNSELECTED_PAD, tween(MOVE_MS, easing = OdinEmphasizedEasing), label = "navPadding")
    val name = stringResource(tab.label)
    Row(
        modifier
            .height(52.dp)
            .clip(CircleShape)
            .background(bg)
            .selectable(selected = selected, onClick = onClick, role = Role.Tab)
            .semantics { contentDescription = name }
            .padding(horizontal = padding),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(tab.icon, contentDescription = null, tint = fg, modifier = Modifier.size(28.dp))
        AnimatedVisibility(
            visible = selected,
            enter = expandHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing), expandFrom = Alignment.Start) + fadeIn(tween(FADE_MS)),
            exit = shrinkHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing), shrinkTowards = Alignment.Start) + fadeOut(tween(FADE_MS)),
        ) {
            // Large-font users get a larger label, capped at 1.15x so "Customers" still fits beside four tabs.
            val d = LocalDensity.current
            CompositionLocalProvider(LocalDensity provides Density(d.density, d.fontScale.coerceAtMost(MAX_LABEL_FONT_SCALE))) {
                Text(
                    name,
                    style = MaterialTheme.typography.labelLarge.copy(fontSize = LABEL_SIZE),
                    color = fg,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    autoSize = TextAutoSize.StepBased(minFontSize = 12.sp, maxFontSize = LABEL_SIZE),
                    // The item's content description already says the name.
                    modifier = Modifier.padding(start = LABEL_GAP).clearAndSetSemantics {},
                )
            }
        }
    }
}

@Preview(name = "Bottom bar, 360 dp", widthDp = 360, showBackground = true)
@Composable
private fun FloatingNavBar360Preview() {
    AppTheme(darkTheme = true) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            FloatingNavBar(selected = Tab.Customers, onSelect = {})
        }
    }
}

@Preview(name = "Bottom bar, 360 dp, light, font 1.3", widthDp = 360, fontScale = 1.3f, showBackground = true)
@Composable
private fun FloatingNavBar360LargeFontPreview() {
    AppTheme(darkTheme = false) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            FloatingNavBar(selected = Tab.Customers, onSelect = {})
        }
    }
}

/** Tab-to-tab moves slide in the direction of travel with a fade; everything else keeps the NavHost default fade. */
private fun AnimatedContentTransitionScope<NavBackStackEntry>.tabDirection(): Int {
    val from = initialState.destination.tabIndex()
    val to = targetState.destination.tabIndex()
    return if (from >= 0 && to >= 0 && from != to) (if (to > from) 1 else -1) else 0
}

private fun AnimatedContentTransitionScope<NavBackStackEntry>.enter(): EnterTransition {
    val d = tabDirection()
    return if (d == 0) {
        fadeIn(tween(700))
    } else {
        slideInHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { it * d } + fadeIn(tween(FADE_MS))
    }
}

private fun AnimatedContentTransitionScope<NavBackStackEntry>.exit(): ExitTransition {
    val d = tabDirection()
    return if (d == 0) {
        fadeOut(tween(700))
    } else {
        slideOutHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { -it * d } + fadeOut(tween(FADE_MS))
    }
}

@Composable
private fun Destinations(nav: NavHostController, user: UserInfo) {
    val openAlerts = { nav.navigate(AlertsRoute) { launchSingleTop = true } }
    val openAccount = { id: String -> nav.navigate(CustomerRoute(id)) }
    NavHost(
        nav,
        startDestination = HomeRoute,
        enterTransition = { enter() },
        exitTransition = { exit() },
        popEnterTransition = { enter() },
        popExitTransition = { exit() },
    ) {
        composable<HomeRoute> {
            HomeScreen(
                user = user,
                onAlerts = openAlerts,
                onSetup = { nav.navigate(RouterRoute(it)) },
                onRouter = { nav.navigate(RouterRoute(it)) },
                onExpiring = { nav.navigate(CustomersRoute) { launchSingleTop = true } },
                onNewDevices = { nav.navigate(NewDevicesRoute()) },
                onUnmatchedPayments = { nav.navigate(PaymentsRoute(unmatched = true)) },
            )
        }
        composable<NetworkRoute> {
            NetworkScreen(
                user = user,
                onAlerts = openAlerts,
                onOpenCustomer = openAccount,
                onChangeMac = { id -> nav.navigate(CustomerRoute(id, editMac = true)) },
                onCreateCustomer = { routerId, mac -> nav.navigate(AddCustomerRoute(routerId, mac)) },
                links = NetworkLinks(
                    onApartment = { nav.navigate(ApartmentRoute(it)) },
                    onRouter = { nav.navigate(RouterRoute(it)) },
                    onOlt = { nav.navigate(OltFormRoute(id = it)) },
                    // An ONU in a house opens its customer; one not installed yet opens the ONU tab of Equipment.
                    onOnu = { accountId -> if (accountId.isNotBlank()) openAccount(accountId) else nav.navigate(EquipmentRoute("onu")) },
                    onOther = { nav.navigate(EquipmentRoute("other")) },
                    onAddGps = { nav.navigate(ApartmentFormRoute(it)) },
                ),
            )
        }
        composable<CustomersRoute> {
            CustomersScreen(
                user = user,
                onAlerts = openAlerts,
                onOpen = openAccount,
                onAdd = { nav.navigate(AddCustomerRoute()) },
                onApartments = { nav.navigate(ApartmentsRoute) },
                onEquipment = { nav.navigate(EquipmentRoute()) },
            )
        }
        composable<EquipmentRoute> { e ->
            ke.co.ftw.ftnadmin.ui.equipment.EquipmentTabsScreen(
                user = user,
                initialTab = ke.co.ftw.ftnadmin.ui.equipment.EquipmentTab.fromKey(e.toRoute<EquipmentRoute>().tab),
                onBack = { nav.popBackStack() },
                onOpenRouter = { nav.navigate(RouterRoute(it)) },
                onAddRouter = { nav.navigate(AddRouterRoute) },
                onAddOlt = { nav.navigate(OltFormRoute(routerId = it)) },
                onEditOlt = { nav.navigate(OltFormRoute(id = it)) },
                onAddOnu = { nav.navigate(OnuRegisterRoute) },
                onOpenAccount = openAccount,
                onTree = { nav.navigate(EquipmentTreeRoute) },
            )
        }
        composable<EquipmentTreeRoute> {
            ke.co.ftw.ftnadmin.ui.equipment.EquipmentScreen(
                user = user,
                onBack = { nav.popBackStack() },
                onOpenAccount = openAccount,
                onAddOlt = { nav.navigate(OltFormRoute(routerId = it)) },
                onEditOlt = { nav.navigate(OltFormRoute(id = it)) },
            )
        }
        composable<OltFormRoute> { e ->
            val r = e.toRoute<OltFormRoute>()
            ke.co.ftw.ftnadmin.ui.equipment.OltFormScreen(
                oltId = r.id,
                initialSiteId = r.routerId,
                onBack = { nav.popBackStack() },
                onSaved = { nav.popBackStack() },
            )
        }
        composable<PaymentsRoute> { e ->
            val r = e.toRoute<PaymentsRoute>()
            PaymentsScreen(user, onAlerts = openAlerts, initialFilter = if (r.unmatched) PaymentFilter.Unmatched else PaymentFilter.All)
        }
        composable<MoreRoute> {
            MoreScreen(
                user = user,
                onAlerts = openAlerts,
                onSetupChecks = { nav.navigate(SetupRoute(it)) },
                onRouterSetup = { nav.navigate(RouterRoute(it)) },
                onEquipment = { nav.navigate(EquipmentRoute()) },
                onApartments = { nav.navigate(ApartmentsRoute) },
                onAlertList = { nav.navigate(AlertsRoute) },
                onSettings = { nav.navigate(SettingsRoute) },
            )
        }
        composable<CustomerRoute> { e ->
            CustomerDetailScreen(
                id = e.toRoute<CustomerRoute>().id,
                openEditMac = e.toRoute<CustomerRoute>().editMac,
                user = user,
                onBack = { nav.popBackStack() },
                onOpenOther = openAccount,
            )
        }
        composable<AddCustomerRoute> { e ->
            val r = e.toRoute<AddCustomerRoute>()
            AddCustomerScreen(
                routerId = r.routerId,
                mac = r.mac,
                onBack = { nav.popBackStack() },
                onOpenAccount = openAccount,
            )
        }
        composable<RouterRoute> { e ->
            val id = e.toRoute<RouterRoute>().id
            RouterDetailScreen(
                id = id,
                user = user,
                onBack = { nav.popBackStack() },
                onNewDevices = { nav.navigate(NewDevicesRoute(it)) },
                onOpenAccount = openAccount,
                onChecks = { nav.navigate(SetupRoute(it)) },
                onPorts = { id2, name -> nav.navigate(PortsRoute(id2, name)) },
                onEdit = { nav.navigate(EditRouterRoute(it)) },
                onOnus = { nav.navigate(OnusRoute(it)) },
            )
        }
        composable<OnusRoute> { e ->
            ke.co.ftw.ftnadmin.ui.onu.OnusScreen(
                siteId = e.toRoute<OnusRoute>().routerId,
                user = user,
                onBack = { nav.popBackStack() },
                onOpenAccount = openAccount,
                onRegister = { nav.navigate(OnuRegisterRoute) },
            )
        }
        composable<OnuRegisterRoute> {
            ke.co.ftw.ftnadmin.ui.onu.RegisterScreen(user = user, onBack = { nav.popBackStack() })
        }
        composable<AddRouterRoute> {
            AddRouterScreen(onBack = { nav.popBackStack() }, onOpenRouter = { nav.navigate(RouterRoute(it)) })
        }
        composable<SetupRoute> { e ->
            val id = e.toRoute<SetupRoute>().id
            SetupScreen(id, user, onBack = { nav.popBackStack() })
        }
        composable<PortsRoute> { e ->
            val r = e.toRoute<PortsRoute>()
            ke.co.ftw.ftnadmin.ui.routers.ports.PortsScreen(r.id, r.name, onBack = { nav.popBackStack() })
        }
        composable<EditRouterRoute> { e ->
            val routerId = e.toRoute<EditRouterRoute>().id
            EditRouterScreen(routerId, onBack = { nav.popBackStack() }, onOpenPorts = { name -> nav.navigate(PortsRoute(routerId, name)) })
        }
        composable<NewDevicesRoute> { e ->
            NewDevicesScreen(
                siteId = e.toRoute<NewDevicesRoute>().routerId,
                user = user,
                onBack = { nav.popBackStack() },
                onOpenAccount = openAccount,
            )
        }
        composable<ApartmentsRoute> {
            ApartmentsScreen(
                user = user,
                onBack = { nav.popBackStack() },
                onOpen = { nav.navigate(ApartmentRoute(it)) },
                onAdd = { nav.navigate(ApartmentFormRoute()) },
            )
        }
        composable<ApartmentRoute> { e ->
            ApartmentDetailScreen(
                id = e.toRoute<ApartmentRoute>().id,
                user = user,
                onBack = { nav.popBackStack() },
                onEdit = { nav.navigate(ApartmentFormRoute(it)) },
                onOpenAccount = openAccount,
                onOpenRouter = { nav.navigate(RouterRoute(it)) },
            )
        }
        composable<ApartmentFormRoute> { e ->
            ApartmentFormScreen(
                id = e.toRoute<ApartmentFormRoute>().id,
                onBack = { nav.popBackStack() },
                onSaved = { id ->
                    // Land on the apartment page; the form is not kept in the back stack.
                    nav.navigate(ApartmentRoute(id)) { popUpTo<ApartmentFormRoute> { inclusive = true } }
                },
            )
        }
        composable<AlertsRoute> { AlertsScreen(user, onBack = { nav.popBackStack() }) }
        composable<SettingsRoute> { SettingsScreen(onBack = { nav.popBackStack() }) }
    }
}

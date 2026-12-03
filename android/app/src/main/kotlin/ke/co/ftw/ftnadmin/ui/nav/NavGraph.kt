package ke.co.ftw.ftnadmin.ui.nav

import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.ui.alerts.AlertsScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentDetailScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentFormScreen
import ke.co.ftw.ftnadmin.ui.apartments.ApartmentsScreen
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinEmphasizedEasing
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

/** Tab-to-tab moves slide in the direction of travel with a fade; everything else keeps the NavHost default fade. */
internal fun AnimatedContentTransitionScope<NavBackStackEntry>.tabDirection(): Int {
    val from = initialState.destination.tabIndex()
    val to = targetState.destination.tabIndex()
    return if (from >= 0 && to >= 0 && from != to) (if (to > from) 1 else -1) else 0
}

internal fun AnimatedContentTransitionScope<NavBackStackEntry>.enter(): EnterTransition {
    val d = tabDirection()
    return if (d == 0) {
        fadeIn(tween(700))
    } else {
        slideInHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { it * d } + fadeIn(tween(FADE_MS))
    }
}

internal fun AnimatedContentTransitionScope<NavBackStackEntry>.exit(): ExitTransition {
    val d = tabDirection()
    return if (d == 0) {
        fadeOut(tween(700))
    } else {
        slideOutHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing)) { -it * d } + fadeOut(tween(FADE_MS))
    }
}

@Composable
internal fun Destinations(nav: NavHostController, user: UserInfo) {
    val openAlerts = { nav.navigate(AlertsRoute) { launchSingleTop = true } }
    val openAccount = { id: String -> nav.navigate(CustomerRoute(id)) }
    val openTab = { route: Any ->
        nav.navigate(route) {
            popUpTo(nav.graph.findStartDestination().id) { saveState = true }
            launchSingleTop = true
            restoreState = true
        }
    }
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
                onAlerts = openAlerts,
                onNewDevices = { nav.navigate(NewDevicesRoute()) },
                onUnmatchedPayments = { nav.navigate(PaymentsRoute(unmatched = true)) },
                // The tabs, opened as the tab bar opens them (their state kept, no second copy on the stack).
                onPayments = { openTab(PaymentsRoute()) },
                onHouses = { openTab(CustomersRoute) },
                onRouters = { openTab(NetworkRoute) },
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
                onOpenRegister = { nav.navigate(OnuRegisterRoute) },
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

package ke.co.ftw.ftnadmin.domain

import ke.co.ftw.ftnadmin.data.onu.SerialIdentity
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// Models mirror docs/api-v1.md section B. Every field has a default so a server that adds, drops
// or nulls a field never crashes the app.

@Serializable
data class Page<T>(
    val items: List<T> = emptyList(),
    @SerialName("next_cursor") val nextCursor: String? = null,
)

@Serializable
data class ItemList<T>(val items: List<T> = emptyList())

@Serializable
data class PackageRef(
    val id: String = "",
    val name: String = "",
    @SerialName("speed_mbps") val speedMbps: Int = 0,
    @SerialName("price_kes") val priceKes: Long = 0,
)

@Serializable
data class RouterState(
    @SerialName("in_sync") val inSync: Boolean = true,
    @SerialName("suspended_on_router") val suspendedOnRouter: Boolean = false,
    @SerialName("lease_status") val leaseStatus: String = "none",
    @SerialName("last_seen") val lastSeen: String? = null,
    /** The router port the ONT's MAC sits on (bridge host table); blank when the router has not said. */
    val port: String = "",
    @SerialName("pending_task") val pendingTask: Boolean = false,
    @SerialName("last_error") val lastError: String = "",
    // pppoe (access_mode=pppoe): identity is the PPPoE username (= account code) and liveness is the live
    // RADIUS session. ipoe accounts report access_mode "ipoe" and leave the ppp_* fields empty.
    @SerialName("access_mode") val accessMode: String = "ipoe",
    @SerialName("ppp_username") val pppUsername: String = "",
    @SerialName("ppp_online") val pppOnline: Boolean = false,
    @SerialName("ppp_last_seen") val pppLastSeen: String? = null,
    @SerialName("ppp_framed_ip") val pppFramedIp: String = "",
) {
    val isPppoe: Boolean get() = accessMode == "pppoe"
}

/** The account's bound MAC with its maker, state and port (the "Devices on this account" card). */
@Serializable
data class AccountDevice(
    val mac: String = "",
    val vendor: String = "",
    val online: Boolean = false,
    @SerialName("last_seen") val lastSeen: String? = null,
    val port: String = "",
)

/** One item of the equipment register installed at the account's house. */
@Serializable
data class EquipmentItem(
    val id: String = "",
    val kind: String = "",
    val serial: String = "",
    val mac: String = "",
    val model: String = "",
    val status: String = "",
)

@Serializable
data class Customer(
    val id: String = "",
    val name: String = "",
    val phone: String = "",
    val email: String = "",
)

@Serializable
data class AccountEvent(
    val time: String = "",
    val msg: String = "",
    val actor: String = "",
)

@Serializable
data class Usage(@SerialName("month_bytes") val monthBytes: Long = 0)

/** List rows and the detail response share this shape; detail adds [customer], [payments], [events] and [usage]. */
@Serializable
data class Account(
    val id: String = "",
    val code: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    @SerialName("router_id") val routerId: String = "",
    @SerialName("router_name") val routerName: String = "",
    val flat: String = "",
    /** The apartment (building) and the unit in it; null for an account that has no apartment yet. */
    val apartment: AptRef? = null,
    val unit: String = "",
    /** Why the server is not provisioning the account, in words; empty when fine. */
    val problem: String = "",
    val floor: String = "",
    val mac: String = "",
    @SerialName("mac_conflict") val macConflict: Boolean = false,
    val ip: String = "",
    val tenant: String = "",
    val phone: String = "",
    val whatsapp: String = "",
    /** The WhatsApp number is the phone number and follows it (the "same as the phone" box). */
    @SerialName("wa_same_phone") val waSamePhone: Boolean = false,
    /** Free-text notes on the account (the web's Details form edits them too). */
    val notes: String = "",
    val state: String = "new",
    val suspended: Boolean = false,
    @SerialName("package") val pkg: PackageRef? = null,
    @SerialName("expires_at") val expiresAt: String? = null,
    val router: RouterState? = null,
    @SerialName("customer_id") val customerId: String = "",
    @SerialName("created_at") val createdAt: String = "",
    val customer: Customer? = null,
    /** Detail only: the bound MAC with maker, online state and port. */
    val device: AccountDevice? = null,
    /** Detail only: the equipment register items installed at the house. */
    val equipment: List<EquipmentItem> = emptyList(),
    @SerialName("mac_vendor") val macVendor: String = "",
    val payments: List<Payment> = emptyList(),
    val events: List<AccountEvent> = emptyList(),
    val usage: Usage? = null,
) {
    /** v4 servers send router_id; older ones only site_id. */
    val routerKey: String get() = routerId.ifBlank { siteId }
    val routerLabel: String get() = routerName.ifBlank { siteName }
    val unitLabel: String get() = unit.ifBlank { flat }
    /** List headline: the customer name, or the house number when the house has no name. */
    val headline: String get() = tenant.trim().ifBlank { unitLabel }
    /** List supporting line: "Apartment · House N · CODE", leaving out whatever is empty. */
    val placeLine: String
        get() = listOfNotNull(
            apartment?.name?.trim()?.takeIf { it.isNotEmpty() },
            unitLabel.trim().takeIf { it.isNotEmpty() }?.let { "House $it" },
            code.trim().takeIf { it.isNotEmpty() },
        ).joinToString("  \u00B7  ")
    val title: String get() = listOf(unitLabel, tenant).filter { it.isNotBlank() }.joinToString(" - ").ifBlank { code }
}

@Serializable
data class ServicePackage(
    val id: String = "",
    val name: String = "",
    @SerialName("speed_mbps") val speedMbps: Int = 0,
    @SerialName("duration_min") val durationMin: Int = 0,
    @SerialName("price_kes") val priceKes: Long = 0,
    val disabled: Boolean = false,
)

@Serializable
data class Payment(
    val key: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("router_id") val routerId: String = "",
    @SerialName("router_name") val routerName: String = "",
    val method: String = "",
    val status: String = "",
    @SerialName("amount_kes") val amountKes: Long = 0,
    val phone: String = "",
    val name: String = "",
    @SerialName("bill_ref") val billRef: String = "",
    @SerialName("account_id") val accountId: String = "",
    @SerialName("account_code") val accountCode: String = "",
    val flat: String = "",
    @SerialName("package_id") val packageId: String = "",
    val note: String = "",
    @SerialName("paid_at") val paidAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
) {
    val routerKey: String get() = routerId.ifBlank { siteId }
    val routerLabel: String get() = routerName

    /** Server statuses: matched, unmatched, refunded, ignored. */
    val isUnmatched: Boolean get() = status == "unmatched"
}

@Serializable
data class PaymentPage(
    val items: List<Payment> = emptyList(),
    @SerialName("next_cursor") val nextCursor: String? = null,
    val totals: PaymentTotals = PaymentTotals(),
)

@Serializable
data class PaymentTotals(
    val count: Int = 0,
    @SerialName("revenue_kes") val revenueKes: Long = 0,
)

@Serializable
data class AccountCounts(
    val active: Int = 0,
    val expired: Int = 0,
    val suspended: Int = 0,
    val new: Int = 0,
    @SerialName("mac_conflict") val macConflict: Int = 0,
)

@Serializable
data class Revenue(
    @SerialName("today_kes") val todayKes: Long = 0,
    @SerialName("month_kes") val monthKes: Long = 0,
    @SerialName("last_month_kes") val lastMonthKes: Long = 0,
)

@Serializable
data class Dashboard(
    @SerialName("sites_total") val sitesTotal: Int = 0,
    @SerialName("sites_online") val sitesOnline: Int = 0,
    val accounts: AccountCounts = AccountCounts(),
    val revenue: Revenue = Revenue(),
    @SerialName("unmatched_payments") val unmatchedPayments: Int = 0,
    @SerialName("unregistered_devices") val unregisteredDevices: Int = 0,
    @SerialName("open_alerts") val openAlerts: Int = 0,
    @SerialName("pending_router_tasks") val pendingRouterTasks: Int = 0,
    @SerialName("generated_at") val generatedAt: String = "",
)

@Serializable
data class SiteTunnel(@SerialName("handshake_age_s") val handshakeAgeS: Long? = null)

@Serializable
data class SiteAccounts(
    val total: Int = 0,
    val active: Int = 0,
    val expired: Int = 0,
    val suspended: Int = 0,
)

@Serializable
data class Provision(
    @SerialName("last_run_at") val lastRunAt: String? = null,
    @SerialName("in_sync") val inSync: Boolean = true,
    val drift: Int = 0,
    @SerialName("pending_ops") val pendingOps: Int = 0,
    @SerialName("last_error") val lastError: String = "",
    @SerialName("foreign_conflicts") val foreignConflicts: List<String> = emptyList(),
)

@Serializable
data class Site(
    val id: String = "",
    val name: String = "",
    @SerialName("router_id") val routerId: String = "",
    @SerialName("router_name") val routerName: String = "",
    @SerialName("setup_state") val setupState: String = "",
    // Router record (API v5). The WAN password is never returned: only whether one is set.
    @SerialName("wan_interface") val wanInterface: String = "",
    @SerialName("wan_mode") val wanMode: String = "dhcp",
    @SerialName("wan_address") val wanAddress: String = "",
    @SerialName("wan_gateway") val wanGateway: String = "",
    @SerialName("wan_dns") val wanDns: String = "",
    @SerialName("pppoe_user") val pppoeUser: String = "",
    @SerialName("pppoe_pass_set") val pppoePassSet: Boolean = false,
    @SerialName("lan_ports") val lanPorts: String = "",
    @SerialName("lan_subnet") val lanSubnet: String = "",
    /** The router's address inside the WireGuard tunnel; empty until it has fetched its script. */
    @SerialName("tunnel_address") val tunnelAddress: String = "",
    /** True only when the router reported being built with remote WinBox for the current management subnet. */
    @SerialName("mgmt_winbox") val mgmtWinbox: Boolean = false,
    @SerialName("olt_interface") val oltInterface: String = "",
    @SerialName("vlan_id") val vlanId: Int = 0,
    @SerialName("customer_subnet") val customerSubnet: String = "",
    @SerialName("bench_port") val benchPort: String = "",
    /** Every customer port the server sets up (`bench_port` is only the first one, kept for older clients). */
    @SerialName("customer_ports") val customerPorts: List<String> = emptyList(),
    /** Ports the server keeps switched off (customer and unused ports only). */
    @SerialName("disabled_ports") val disabledPorts: List<String> = emptyList(),
    /** What the server did with the extra customer port; null from an older server. */
    @SerialName("customer_port") val customerPort: CustomerPortStatus? = null,
    /** Whether the server's automatic fixes of this router are paused; null from an older server. */
    @SerialName("auto_fixes") val autoFixes: AutoFixesPause? = null,
    @SerialName("wan_cap_mbps") val wanCapMbps: Int = 0,
    @SerialName("support_phone") val supportPhone: String = "",
    val online: Boolean = false,
    val cause: String = "",
    val tunnel: SiteTunnel = SiteTunnel(),
    val accounts: SiteAccounts = SiteAccounts(),
    @SerialName("open_alerts") val openAlerts: Int = 0,
    val provision: Provision? = null,
    @SerialName("uptime_30d_pct") val uptime30dPct: Double? = null,
) {
    /** The router's id: `router_id` when the server sends it, else the older `id`. */
    val key: String get() = routerId.ifBlank { id }
    val label: String get() = routerName.ifBlank { name }
}

@Serializable
data class WanStats(
    // Null when the server has no current reading for the router (it writes null rather than a stale 0).
    @SerialName("down_bps") val downBps: Long? = null,
    @SerialName("up_bps") val upBps: Long? = null,
    @SerialName("cap_mbps") val capMbps: Int = 0,
    @SerialName("peak_util_pct") val peakUtilPct: Double = 0.0,
)

@Serializable
data class QoeSeries(
    val t: List<String> = emptyList(),
    // The server writes null for a 5-minute bucket with no sample (router unreachable, collector paused).
    @SerialName("down_bps") val downBps: List<Long?> = emptyList(),
    @SerialName("up_bps") val upBps: List<Long?> = emptyList(),
    @SerialName("rtt_ms") val rttMs: List<Double?> = emptyList(),
)

@Serializable
data class QoeFlag(val kind: String = "", val text: String = "")

@Serializable
data class Qoe(
    /** Average latency of the period; null when the router has no ping data. */
    @SerialName("latency_ms") val latencyMs: Double? = null,
    @SerialName("loss_pct") val lossPct: Double = 0.0,
    val wan: WanStats = WanStats(),
    val series: QoeSeries = QoeSeries(),
    val flags: List<QoeFlag> = emptyList(),
)

@Serializable
data class Ont(
    @SerialName("account_id") val accountId: String = "",
    val code: String = "",
    val flat: String = "",
    /** v4 servers may send the house number as `unit`; [unitLabel] falls back to the legacy [flat]. */
    val unit: String = "",
    val mac: String = "",
    val ip: String = "",
    @SerialName("lease_status") val leaseStatus: String = "none",
    @SerialName("last_seen") val lastSeen: String? = null,
    @SerialName("host_name") val hostName: String = "",
    @SerialName("down_bps") val downBps: Long = 0,
    @SerialName("up_bps") val upBps: Long = 0,
    @SerialName("suspended_on_router") val suspendedOnRouter: Boolean = false,
) {
    val unitLabel: String get() = unit.ifBlank { flat }
}

@Serializable
data class Alert(
    val key: String = "",
    val rule: String = "",
    val label: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    @SerialName("router_id") val routerId: String = "",
    @SerialName("router_name") val routerName: String = "",
    val state: String = "",
    val since: String = "",
    val detail: String = "",
) {
    val routerKey: String get() = routerId.ifBlank { siteId }
    val routerLabel: String get() = routerName.ifBlank { siteName }
}

@Serializable
data class AlertMute(
    @SerialName("site_id") val siteId: String = "",
    @SerialName("router_id") val routerId: String = "",
    val until: String = "",
) {
    val routerKey: String get() = routerId.ifBlank { siteId }
}

@Serializable
data class Alerts(
    val active: List<Alert> = emptyList(),
    val history: List<Alert> = emptyList(),
    val mutes: List<AlertMute> = emptyList(),
)

@Serializable
data class DeviceSession(
    val id: String = "",
    val name: String = "",
    val model: String = "",
    @SerialName("app_version") val appVersion: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_seen_at") val lastSeenAt: String? = null,
    @SerialName("last_ip") val lastIp: String = "",
    val current: Boolean = false,
    @SerialName("revoked_at") val revokedAt: String? = null,
)

@Serializable
data class SuggestedAccount(
    val id: String = "",
    val code: String = "",
    val flat: String = "",
)

/** A device the walled-off captive page could offer to the owner as "this is probably their phone". */
@Serializable
data class RegistrationCandidate(
    val mac: String = "",
    val vendor: String = "",
    @SerialName("host_name") val hostName: String = "",
    val online: Boolean = false,
    val ip: String = "",
    val port: String = "",
    /** ISO-8601 UTC. The server sorts the candidates by how close first-seen is to the registration. */
    @SerialName("first_seen") val firstSeen: String? = null,
    @SerialName("last_seen") val lastSeen: String? = null,
    /** The DHCP host name looks like the device name the visitor gave. */
    @SerialName("name_match") val nameMatch: Boolean = false,
    /** The only device first seen within 10 minutes of the registration (the one preselected). */
    val likely: Boolean = false,
)

/**
 * Someone who filled in the self-registration form on the captive page. Nothing is set up until the owner approves it
 * with the device's MAC. [mac] is blank because the server cannot see the visitor's MAC; [guessMac] is only a hint.
 */
@Serializable
data class PendingRegistration(
    val id: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    @SerialName("apartment_id") val apartmentId: String = "",
    @SerialName("apartment_name") val apartmentName: String = "",
    val unit: String = "",
    val name: String = "",
    val phone: String = "",
    val email: String = "",
    val mac: String = "",
    @SerialName("guess_mac") val guessMac: String = "",
    @SerialName("created_at") val createdAt: String? = null,
    val candidates: List<RegistrationCandidate> = emptyList(),
    /** What the visitor says their phone or laptop is called (free text, shown next to the candidates). */
    @SerialName("device_name") val deviceName: String = "",
    /** The apartment name typed when the server could not tell the router; [unassigned] rows have no router yet. */
    val building: String = "",
    val unassigned: Boolean = false,
)

/** The kind of a New devices row (`class` of GET /unregistered). An OLT is dismiss-only: it is equipment, not a customer. */
@Serializable
data class DeviceClassInfo(
    val kind: String = KIND_UNKNOWN,
    val label: String = "",
    @SerialName("equipment_id") val equipmentId: String = "",
    val creatable: Boolean = true,
    val attachable: Boolean = true,
    /** Seen only at layer 2: it never asked for an address, so a customer needs an explicit confirmation. */
    @SerialName("never_asked") val neverAsked: Boolean = false,
    /** An ONU: the apartments its PON port serves (a preselection for Create account). */
    @SerialName("apartment_ids") val apartmentIds: List<String> = emptyList(),
) {
    val isOlt: Boolean get() = kind == KIND_OLT
    val isOnu: Boolean get() = kind == KIND_ONU

    /** An ONU's TR-069 WAN on the management network: equipment, never a customer, never attachable. */
    val isOnuMgmt: Boolean get() = kind == KIND_ONU_MGMT

    companion object {
        const val KIND_OLT = "olt"
        const val KIND_ONU = "onu"
        const val KIND_ONU_MGMT = "onu_mgmt"
        const val KIND_UNKNOWN = "unknown"
    }
}

/** A MAC that is connected to a router's network but not configured on any account. */
@Serializable
data class NewDevice(
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    @SerialName("router_id") val routerId: String = "",
    @SerialName("router_name") val routerName: String = "",
    val mac: String = "",
    val vendor: String = "",
    @SerialName("host_name") val hostName: String = "",
    val ip: String = "",
    val source: String = "",
    /** The router port the device sits on (from the bridge host table), when known. */
    val port: String = "",
    /** "On ether5, no address yet (it hasn't asked for one)" for a device seen only at layer 2; else blank. */
    @SerialName("address_note") val addressNote: String = "",
    val online: Boolean = false,
    @SerialName("first_seen") val firstSeen: String? = null,
    @SerialName("last_seen") val lastSeen: String? = null,
    val hits: Int = 0,
    @SerialName("suggested_account") val suggestedAccount: SuggestedAccount? = null,
    /** Set when the MAC belongs to a customer of another apartment: not provisioned here. */
    @SerialName("belongs_to") val belongsTo: BelongsTo? = null,
    /** Where the device sits in the equipment hierarchy: an OLT, an ONU of the register, or unknown. */
    @SerialName("class") val deviceClass: DeviceClassInfo = DeviceClassInfo(),
    // Serial-first identity of an ONU-looking device (see [SerialIdentity]): the TR-069 serial the ACS has seen for it. Blank on an
    // older server, for a device that is not an ONU, and for an ONU that has not contacted the ACS yet.
    @SerialName("primary_serial") override val primarySerial: String = "",
    @SerialName("device_id") override val deviceId: String = "",
    @SerialName("device_class") val productClass: String = "",
    /** known (serial seen), awaiting (looks like an ONU, no TR-069 Inform yet), ambiguous (several fit), or blank (not an ONU). */
    @SerialName("tr069_state") val tr069State: String = "",
    @SerialName("serial_candidates") val serialCandidates: List<String> = emptyList(),
    // The reconciler fields are not sent for a new device.
    override val identState: String = "",
    override val identClass: String = "",
    override val identClassTitle: String = "",
    override val boundBy: String = "",
    override val boundAt: String? = null,
) : SerialIdentity {
    /** The ONU's serial is known: it leads the row, the MAC is the physical / stock-take detail. */
    val hasSerial: Boolean get() = tr069State == "known" && primarySerial.isNotBlank()
    val isAwaitingTr069: Boolean get() = tr069State == "awaiting"
    val isAmbiguousSerial: Boolean get() = tr069State == "ambiguous"
    val routerKey: String get() = routerId.ifBlank { siteId }
    val routerLabel: String get() = routerName.ifBlank { siteName }
}

/** The pause of a router's automatic fixes as the router JSON carries it. */
@Serializable
data class AutoFixesPause(val paused: Boolean = false, val until: String? = null)

/** The server's apply status of the router's extra customer port (`customer_port` of a router). */
@Serializable
data class CustomerPortStatus(
    val port: String = "",
    /** off, ok, applying, error or rebuild. */
    val state: String = "off",
    /** Ready to show: "ether5: customer port ✓", "ether5: applying…" or the error in words. */
    val text: String = "",
    val message: String = "",
    @SerialName("olt_message") val oltMessage: String = "",
)

/** The line shown on the router page for the extra customer port; null when there is nothing to say. */
fun customerPortLine(st: CustomerPortStatus?): String? = st?.text?.takeIf { it.isNotBlank() }

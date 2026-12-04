package ke.co.ftw.ftnadmin.data.onu

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** One Wi-Fi network as the ONU reports it. The current password is never sent by the server. */
@Serializable
data class OnuWifi(
    val band: String = "",
    val ssid: String = "",
    val enabled: Boolean = true,
)

/** The saved Wi-Fi choice, without its password. */
@Serializable
data class OnuDesired(
    val set: Boolean = false,
    val same: Boolean = true,
    val ssid: String = "",
    val ssid5: String = "",
    @SerialName("has_password") val hasPassword: Boolean = false,
    @SerialName("changed_on_device") val changedOnDevice: Boolean = false,
)

/**
 * A request to the ONU. [status] is queued, sending, accepted, confirmed, failed, expired or done.
 * Accepted only means the box said yes: the owner confirms a Wi-Fi change with "It works" ([canConfirm]).
 */
@Serializable
data class OnuTask(
    val id: String = "",
    val kind: String = "",
    val status: String = "queued",
    @SerialName("status_text") val statusText: String = "Queued",
    val fault: String = "",
    @SerialName("after_reboot") val afterReboot: Boolean = false,
    @SerialName("can_confirm") val canConfirm: Boolean = false,
    @SerialName("can_cancel") val canCancel: Boolean = false,
) {
    val isQueued: Boolean get() = status == "queued" || status == "sending"
    val isFailed: Boolean get() = status == "failed"
    val isAccepted: Boolean get() = status == "accepted"
    val isConfirmed: Boolean get() = status == "confirmed"
    val isExpired: Boolean get() = status == "expired"
}

/** Why a check-in was held back: it came from a place the ONU is not bound to. It waits for Approve or Block. */
@Serializable
data class OnuQuarantine(
    val reason: String = "",
    val count: Int = 0,
    val ip: String = "",
    val mac: String = "",
    @SerialName("site_name") val siteName: String = "",
)

/**
 * A registered ONU whose management MAC is not near the registered WAN MAC yet: nothing is sent to it. An owner can
 * trust it ([canTrust]: the router has said which MAC holds its address).
 */
@Serializable
data class OnuMacWait(
    val text: String = "",
    @SerialName("lease_mac") val leaseMac: String = "",
    @SerialName("registered_mac") val registeredMac: String = "",
    val reason: String = "",
    @SerialName("can_trust") val canTrust: Boolean = false,
)

/** An inventory item an unknown check-in may be, with the reasons why (strength 3 = MAC in the serial, 2 = management MAC near, 1 = model). */
@Serializable
data class UnknownOnuSuggestion(
    @SerialName("equipment_id") val equipmentId: String = "",
    val label: String = "",
    val serial: String = "",
    @SerialName("gpon_serial") val gponSerial: String = "",
    val mac: String = "",
    val why: List<String> = emptyList(),
    val strength: Int = 0,
)

/** A serial that tried to check in and is not in the ONU inventory (GET /onus/unknown). */
@Serializable
data class UnknownOnu(
    val serial: String = "",
    val manufacturer: String = "",
    val model: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    val ip: String = "",
    @SerialName("last_seen") val lastSeen: String? = null,
    val count: Int = 0,
    @SerialName("lease_mac") val leaseMac: String = "",
    /** Never linked automatically: an owner chooses ([OnuRepository.linkUnknown]). */
    val suggestions: List<UnknownOnuSuggestion> = emptyList(),
)

@Serializable
data class Onu(
    val id: String = "",
    val serial: String = "",
    val manufacturer: String = "",
    val model: String = "",
    @SerialName("data_model") val dataModel: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("site_name") val siteName: String = "",
    @SerialName("mgmt_ip") val mgmtIp: String = "",
    val macs: List<String> = emptyList(),
    val online: Boolean = false,
    @SerialName("last_inform") val lastInform: String? = null,
    @SerialName("account_id") val accountId: String = "",
    @SerialName("account_code") val accountCode: String = "",
    val unit: String = "",
    val link: String = "",
    val wifi: List<OnuWifi> = emptyList(),
    /** The bands of the radios the ONU reported ("2.4", "5"). */
    val bands: List<String> = emptyList(),
    /** False for a 2.4 GHz-only box: one Wi-Fi name and password, no 5 GHz options. An older server omits it: both bands. */
    @SerialName("has_5ghz") val has5ghz: Boolean = true,
    val desired: OnuDesired = OnuDesired(),
    @SerialName("last_task") val lastTask: OnuTask? = null,
    @SerialName("in_inventory") val inInventory: Boolean = false,
    @SerialName("inventory_status") val inventoryStatus: String = "",
    val warnings: List<String> = emptyList(),
    @SerialName("use_macs") val useMacs: List<String> = emptyList(),
    /** Set while a check-in from an unexpected place waits for the owner (Approve or Block). */
    val quarantine: OnuQuarantine? = null,
    /** The box refused its own ACS login and uses the shared one: a weaker identity, not an error. */
    @SerialName("shared_login_only") val sharedLoginOnly: Boolean = false,
    /** The box left a house: a factory reset is queued and it never gets a house's Wi-Fi. */
    val returned: Boolean = false,
    val blocked: Boolean = false,
    /** Set while the ONU waits for its management MAC to match the registered ONU. */
    @SerialName("mac_wait") val macWait: OnuMacWait? = null,
    // Serial-first identity (see [SerialIdentity]); `serial` is already the TR-069 serial of the box.
    @SerialName("primary_serial") override val primarySerial: String = "",
    @SerialName("device_id") override val deviceId: String = "",
    @SerialName("ident_state") override val identState: String = "",
    @SerialName("ident_class") override val identClass: String = "",
    @SerialName("ident_class_title") override val identClassTitle: String = "",
    @SerialName("bound_by") override val boundBy: String = "",
    @SerialName("bound_at") override val boundAt: String? = null,
) : SerialIdentity {
    /** What the ONU is called first: its serial. */
    val primary: String get() = primarySerial.ifBlank { serial }
    val isQuarantined: Boolean get() = quarantine != null
    val isWaitingForMac: Boolean get() = macWait != null
    val title: String get() = listOf(manufacturer, model).filter { it.isNotBlank() }.joinToString(" ").ifBlank { "ONU" }
    val isLinked: Boolean get() = accountId.isNotBlank()
}

/** The password of one Wi-Fi network of a house. [source] is onu (the ONU returned it), saved (the one this server set) or none. */
@Serializable
data class WifiKey(
    val band: String = "",
    val ssid: String = "",
    val password: String = "",
    val source: String = "",
    val differs: Boolean = false,
)

/** POST /accounts/{id}/wifi/password: the current Wi-Fi password of the house (the customer's Wi-Fi key only). */
@Serializable
data class WifiReveal(
    val networks: List<WifiKey> = emptyList(),
    @SerialName("asked_onu") val askedOnu: Boolean = false,
    val note: String = "",
)

/** GET /accounts/{id}/onu: [onu] is null when no ONU is linked to the house. */
@Serializable
data class AccountOnu(
    val onu: Onu? = null,
    val task: OnuTask? = null,
)

/** The answer to a Wi-Fi change, reboot or refresh. */
@Serializable
data class OnuTaskReply(val task: OnuTask? = null)

/** An ONU (kind ont) of the equipment register: known by its serial; the WAN MAC is a physical / stock-take detail. */
@Serializable
data class RegisterItem(
    val id: String = "",
    val kind: String = "",
    val serial: String = "",
    @SerialName("gpon_serial") val gponSerial: String = "",
    @SerialName("tr069_serial") val tr069Serial: String = "",
    val mac: String = "",
    val model: String = "",
    val status: String = "",
    @SerialName("account_id") val accountId: String = "",
    @SerialName("site_id") val siteId: String = "",
    @SerialName("olt_id") val oltId: String = "",
    @SerialName("olt_name") val oltName: String = "",
    @SerialName("pon_port") val ponPort: Int = 0,
    val warnings: List<String> = emptyList(),
    // Serial-first identity (see [SerialIdentity]); `serial` here is the label serial, `mac` the physical / stock-take MAC.
    @SerialName("primary_serial") override val primarySerial: String = "",
    @SerialName("device_id") override val deviceId: String = "",
    @SerialName("ident_state") override val identState: String = "",
    @SerialName("ident_class") override val identClass: String = "",
    @SerialName("ident_class_title") override val identClassTitle: String = "",
    @SerialName("bound_by") override val boundBy: String = "",
    @SerialName("bound_at") override val boundAt: String? = null,
) : SerialIdentity {
    /** What the ONU is called first: its TR-069 serial, else its GPON serial, else the label serial. */
    val primary: String get() = primarySerial.ifBlank { tr069Serial.ifBlank { gponSerial.ifBlank { serial } } }
}

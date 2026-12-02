package ke.co.ftw.ftnadmin.data.routers

import ke.co.ftw.ftnadmin.core.network.ApiClient
import ke.co.ftw.ftnadmin.data.putIfNotBlank
import ke.co.ftw.ftnadmin.domain.Site
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * Live router data (API v4). Nothing is cached here: each screen polls and the server caches for 5 s.
 * Paths are the `/routers` aliases; the server also serves them under `/sites`.
 */
class RouterLiveRepository(private val api: ApiClient) {
    suspend fun live(routerId: String): RouterLive = api.get("routers", routerId, "live")

    suspend fun interfaces(routerId: String): List<NetInterface> =
        api.get<InterfacesResponse>("routers", routerId, "interfaces").items

    /** Every physical port with its role; the server reads the router once per refresh (cached 4 s). */
    suspend fun ports(routerId: String): PortsResponse = api.get("routers", routerId, "ports")

    /**
     * Enable/disable and change the role of one port (operator; owner for the admin LAN and the OLT uplink).
     * [confirmName] is the typed router name the server asks for before risky changes.
     */
    suspend fun changePort(routerId: String, port: String, role: String? = null, disabled: Boolean? = null, confirmName: String? = null): PortChangeResponse =
        api.patch(
            "routers", routerId, "ports", port,
            body = buildJsonObject {
                role?.let { put("role", it) }
                disabled?.let { put("disabled", it) }
                if (!confirmName.isNullOrBlank()) put("confirm_name", confirmName)
            },
        )

    /** [kind] is `all`, `flats` or `unregistered`; [online] filters to connected devices. */
    suspend fun clients(routerId: String, query: String? = null, kind: String? = null, online: Boolean? = null): ClientsResponse =
        api.get(
            "routers", routerId, "clients",
            query = mapOf("q" to query?.trim(), "kind" to kind, "online" to online?.toString()),
        )

    /**
     * Share of routers up over time (`today`, `7d` or `30d`); [routerId] scopes it to one router. Servers before the
     * availability API answer 404.
     */
    suspend fun availability(period: String, routerId: String? = null): Availability =
        api.get("availability", query = mapOf("period" to period, "site" to routerId))

    /**
     * The fleet's (or with [routerId] one router's) WAN throughput and latency per bucket for [period] ("today", "7d" or
     * "30d"), aggregated on the server. A server from before docs/api/v11-network.md answers 404 (see isMissingEndpoint).
     */
    suspend fun networkSeries(period: String, routerId: String? = null): NetworkSeries =
        api.get("network", "series", query = mapOf("period" to period, "site" to routerId))

    /** One router's availability over time. */
    suspend fun routerAvailability(routerId: String, period: String): Availability =
        api.get("routers", routerId, "availability", query = mapOf("period" to period))

    /** Fleet totals. Pass a router id to scope them to one router. */
    suspend fun overview(routerId: String? = null): Overview = api.get("overview", query = mapOf("router" to routerId))

    /** Owner only. The response carries the one-time join line. Blank fields take the server's defaults. */
    suspend fun createRouter(r: RouterInput): CreatedRouter = api.post("routers", body = routerBody(r, patch = false))

    /**
     * Owner only. Only the fields present change. With [base] (what the form was loaded with) the PATCH carries just
     * the fields the person changed, plus the `base_*` layout the form was shown: a Ports-tab change made while the
     * form was open is then neither undone by an unrelated save nor overwritten by a stale port edit (the server
     * answers 409 for that). Without [base] every field is sent, so a blank clears it. The write-only password is
     * sent only when typed (or cleared with `pppoe_pass_clear`).
     */
    suspend fun updateRouter(id: String, r: RouterInput, base: RouterInput? = null): Site =
        api.patch("routers", id, body = routerBody(r, patch = true, base = base))

    private fun routerBody(r: RouterInput, patch: Boolean, base: RouterInput? = null) = buildJsonObject {
        fun str(key: String, v: String, was: String?) {
            when {
                !patch -> putIfNotBlank(key, v.trim())
                base == null || v.trim() != was?.trim() -> put(key, v.trim())
            }
        }
        put("name", r.name.trim())
        str("wan_interface", r.wanInterface, base?.wanInterface)
        put("wan_mode", r.wanMode)
        str("wan_address", r.wanAddress, base?.wanAddress)
        str("wan_gateway", r.wanGateway, base?.wanGateway)
        str("wan_dns", r.wanDns, base?.wanDns)
        str("pppoe_user", r.pppoeUser, base?.pppoeUser)
        if (r.pppoePass.isNotEmpty()) put("pppoe_pass", r.pppoePass)
        if (r.pppoePassClear) put("pppoe_pass_clear", true)
        str("lan_ports", r.lanPorts, base?.lanPorts)
        str("lan_subnet", r.lanSubnet, base?.lanSubnet)
        str("olt_interface", r.oltInterface, base?.oltInterface)
        if (base == null || r.vlanId != base.vlanId) r.vlanId?.let { put("vlan_id", it) }
        str("customer_subnet", r.customerSubnet, base?.customerSubnet)
        if ((patch && (base == null || r.customerPorts != base.customerPorts)) || (!patch && r.customerPorts.isNotEmpty())) {
            put("customer_ports", JsonArray(r.customerPorts.map { JsonPrimitive(it) }))
        }
        if (base == null || r.wanCapMbps != base.wanCapMbps) r.wanCapMbps?.let { put("wan_cap_mbps", it) }
        str("support_phone", r.supportPhone, base?.supportPhone)
        if (r.confirm) put("confirm", true)
        if (r.confirmName.isNotBlank()) put("confirm_name", r.confirmName.trim())
        if (patch && base != null) {
            // the layout the form was shown: the server refuses a port edit when it has moved on since
            put("base_lan_ports", base.lanPorts.trim())
            put("base_customer_ports", JsonArray(base.customerPorts.map { JsonPrimitive(it) }))
            put("base_olt_interface", base.oltInterface.trim())
            put("base_vlan_id", base.vlanId ?: 0)
        }
    }
}

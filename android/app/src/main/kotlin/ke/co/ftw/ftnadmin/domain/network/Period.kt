package ke.co.ftw.ftnadmin.domain.network

/**
 * The three chart periods of the router page and Home, with the server's wire values. QoE (`GET /sites/{id}/qoe`) calls
 * today "24h" (the day so far since midnight EAT); availability and the network series call it "today". The chip labels
 * are UI (`labelRes` in ui/common/Labels.kt).
 */
enum class Period(val qoeWire: String, val availabilityWire: String) {
    Today("24h", "today"),
    Week("7d", "7d"),
    Month("30d", "30d"),
}

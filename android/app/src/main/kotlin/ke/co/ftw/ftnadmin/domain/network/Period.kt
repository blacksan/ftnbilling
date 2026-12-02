package ke.co.ftw.ftnadmin.domain.network

import androidx.annotation.StringRes
import ke.co.ftw.ftnadmin.R

/**
 * The three chart periods of the router page and Home, with the server's wire values. QoE (`GET /sites/{id}/qoe`) calls
 * today "24h" (the day so far since midnight EAT); availability and the network series call it "today".
 */
enum class Period(val qoeWire: String, val availabilityWire: String, @StringRes val label: Int) {
    Today("24h", "today", R.string.period_today),
    Week("7d", "7d", R.string.period_7d),
    Month("30d", "30d", R.string.period_30d),
}

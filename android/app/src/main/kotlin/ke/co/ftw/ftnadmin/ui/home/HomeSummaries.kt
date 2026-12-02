package ke.co.ftw.ftnadmin.ui.home

import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.core.util.formatMbps
import java.util.Locale

/** Collapsed Revenue header: "KES 4,500 today"; empty before the numbers load. */
fun revenueSummary(todayKes: Long?): String = todayKes?.let { "${formatKes(it)} today" }.orEmpty()

/** Collapsed Network performance header: "105 Mbps · 18 ms", with whichever part is known. */
fun networkSummary(downBps: Long?, latencyMs: Double?): String = listOfNotNull(
    downBps?.let { "${formatMbps(bpsToMbps(it))} Mbps" },
    latencyMs?.let { "${String.format(Locale.US, "%.0f", it)} ms" },
).joinToString(" · ")

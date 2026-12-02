package ke.co.ftw.ftnadmin.core.util

import java.util.Locale

/** Bits per second (what the server sends) to megabits per second (decimal, as RouterOS and ISPs count). */
fun bpsToMbps(bps: Long): Double = bps / 1_000_000.0

/** A speed in Mbps for labels: one decimal below 10 Mbps, whole numbers from 10. */
fun formatMbps(mbps: Double): String =
    if (mbps < 10) String.format(Locale.US, "%.1f", mbps) else String.format(Locale.US, "%.0f", mbps)

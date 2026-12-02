package ke.co.ftw.ftnadmin.ui.designsystem.chart

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.log10
import kotlin.math.pow
import kotlin.math.roundToInt

/** Pure helpers for the throughput charts' axes (JVM-tested in ChartAxesTest). */

/** Bits per second (what the server sends) to megabits per second (decimal, as RouterOS and ISPs count). */
fun bpsToMbps(bps: Long): Double = bps / 1_000_000.0

/** A speed in Mbps for labels: one decimal below 10 Mbps, whole numbers from 10. */
fun formatMbps(mbps: Double): String =
    if (mbps < 10) String.format(Locale.US, "%.1f", mbps) else String.format(Locale.US, "%.0f", mbps)

/** An axis tick: whole numbers without a decimal ("0", "5", "20"), otherwise [formatMbps] ("2.5"). */
fun formatTick(mbps: Double): String =
    if (mbps == floor(mbps)) String.format(Locale.US, "%.0f", mbps) else formatMbps(mbps)

/** Smallest "nice" step (1, 2, 2.5 or 5 times a power of ten) that is at least [raw]. */
fun niceStep(raw: Double): Double {
    if (raw <= 0.0 || raw.isNaN()) return 1.0
    val p = 10.0.pow(floor(log10(raw)))
    val f = raw / p
    val nice = when {
        f <= 1.0 -> 1.0
        f <= 2.0 -> 2.0
        f <= 2.5 -> 2.5
        f <= 5.0 -> 5.0
        else -> 10.0
    }
    return nice * p
}

/** Y axis from 0 to a rounded-up nice maximum, with 2 to 4 gridlines above zero. */
data class SpeedAxis(val max: Double, val step: Double) {
    val ticks: List<Double> get() = (0..(max / step).roundToInt()).map { it * step }
}

/** Axis for data whose largest value is [maxMbps]; an idle or empty series still gets a 0-1 Mbps axis. */
fun speedAxis(maxMbps: Double): SpeedAxis {
    val m = if (maxMbps.isNaN() || maxMbps <= 0.0) 1.0 else maxMbps
    val step = niceStep(m / 3.0)
    // A tiny epsilon keeps 3.0000000001 from adding an empty step on top.
    val top = ceil(m / step - 1e-9).coerceAtLeast(1.0) * step
    return SpeedAxis(top, step)
}

/** A label under the X axis at sample [index]. */
data class TimeTick(val index: Int, val label: String)

/** The sample indices that get a label: start, middle and end. */
fun tickIndices(n: Int): List<Int> = when {
    n < 2 -> emptyList()
    n == 2 -> listOf(0, 1)
    else -> listOf(0, (n - 1) / 2, n - 1)
}

/** Timestamps of [n] samples [stepS] apart, the last one at [end]. */
fun sampleTimes(n: Int, end: Instant, stepS: Int): List<Instant> =
    (0 until n).map { end.minusSeconds((n - 1 - it).toLong() * stepS) }

/**
 * The server's clock: its 5-minute, hourly and daily buckets start on EAT boundaries (midnight EAT for "today"), so charts
 * of server buckets label their axis in this zone whatever the phone's zone. Live "now" series keep the device zone.
 */
val SERVER_ZONE: ZoneId = ZoneId.of("Africa/Nairobi")

/** Owner's rule: always the 24-hour clock ("10:00", "23:59"), whatever the device's 12/24-hour setting; no AM/PM. */
const val CLOCK_PATTERN = "HH:mm"

/**
 * Clock-time labels for samples with real timestamps, in [zone]: 24-hour [pattern] ([CLOCK_PATTERN] by default; longer
 * windows use [timePatternFor]). English names for weekdays and months, so labels do not change with the phone language.
 */
fun clockTicks(times: List<Instant>, zone: ZoneId, pattern: String = CLOCK_PATTERN): List<TimeTick> {
    val idx = tickIndices(times.size)
    if (idx.isEmpty()) return emptyList()
    val fmt = DateTimeFormatter.ofPattern(pattern, Locale.ENGLISH).withZone(zone)
    return idx.map { TimeTick(it, fmt.format(times[it])) }
}

/** X-label pattern for a series with [bucketS]-second buckets: HH:mm for today, weekday + HH:mm for 7 days, date for 30. */
fun timePatternFor(bucketS: Long): String = when {
    bucketS >= 86_400 -> "d MMM"
    bucketS >= 3_600 -> "EEE HH:mm"
    else -> CLOCK_PATTERN
}

/** "now", "-10m", "-6h", "-3d": how long before the last sample. */
fun relativeLabel(secondsAgo: Long): String = when {
    secondsAgo <= 0 -> "now"
    secondsAgo < 120 * 60 -> "-${(secondsAgo + 30) / 60}m"
    secondsAgo < 48 * 3600 -> "-${(secondsAgo + 1800) / 3600}h"
    else -> "-${(secondsAgo + 43_200) / 86_400}d"
}

/** Relative labels for samples [stepS] apart without absolute timestamps; without a step only the end ("now") is labelled. */
fun relativeTicks(n: Int, stepS: Int?): List<TimeTick> {
    val idx = tickIndices(n)
    if (idx.isEmpty()) return emptyList()
    if (stepS == null || stepS <= 0) return listOf(TimeTick(n - 1, "now"))
    return idx.map { TimeTick(it, relativeLabel((n - 1 - it).toLong() * stepS)) }
}

/** Ticks for a series: clock times when every timestamp parses, otherwise relative labels. */
fun seriesTicks(n: Int, times: List<Instant?>, stepS: Int?, zone: ZoneId, pattern: String = CLOCK_PATTERN): List<TimeTick> {
    val parsed = times.filterNotNull()
    return if (n >= 2 && parsed.size == n) clockTicks(parsed, zone, pattern) else relativeTicks(n, stepS)
}

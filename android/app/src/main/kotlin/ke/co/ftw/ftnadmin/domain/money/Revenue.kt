package ke.co.ftw.ftnadmin.domain.money

import ke.co.ftw.ftnadmin.core.util.parseInstant
import ke.co.ftw.ftnadmin.domain.Payment
import java.time.DayOfWeek
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import java.time.temporal.ChronoUnit

/**
 * Pure revenue helpers for the Home Money cards (JVM-tested in RevenueTest). Everything is computed from what
 * `GET /payments` returns; the rules follow the server's (internal/billing/revenue.go and reports.go) so the bars add up
 * to the same totals the server shows.
 */

/** The server's day and month boundaries (billing.EAT): revenue days and months are Nairobi calendar days. */
val EAT: ZoneId = ZoneId.of("Africa/Nairobi")

/** The server's revenue rule (billing.CountsAsRevenue): matched money that is not a voucher or an admin grant. */
fun Payment.countsAsRevenue(): Boolean = status == "matched" && method != "voucher" && method != "admin"

/**
 * How far past now a payment may be dated and still count (the server's billing.FutureSlack): a callback with a wrong
 * clock or a mistyped manual payment is left out until its time comes, as the server's CountsAsRevenueAt does.
 */
val FUTURE_SLACK: Duration = Duration.ofHours(1)

/** Every M-Pesa channel (mpesa-stk, mpesa-c2b, mpesa-manual) is one method, as the server's "mpesa" filter groups them. */
fun methodGroup(method: String): String {
    val m = method.trim().lowercase()
    return if (m == "mpesa" || m.startsWith("mpesa-")) "mpesa" else m
}

/** The Nairobi day the payment was made, or null when the server sent no time. */
fun Payment.paidDay(zone: ZoneId = EAT): LocalDate? = parseInstant(paidAt)?.atZone(zone)?.toLocalDate()

/** One slice of a total: [key] is a package id (blank = no plan), a method group, or [OTHER_KEY]. */
data class Share(val key: String, val kes: Long, val pct: Double)

/** Key of the slice that holds everything past the top ones ("Other plans"). */
const val OTHER_KEY = "_other"

/** [totals] as slices, largest first; past [top] slices the rest are summed into one [OTHER_KEY] slice. Zero totals are left out. */
fun shares(totals: Map<String, Long>, top: Int = Int.MAX_VALUE): List<Share> {
    val sum = totals.values.sum()
    if (sum <= 0L) return emptyList()
    val sorted = totals.entries.filter { it.value > 0L }.sortedWith(compareByDescending<Map.Entry<String, Long>> { it.value }.thenBy { it.key })
    val head = sorted.take(top).map { Share(it.key, it.value, it.value * 100.0 / sum) }
    val rest = sorted.drop(top).sumOf { it.value }
    return if (rest > 0L) head + Share(OTHER_KEY, rest, rest * 100.0 / sum) else head
}

/** Mean of the last [window] values at each point (fewer at the start, where there are fewer). */
fun trailingAverage(values: List<Long>, window: Int = 7): List<Double> = values.indices.map { i ->
    val from = maxOf(0, i - window + 1)
    values.subList(from, i + 1).average()
}

/** What the 30-day cards show, from the payments of the last [PaymentDigest.days] days. */
data class PaymentDigest(
    /** The days, oldest first, today last. */
    val days: List<LocalDate>,
    /** Revenue per day, aligned with [days]. */
    val dailyKes: List<Long>,
    /** Seven-day trailing average of [dailyKes]. */
    val average7: List<Double>,
    val totalKes: Long,
    /** Revenue by package id (blank = no plan), the top three plus "other". */
    val byPlan: List<Share>,
    /** Revenue by method group ([methodGroup]). */
    val byMethod: List<Share>,
    /** Today's payments (every status), newest first. */
    val today: List<Payment>,
    /** Revenue today. */
    val todayKes: Long,
)

/**
 * Builds the [PaymentDigest] of the [days] days ending [today] (Nairobi days) from [payments]. Payments outside the window
 * or without a time are left out; a payment listed twice (pages that shifted while being read) counts once. Only
 * [countsAsRevenue] payments add to the money figures; today's list shows every payment. With [now], a payment dated more
 * than [FUTURE_SLACK] after it is left out entirely, as the server leaves it out of revenue.
 */
fun digest(
    payments: List<Payment>,
    today: LocalDate,
    days: Int = 30,
    zone: ZoneId = EAT,
    topPlans: Int = 3,
    now: Instant? = null,
): PaymentDigest {
    val latest = now?.plus(FUTURE_SLACK)
    val first = today.minusDays((days - 1).toLong())
    val daily = LongArray(days)
    val plan = LinkedHashMap<String, Long>()
    val method = LinkedHashMap<String, Long>()
    val todays = ArrayList<Pair<Instant, Payment>>()
    val seen = HashSet<String>()
    for (p in payments) {
        if (p.key.isNotBlank() && !seen.add(p.key)) continue
        val at = parseInstant(p.paidAt) ?: continue
        if (latest != null && at.isAfter(latest)) continue
        val d = at.atZone(zone).toLocalDate()
        if (d.isBefore(first) || d.isAfter(today)) continue
        if (d == today) todays += at to p
        if (!p.countsAsRevenue()) continue
        daily[ChronoUnit.DAYS.between(first, d).toInt()] += p.amountKes
        plan[p.packageId] = (plan[p.packageId] ?: 0L) + p.amountKes
        val m = methodGroup(p.method)
        method[m] = (method[m] ?: 0L) + p.amountKes
    }
    val list = daily.toList()
    return PaymentDigest(
        days = (0 until days).map { first.plusDays(it.toLong()) },
        dailyKes = list,
        average7 = trailingAverage(list),
        totalKes = list.sum(),
        byPlan = shares(plan, topPlans),
        byMethod = shares(method),
        today = todays.sortedByDescending { it.first }.map { it.second },
        todayKes = daily[days - 1],
    )
}

/** One calendar month of the revenue chart: [from] its first day, [to] its last day or today for the current month. */
data class MonthSpan(val month: YearMonth, val from: LocalDate, val to: LocalDate)

/** The [n] calendar months ending with the one that holds [today], oldest first. */
fun lastMonths(today: LocalDate, n: Int = 12): List<MonthSpan> {
    val now = YearMonth.from(today)
    return (n - 1 downTo 0).map { back ->
        val m = now.minusMonths(back.toLong())
        MonthSpan(m, m.atDay(1), if (back == 0) today else m.atEndOfMonth())
    }
}

/** A month's revenue (the server's payment totals for that month). */
data class MonthRevenue(val month: YearMonth, val kes: Long)

/**
 * New accounts per week for [weeks] weeks, oldest first, as the server's MoneySeries counts them: weeks start on Monday
 * (Nairobi days) and the last one is the week that holds [today] (so far). [created] are the accounts' creation times;
 * null (unknown) and times outside the window are left out.
 */
fun newPerWeek(created: List<Instant?>, today: LocalDate, weeks: Int = 12, zone: ZoneId = EAT): List<Int> {
    val out = IntArray(weeks)
    val thisWeek = today.minusDays((today.dayOfWeek.value - DayOfWeek.MONDAY.value).toLong())
    val first = thisWeek.minusWeeks((weeks - 1).toLong())
    for (t in created) {
        val d = t?.atZone(zone)?.toLocalDate() ?: continue
        if (d.isBefore(first) || d.isAfter(today)) continue
        out[(ChronoUnit.DAYS.between(first, d) / 7).toInt()]++
    }
    return out.toList()
}

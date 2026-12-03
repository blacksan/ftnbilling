package ke.co.ftw.ftnadmin.domain.money

import ke.co.ftw.ftnadmin.domain.Payment
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** The Money cards' arithmetic: the server's revenue rule, Nairobi days, shares, the 7-day average, months and weeks. */
class RevenueTest {
    private val today = LocalDate.of(2026, 12, 3)

    private fun pay(key: String, kes: Long, at: String?, status: String = "matched", method: String = "mpesa-stk", pkg: String = "") =
        Payment(key = key, amountKes = kes, paidAt = at, status = status, method = method, packageId = pkg)

    @Test fun revenueFollowsTheServerRule() {
        assertTrue(pay("a", 1, null).countsAsRevenue())
        assertFalse(pay("a", 1, null, status = "unmatched").countsAsRevenue())
        assertFalse(pay("a", 1, null, status = "refunded").countsAsRevenue())
        assertFalse(pay("a", 1, null, method = "voucher").countsAsRevenue())
        assertFalse(pay("a", 1, null, method = "admin").countsAsRevenue())
    }

    @Test fun everyMpesaChannelIsOneMethod() {
        assertEquals("mpesa", methodGroup("mpesa-stk"))
        assertEquals("mpesa", methodGroup("MPESA-C2B"))
        assertEquals("mpesa", methodGroup("mpesa"))
        assertEquals("cash", methodGroup("cash"))
    }

    @Test fun daysAreNairobiDays() {
        // 22:30 UTC on 2 December is 01:30 on 3 December in Nairobi: today, not yesterday.
        val d = digest(listOf(pay("a", 500, "2026-12-02T22:30:00Z"), pay("b", 300, "2026-12-02T20:30:00Z")), today)
        assertEquals(500L, d.dailyKes.last())
        assertEquals(300L, d.dailyKes[28])
        assertEquals(listOf("a"), d.today.map { it.key })
        assertEquals(today.minusDays(29), d.days.first())
        assertEquals(today, d.days.last())
    }

    @Test fun paymentsOutsideTheWindowOrWithoutATimeAreLeftOut() {
        val d = digest(
            listOf(
                pay("old", 900, "2026-11-03T12:00:00Z"),
                pay("future", 900, "2026-12-04T12:00:00Z"),
                pay("none", 900, null),
                pay("first", 100, "2026-11-04T12:00:00Z"),
            ),
            today,
        )
        assertEquals(100L, d.totalKes)
        assertEquals(100L, d.dailyKes.first())
    }

    @Test fun sharesKeepTheTopThreeAndSumTheRest() {
        val s = shares(mapOf("a" to 500L, "b" to 300L, "c" to 100L, "d" to 60L, "e" to 40L, "z" to 0L), top = 3)
        assertEquals(listOf("a", "b", "c", OTHER_KEY), s.map { it.key })
        assertEquals(100L, s.last().kes)
        assertEquals(50.0, s.first().pct, 1e-9)
        assertEquals(100.0, s.sumOf { it.pct }, 1e-9)
        assertTrue(shares(mapOf("a" to 0L)).isEmpty())
    }

    @Test fun theAverageIsTrailingSevenDays() {
        val avg = trailingAverage(listOf(7L, 0L, 0L, 0L, 0L, 0L, 0L, 14L))
        assertEquals(7.0, avg[0], 1e-9)
        assertEquals(3.5, avg[1], 1e-9)
        assertEquals(1.0, avg[6], 1e-9)
        // The window moved past the first 7: 0 x 6 + 14.
        assertEquals(2.0, avg[7], 1e-9)
    }

    @Test fun lastMonthsEndWithThisMonthSoFar() {
        val m = lastMonths(today)
        assertEquals(12, m.size)
        assertEquals(YearMonth.of(2026, 1), m.first().month)
        assertEquals(LocalDate.of(2026, 1, 31), m.first().to)
        assertEquals(LocalDate.of(2026, 12, 1), m.last().from)
        assertEquals(today, m.last().to)
        assertEquals(LocalDate.of(2025, 12, 1), lastMonths(LocalDate.of(2026, 11, 15)).first().from)
    }

    @Test fun newPerWeekUsesMondayWeeksAsTheServerDoes() {
        // today is Thursday 3 December 2026: this week began on Monday 30 November.
        val w = newPerWeek(
            listOf(
                Instant.parse("2026-12-03T05:00:00Z"), // today
                Instant.parse("2026-11-29T22:30:00Z"), // 01:30 on Monday 30 November in Nairobi: this week
                Instant.parse("2026-11-29T20:30:00Z"), // 23:30 on Sunday 29 November: the week before
                Instant.parse("2026-11-23T05:00:00Z"), // Monday 23 November: the week before
                Instant.parse("2026-09-06T05:00:00Z"), // before the first of the 12 weeks (Monday 14 September)
                null,
            ),
            today,
        )
        assertEquals(12, w.size)
        assertEquals(2, w[11])
        assertEquals(2, w[10])
        assertEquals(4, w.sum())
        assertEquals(1, newPerWeek(listOf(Instant.parse("2026-09-14T05:00:00Z")), today).first())
    }

    @Test fun paymentsDatedPastTheServerSlackAreLeftOut() {
        // 21:00 in Nairobi; one payment 30 minutes ahead counts, one 2 hours ahead (still today) does not.
        val now = Instant.parse("2026-12-03T18:00:00Z")
        val d = digest(
            listOf(pay("soon", 400, "2026-12-03T18:30:00Z"), pay("ahead", 900, "2026-12-03T20:00:00Z")),
            today,
            now = now,
        )
        assertEquals(400L, d.todayKes)
        assertEquals(listOf("soon"), d.today.map { it.key })
    }
}

package ke.co.ftw.ftnadmin.ui.designsystem.chart

import ke.co.ftw.ftnadmin.ui.designsystem.chart.TimeTick
import ke.co.ftw.ftnadmin.ui.designsystem.chart.bpsToMbps
import ke.co.ftw.ftnadmin.ui.designsystem.chart.clockTicks
import ke.co.ftw.ftnadmin.ui.designsystem.chart.formatMbps
import ke.co.ftw.ftnadmin.ui.designsystem.chart.formatTick
import ke.co.ftw.ftnadmin.ui.designsystem.chart.niceStep
import ke.co.ftw.ftnadmin.ui.designsystem.chart.relativeLabel
import ke.co.ftw.ftnadmin.ui.designsystem.chart.relativeTicks
import ke.co.ftw.ftnadmin.ui.designsystem.chart.sampleTimes
import ke.co.ftw.ftnadmin.ui.designsystem.chart.seriesTicks
import ke.co.ftw.ftnadmin.ui.designsystem.chart.speedAxis
import ke.co.ftw.ftnadmin.ui.designsystem.chart.tickIndices
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Axis helpers of the throughput charts: unit conversion, nice Y scale, tick labels. */
class ChartAxesTest {
    private val nairobi = ZoneId.of("Africa/Nairobi")

    @Test fun bitsPerSecondBecomeDecimalMegabits() {
        assertEquals(84.2, bpsToMbps(84_200_000), 1e-9)
        assertEquals(0.5, bpsToMbps(500_000), 1e-9)
        assertEquals(0.0, bpsToMbps(0), 1e-9)
    }

    @Test fun oneDecimalOnlyBelowTenMbps() {
        assertEquals("9.9", formatMbps(9.94))
        assertEquals("0.5", formatMbps(0.5))
        assertEquals("10", formatMbps(10.0))
        assertEquals("84", formatMbps(84.2))
        assertEquals("0", formatTick(0.0))
        assertEquals("2.5", formatTick(2.5))
        assertEquals("20", formatTick(20.0))
    }

    @Test fun niceStepsAreOneTwoTwoAndAHalfOrFiveTimesAPowerOfTen() {
        assertEquals(1.0, niceStep(0.7), 1e-9)
        assertEquals(2.0, niceStep(1.4), 1e-9)
        assertEquals(2.5, niceStep(2.2), 1e-9)
        assertEquals(5.0, niceStep(3.0), 1e-9)
        assertEquals(10.0, niceStep(7.0), 1e-9)
        assertEquals(0.25, niceStep(0.21), 1e-9)
        assertEquals(50.0, niceStep(28.07), 1e-9)
        assertEquals(1.0, niceStep(0.0), 1e-9)
    }

    @Test fun speedAxisStartsAtZeroAndRoundsUpWithThreeOrFourGridlines() {
        val a = speedAxis(84.2)
        assertEquals(50.0, a.step, 1e-9)
        assertEquals(100.0, a.max, 1e-9)
        assertEquals(listOf(0.0, 50.0, 100.0), a.ticks)
        assertEquals(listOf(0.0, 10.0, 20.0, 30.0), speedAxis(30.0).ticks)
        assertEquals(listOf(0.0, 2.0, 4.0, 6.0), speedAxis(4.1).ticks)
        assertEquals(listOf(0.0, 2.5, 5.0, 7.5), speedAxis(7.0).ticks)
        // Idle or empty series still get a 0-1 Mbps axis.
        assertEquals(1.0, speedAxis(0.0).max, 1e-9)
        for (m in listOf(0.3, 1.0, 3.3, 9.9, 12.0, 47.0, 84.2, 99.0, 250.0, 940.0)) {
            val ax = speedAxis(m)
            assertTrue("$m fits under ${ax.max}", ax.max >= m)
            assertTrue("$m: ${ax.ticks}", ax.ticks.size in 3..4)
            assertEquals(0.0, ax.ticks.first(), 0.0)
        }
    }

    @Test fun tickIndicesAreStartMiddleEnd() {
        assertEquals(emptyList<Int>(), tickIndices(1))
        assertEquals(listOf(0, 1), tickIndices(2))
        assertEquals(listOf(0, 5, 11), tickIndices(12))
    }

    @Test fun clockTicksAreAlwaysTwentyFourHourHhMm() {
        val end = Instant.parse("2026-12-01T20:59:00Z") // 23:59 in Nairobi (UTC+3)
        val times = sampleTimes(12, end, 300)
        val previous = Locale.getDefault()
        try {
            // A 12-hour locale must not change the labels: fixed HH:mm, no AM/PM.
            Locale.setDefault(Locale.US)
            assertEquals(
                listOf(TimeTick(0, "23:04"), TimeTick(5, "23:29"), TimeTick(11, "23:59")),
                clockTicks(times, nairobi),
            )
        } finally {
            Locale.setDefault(previous)
        }
        val morning = sampleTimes(3, Instant.parse("2026-12-01T07:00:00Z"), 3600)
        assertEquals(listOf("08:00", "09:00", "10:00"), clockTicks(morning, nairobi).map { it.label })
    }

    @Test fun relativeLabelsWhenThereAreNoTimestamps() {
        assertEquals("now", relativeLabel(0))
        assertEquals("-10m", relativeLabel(600))
        assertEquals("-55m", relativeLabel(3300))
        assertEquals("-3h", relativeLabel(3 * 3600))
        assertEquals("-7d", relativeLabel(7 * 86_400))
        assertEquals(listOf("-55m", "-30m", "now"), relativeTicks(12, 300).map { it.label })
        assertEquals(listOf(TimeTick(11, "now")), relativeTicks(12, null))
    }

    @Test fun seriesUsesRealTimestampsOnlyWhenAllParse() {
        val t = sampleTimes(3, Instant.parse("2026-12-01T09:00:00Z"), 1800)
        assertEquals(listOf("11:00", "11:30", "12:00"), seriesTicks(3, t, 1800, nairobi).map { it.label })
        assertEquals(listOf("-60m", "-30m", "now"), seriesTicks(3, listOf(t[0], null, t[2]), 1800, nairobi).map { it.label })
    }
}

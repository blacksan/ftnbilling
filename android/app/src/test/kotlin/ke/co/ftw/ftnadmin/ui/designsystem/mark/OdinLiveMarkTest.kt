package ke.co.ftw.ftnadmin.ui.designsystem.mark

import androidx.compose.ui.graphics.vector.PathParser
import ke.co.ftw.ftnadmin.ui.designsystem.mark.MARK_FRAME_MS
import ke.co.ftw.ftnadmin.ui.designsystem.mark.MARK_SPIN_MS
import ke.co.ftw.ftnadmin.ui.designsystem.mark.markPose
import ke.co.ftw.ftnadmin.ui.designsystem.mark.markTimeMs
import ke.co.ftw.ftnadmin.ui.designsystem.mark.OdinMarkGeometry
import ke.co.ftw.ftnadmin.ui.designsystem.mark.boltFlash
import ke.co.ftw.ftnadmin.ui.designsystem.mark.markLights
import ke.co.ftw.ftnadmin.ui.designsystem.mark.markPhase
import ke.co.ftw.ftnadmin.ui.designsystem.mark.markSpinOffset
import ke.co.ftw.ftnadmin.ui.designsystem.mark.pingAlpha
import ke.co.ftw.ftnadmin.ui.designsystem.mark.pingScale
import ke.co.ftw.ftnadmin.ui.designsystem.mark.sparkleAlpha
import ke.co.ftw.ftnadmin.ui.designsystem.mark.sparklePhase
import ke.co.ftw.ftnadmin.ui.designsystem.mark.sparkleRotation
import ke.co.ftw.ftnadmin.ui.designsystem.mark.sparkleScale
import kotlin.math.hypot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The living mark's pure parts: the seamless spin, the twinkle, flash and pulse curves, and the generated geometry. */
class OdinLiveMarkTest {
    private val g = OdinMarkGeometry

    @Test fun spinWrapsSeamlesslyAtOneStripWidth() {
        assertEquals(0f, markSpinOffset(0), 0f)
        assertEquals(310f, markSpinOffset(MARK_SPIN_MS / 2), 1e-3f)
        assertEquals("a full turn is back at rest", 0f, markSpinOffset(MARK_SPIN_MS), 0f)
        val last = markSpinOffset(MARK_SPIN_MS - 1)
        assertTrue("just before the wrap $last", last < g.REPEAT && last > g.REPEAT - 0.02f)
        // The second copy is one strip width behind, so at the wrap the picture is the same: offset 620 == offset 0.
        assertEquals(g.REPEAT, 620f, 0f)
        for (ms in longArrayOf(-1, -MARK_SPIN_MS, 7 * MARK_SPIN_MS + 123, Long.MAX_VALUE / 2)) {
            val o = markSpinOffset(ms)
            assertTrue("$ms -> $o", o >= 0f && o < g.REPEAT)
        }
    }

    @Test fun marksAtTheSameFrameShowTheSamePoseAndTimeRunsOn() {
        val frame = 987_654_321_012_345L
        // Two marks (the outgoing and incoming headers of a tab slide) read the same frame clock: same pose.
        assertEquals(markPose(markTimeMs(frame)), markPose(markTimeMs(frame)))
        // Frames within the same ~30 fps slot share the time, so both marks skip the same frames.
        val t = markTimeMs(frame)
        assertEquals(0L, Math.floorMod(t, MARK_FRAME_MS))
        assertEquals(t, markTimeMs(t * 1_000_000 + (MARK_FRAME_MS - 1) * 1_000_000))
        // The time is the clock itself (no per-mark start): after a pause of 10 s the pose is 10 s further on.
        val later = markTimeMs(frame + 10_000_000_000L)
        assertTrue(later - t in (10_000 - MARK_FRAME_MS)..(10_000 + MARK_FRAME_MS))
    }

    @Test fun twinkleStaysWithinItsKeyframes() {
        var p = 0f
        while (p <= 1f) {
            val s = sparkleScale(p)
            val a = sparkleAlpha(p)
            val r = sparkleRotation(p)
            assertTrue("scale $s at $p", s >= 1f - 1e-4f && s <= 1.7f / 0.62f + 1e-4f)
            assertTrue("alpha $a at $p: a glint, never off", a in 0.85f..1f)
            assertTrue("rotation $r", r in 0f..180f)
            p += 0.005f
        }
        assertEquals("rest until 72 %", 1f, sparkleScale(0.5f), 1e-4f)
        assertEquals("peak at 78 %", 1.7f / 0.62f, sparkleScale(0.78f), 1e-3f)
        for (c in 1..5) {
            for (ms in longArrayOf(0, 1_234, 99_999)) {
                val ph = sparklePhase(ms, c)
                assertTrue(ph in 0f..1f)
            }
        }
        // Different rhythms: the five classes are not in step.
        assertTrue((1..5).map { sparklePhase(10_000, it) }.toSet().size == 5)
    }

    @Test fun flashAndPulseCurves() {
        assertEquals(0f, boltFlash(0.5f), 0f)
        assertEquals(1f, boltFlash(0.87f), 1e-4f)
        assertEquals(0.75f, boltFlash(0.93f), 1e-4f)
        assertEquals(0f, pingAlpha(0.5f), 0f)
        assertEquals(0.6f, pingAlpha(0.88f), 1e-4f)
        assertEquals(1.3f, pingScale(1f), 1e-4f)
        assertEquals(0f, markPhase(1_600, 6_000, 1_600), 0f)
        var p = 0f
        while (p <= 1f) {
            assertTrue(boltFlash(p) in 0f..1f)
            assertTrue(pingAlpha(p) in 0f..0.6f)
            assertTrue(pingScale(p) in 1f..1.3f)
            p += 0.01f
        }
    }

    @Test fun lightsLieOnTheStripWithinTheGlobeHeight() {
        val n = g.LIGHT_X.size
        assertEquals(60, n)
        assertEquals(n, g.LIGHT_Y.size)
        assertEquals(n, g.LIGHT_CLASS.size)
        for (i in 0 until n) {
            assertTrue("light $i class", g.LIGHT_CLASS[i] in 1..5)
            assertTrue("light $i y ${g.LIGHT_Y[i]}", g.LIGHT_Y[i] in (g.CY - g.RING_R)..(g.CY + g.RING_R))
            // On the strip: it passes through the disc at some point of the turn (x and x - 620 both drawn).
            assertTrue("light $i x ${g.LIGHT_X[i]}", g.LIGHT_X[i] in -80f..(g.REPEAT - 80f + 30f))
        }
        // At rest, the warm home light is inside the disc.
        val h = g.HOME
        assertTrue(hypot((g.LIGHT_X[h] - g.CX).toDouble(), (g.LIGHT_Y[h] - g.CY).toDouble()) < g.RING_R)
        val few = markLights(all = false)
        assertTrue("header size draws a third of the lights", few.size in 15..25)
        assertEquals(n, markLights(all = true).size)
    }

    @Test fun generatedPathsParse() {
        for (d in listOf(g.DISC, g.RING, g.LAND, g.BOLT, g.STAR)) {
            assertTrue(PathParser().parsePathString(d).toNodes().size > 3)
        }
    }
}

package ke.co.ftw.ftnadmin.ui.designsystem.mark

import android.content.ContentResolver
import android.database.ContentObserver
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.currentStateAsState
import androidx.compose.material3.MaterialTheme
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import kotlin.math.max

/*
 * Timings of the web logo (internal/web/static/tokens.css): the globe turns once a minute (al-spin 60 s linear), each city
 * light glints on one of five rhythms (al-sparkle, c1..c5 durations and delays), and every six seconds, 1.6 s in, the bolt
 * flashes (al-flash) and a ring pulses outward (al-ping, the second ring 0.3 s later). Pure functions, unit-tested.
 */

/** One full turn of the globe, in ms. */
const val MARK_SPIN_MS = 60_000L

/** Bolt flash and ring pulse period, and their start delay, in ms. */
const val MARK_FLASH_MS = 6_000L
const val MARK_FLASH_DELAY_MS = 1_600L
const val MARK_PING2_DELAY_MS = 1_900L

/** al-sparkle durations and (negative) delays of the classes c1..c5, in ms. */
private val SPARKLE_MS = longArrayOf(4_600, 5_900, 3_800, 7_100, 5_200)
private val SPARKLE_DELAY_MS = longArrayOf(0, -1_700, -2_900, -4_300, -600)

/** How far the map strip has slid at [ms]: 0 at rest, up to (not including) [OdinMarkGeometry.REPEAT], then it wraps. */
fun markSpinOffset(ms: Long): Float {
    val p = Math.floorMod(ms, MARK_SPIN_MS)
    return p.toFloat() / MARK_SPIN_MS * OdinMarkGeometry.REPEAT
}

/** Phase 0..1 of a periodic animation of [periodMs] started [delayMs] after time 0 (a negative delay starts it part way). */
fun markPhase(ms: Long, periodMs: Long, delayMs: Long): Float = Math.floorMod(ms - delayMs, periodMs).toFloat() / periodMs

/** Phase 0..1 of light class [cls] (1..5) at [ms]. */
fun sparklePhase(ms: Long, cls: Int): Float {
    val i = (cls - 1).coerceIn(0, 4)
    return markPhase(ms, SPARKLE_MS[i], SPARKLE_DELAY_MS[i])
}

private fun smooth(t: Float) = t * t * (3 - 2 * t)

/** Piecewise ease-in-out between keyframes (at, value). */
private fun keyed(p: Float, at: FloatArray, v: FloatArray): Float {
    if (p <= at.first()) return v.first()
    for (i in 1 until at.size) {
        if (p <= at[i]) {
            val t = (p - at[i - 1]) / (at[i] - at[i - 1])
            return v[i - 1] + (v[i] - v[i - 1]) * smooth(t)
        }
    }
    return v.last()
}

private val SP_AT = floatArrayOf(0f, 0.72f, 0.78f, 0.84f, 0.89f, 0.95f, 1f)
private val SP_SCALE = floatArrayOf(0.62f, 0.62f, 1.7f, 0.8f, 1.3f, 0.62f, 0.62f)
private val SP_ROT = floatArrayOf(0f, 0f, 45f, 90f, 135f, 180f, 180f)
private val SP_ALPHA = floatArrayOf(0.85f, 0.85f, 1f, 0.95f, 1f, 0.85f, 0.85f)

/*
 * al-sparkle at a phase 0..1: steady and small until 72 %, then the light flares to a four-point star and settles, twice.
 * Three separate functions (no object per light per frame).
 */

/** Scale relative to the rest size: 1 at rest, about 2.7 at the peak. */
fun sparkleScale(phase: Float): Float = keyed(phase.coerceIn(0f, 1f), SP_AT, SP_SCALE) / OdinMarkGeometry.LIGHT_REST

/** Rotation in degrees (a quarter turn per flare). */
fun sparkleRotation(phase: Float): Float = keyed(phase.coerceIn(0f, 1f), SP_AT, SP_ROT)

/** Alpha between 0.85 and 1: a glint, never off. */
fun sparkleAlpha(phase: Float): Float = keyed(phase.coerceIn(0f, 1f), SP_AT, SP_ALPHA)

private val FL_AT = floatArrayOf(0f, 0.84f, 0.87f, 0.90f, 0.93f, 1f)
private val FL_V = floatArrayOf(0f, 0f, 1f, 0f, 0.75f, 0f)

/** al-flash at [phase]: 0 most of the time, two flashes (1 then 0.75) near the end of each cycle. */
fun boltFlash(phase: Float): Float = keyed(phase.coerceIn(0f, 1f), FL_AT, FL_V)

/** al-ping alpha at [phase]: invisible until 86 %, 0.6 at 88 %, then it fades out. */
fun pingAlpha(phase: Float): Float {
    val p = phase.coerceIn(0f, 1f)
    return when {
        p <= 0.86f -> 0f
        p <= 0.88f -> 0.6f * (p - 0.86f) / 0.02f
        else -> 0.6f * (1 - (p - 0.88f) / 0.12f)
    }
}

/** al-ping scale at [phase]: 1 until 88 %, then it grows to 1.3. */
fun pingScale(phase: Float): Float {
    val p = phase.coerceIn(0f, 1f)
    return if (p <= 0.88f) 1f else 1f + 0.3f * (p - 0.88f) / 0.12f
}

/** Which lights to draw: every light at large sizes; at header size the c1 and c3 rhythms (a third of them). */
fun markLights(all: Boolean): IntArray =
    OdinMarkGeometry.LIGHT_CLASS.indices.filter { all || OdinMarkGeometry.LIGHT_CLASS[it] == 1 || OdinMarkGeometry.LIGHT_CLASS[it] == 3 }.toIntArray()

/** Animation frames are at most this far apart (about 30 fps): the mark moves slowly, so this halves the redraws. */
const val MARK_FRAME_MS = 33L

/**
 * The mark's time for a frame: the frame clock in ms, rounded down to [MARK_FRAME_MS]. Every mark on screen reads the same
 * frame clock, so two marks (the outgoing and incoming headers during a tab slide) show the same pose, and the phase runs
 * on across tab switches instead of restarting.
 */
fun markTimeMs(frameNanos: Long): Long {
    val ms = frameNanos / 1_000_000
    return ms - Math.floorMod(ms, MARK_FRAME_MS)
}

/** The mark's pose at [ms] (for tests and previews; the draw code computes the same values without an object). */
data class MarkPose(val spin: Float, val flash: Float, val ping1: Float, val ping2: Float, val sparkle: List<Float>)

fun markPose(ms: Long): MarkPose = MarkPose(
    spin = markSpinOffset(ms),
    flash = boltFlash(markPhase(ms, MARK_FLASH_MS, MARK_FLASH_DELAY_MS)),
    ping1 = pingAlpha(markPhase(ms, MARK_FLASH_MS, MARK_FLASH_DELAY_MS)),
    ping2 = pingAlpha(markPhase(ms, MARK_FLASH_MS, MARK_PING2_DELAY_MS)),
    sparkle = (1..5).map { sparkleScale(sparklePhase(ms, it)) },
)

private fun animatorScale(resolver: ContentResolver): Float =
    Settings.Global.getFloat(resolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f)

/**
 * True while the system animator duration scale is 0 (Settings > Accessibility > Remove animations, or developer
 * options). Observed, so turning animations off or on applies at once.
 */
@Composable
private fun animationsOff(): Boolean {
    val resolver = LocalContext.current.contentResolver
    val scale by produceState(initialValue = animatorScale(resolver), resolver) {
        val observer = object : ContentObserver(Handler(Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) {
                value = animatorScale(resolver)
            }
        }
        resolver.registerContentObserver(Settings.Global.getUriFor(Settings.Global.ANIMATOR_DURATION_SCALE), false, observer)
        awaitDispose { resolver.unregisterContentObserver(observer) }
    }
    return scale == 0f
}

private fun parse(d: String, evenOdd: Boolean = false): Path =
    PathParser().parsePathString(d).toPath().also { if (evenOdd) it.fillType = PathFillType.EvenOdd }

/** The mark's paths, parsed once per process (they never change and are only read when drawing). */
private val MARK_PATHS: MarkPaths by lazy {
    val g = OdinMarkGeometry
    MarkPaths(parse(g.DISC), parse(g.RING, evenOdd = true), parse(g.LAND, evenOdd = true), parse(g.BOLT), parse(g.STAR))
}

/**
 * The living Odin Connect mark, as on the website: the land turns inside the teal ring (one turn a minute, seamless),
 * the city lights glint, and the gold bolt stays on top with its periodic flash and pulse ring. Decorative (no content
 * description). The globe ring is [ringDiameter] wide, centred in a [size] box; the bolt may reach past the ring as in the
 * static mark (and past the box when the ring fills it: nothing clips it). [allLights] draws every city light (large
 * sizes); otherwise a third of them, at least 1 dp across, so the mark stays legible at header size.
 *
 * Paths are parsed once; the time is read only in the draw phase (no recomposition per frame) and only advances while
 * the screen is resumed. With animations turned off in the system it draws the still mark (rest pose).
 */
@Composable
fun OdinLiveMark(
    modifier: Modifier = Modifier,
    size: Dp = 52.dp,
    ringDiameter: Dp = size,
    allLights: Boolean = false,
) {
    val g = OdinMarkGeometry
    val paths = MARK_PATHS
    val lights = remember(allLights) { markLights(allLights) }
    val ring = MaterialTheme.colorScheme.primary
    val x = AppTheme.extended
    val bolt = x.markBolt
    val city = x.markCity
    val home = x.markCityHome
    val glow = x.markBoltGlow
    val edgeColor = x.markCityEdge

    val still = animationsOff()
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val state by lifecycle.currentStateAsState()
    val running = !still && state.isAtLeast(Lifecycle.State.RESUMED)
    val time = remember { mutableLongStateOf(markTimeMs(System.nanoTime())) }
    LaunchedEffect(running) {
        if (!running) return@LaunchedEffect
        // The shared frame clock, at most ~30 fps: the state (and so a redraw) changes only when the rounded time does.
        while (true) {
            withFrameNanos { now ->
                val t = markTimeMs(now)
                if (t != time.longValue) time.longValue = t
            }
        }
    }

    Spacer(
        // Its own layer: a frame re-records only the mark, not the header around it.
        modifier.size(size).graphicsLayer {}.drawWithCache {
            val k = ringDiameter.toPx() / (2 * g.RING_R)
            val minLight = 1.dp.toPx() / k // a light is at least 1 dp across...
            val lightBoost = max(1f, minLight / (2 * 5.2f * g.LIGHT_REST))
            val pingStroke = Stroke(width = 3f)
            val edge = Stroke(width = 1.2f)
            val glowStrokes = arrayOf(Stroke(width = 18f, join = StrokeJoin.Round), Stroke(width = 9f, join = StrokeJoin.Round))
            val showEdge = k > 0.25f // the dark outline of a light only where it is wider than about half a pixel
            val centre = Offset(g.CX, g.CY)
            onDrawBehind {
                val ms = if (still) 0L else time.longValue
                // this.size: the draw area (the composable's `size` parameter is a Dp and would shadow it).
                val half = Offset(this.size.width / 2f, this.size.height / 2f)
                withTransform({
                    translate(half.x, half.y)
                    scale(k, k, Offset.Zero)
                    translate(-g.CX, -g.CY)
                }) {
                    if (!still) {
                        val p1 = markPhase(ms, MARK_FLASH_MS, MARK_FLASH_DELAY_MS)
                        val p2 = markPhase(ms, MARK_FLASH_MS, MARK_PING2_DELAY_MS)
                        if (pingAlpha(p1) > 0f) drawCircle(ring, g.PING_R * pingScale(p1), centre, pingAlpha(p1), pingStroke)
                        if (pingAlpha(p2) > 0f) drawCircle(ring, g.PING_R * pingScale(p2), centre, pingAlpha(p2), pingStroke)
                    }
                    drawPath(paths.ring, ring)
                    clipPath(paths.disc) {
                        val dx = markSpinOffset(ms)
                        for (copy in 0..1) {
                            translate(dx - copy * g.REPEAT, 0f) {
                                drawPath(paths.land, ring)
                                for (i in lights) {
                                    val ph = if (still) 0f else sparklePhase(ms, g.LIGHT_CLASS[i])
                                    val s = g.LIGHT_REST * sparkleScale(ph) * lightBoost
                                    withTransform({
                                        translate(g.LIGHT_X[i], g.LIGHT_Y[i])
                                        rotate(sparkleRotation(ph), Offset.Zero)
                                        scale(s, s, Offset.Zero)
                                    }) {
                                        drawPath(paths.star, if (i == g.HOME) home else city, alpha = sparkleAlpha(ph))
                                        if (showEdge) drawPath(paths.star, edgeColor, style = edge)
                                    }
                                }
                            }
                        }
                    }
                    val f = if (still) 0f else boltFlash(markPhase(ms, MARK_FLASH_MS, MARK_FLASH_DELAY_MS))
                    if (f > 0f) {
                        drawPath(paths.bolt, glow, alpha = 0.25f * f, style = glowStrokes[0])
                        drawPath(paths.bolt, glow, alpha = 0.45f * f, style = glowStrokes[1])
                    }
                    drawPath(paths.bolt, if (f > 0f) lerp(bolt, glow, 0.6f * f) else bolt)
                }
            }
        },
    )
}

private class MarkPaths(val disc: Path, val ring: Path, val land: Path, val bolt: Path, val star: Path)

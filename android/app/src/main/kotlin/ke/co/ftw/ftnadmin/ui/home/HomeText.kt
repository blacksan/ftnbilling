package ke.co.ftw.ftnadmin.ui.home

import java.util.Locale

/**
 * Whether the four tiles (houses, routers, latency, what's next) go one under the other instead of two by two: on a phone
 * (not [wide]) at a large font size, where two tiles side by side would squeeze their figures.
 */
fun stackTiles(wide: Boolean, fontScale: Float): Boolean = !wide && fontScale >= LARGE_FONT_SCALE

/** "▲ 3,500" / "▼ 1,500" / "0": the change from [before] to [now], with the arrow saying which way. */
fun deltaText(now: Long, before: Long): String {
    val d = now - before
    return when {
        d > 0 -> String.format(Locale.US, "▲ %,d", d)
        d < 0 -> String.format(Locale.US, "▼ %,d", -d)
        else -> "0"
    }
}

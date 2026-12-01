package ke.co.ftw.ftnadmin.ui.common

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

/** Alpha of the secondary layer of the duotone icons (the `opacity=".42"` layer in the mock-ups). */
private const val SECONDARY_ALPHA = 0.42f

/**
 * Duotone navigation icons of the Odin Connect design (android/design/mock_gen.py `DUO`), 24x24 viewport.
 * The fill is a placeholder: [androidx.compose.material3.Icon] tints both layers with the item's content colour and
 * keeps the secondary layer's alpha. The mock-up's `<rect>` and `<circle>` elements are written out as path data.
 */
object OdinIcons {
    val Home: ImageVector by lazy {
        duotone(
            "Odin.Home",
            Layer("M10.6 3.1a2.1 2.1 0 0 1 2.8 0l7 6.2c.5 .4 .7 1 .7 1.6V19a2.2 2.2 0 0 1 -2.2 2.2H5.1A2.2 2.2 0 0 1 2.9 19v-8.1c0 -.6 .2 -1.2 .7 -1.6zM9.6 21.2h4.8v-5.4a2.4 2.4 0 0 0 -4.8 0z", evenOdd = true),
            Layer("M9.6 21.2h4.8v-5.4a2.4 2.4 0 0 0 -4.8 0z", secondary = true),
        )
    }

    val Network: ImageVector by lazy {
        duotone(
            "Odin.Network",
            Layer(
                "M7.2 2.6h9.6a4.6 4.6 0 0 1 4.6 4.6v9.6a4.6 4.6 0 0 1 -4.6 4.6H7.2a4.6 4.6 0 0 1 -4.6 -4.6V7.2a4.6 4.6 0 0 1 4.6 -4.6z" +
                    "M6.4 7.4h11.2v7h-2.2v2h-1.7v1.6h-3.4v-1.6H8.6v-2H6.4z",
                evenOdd = true,
            ),
            Layer(
                "M6.4 7.4h11.2v7h-2.2v2h-1.7v1.6h-3.4v-1.6H8.6v-2H6.4z" +
                    "M8.5 8.9v2.5h1v-2.5zm2 0v2.5h1v-2.5zm2 0v2.5h1v-2.5zm2 0v2.5h1v-2.5z",
                evenOdd = true,
                secondary = true,
            ),
        )
    }

    val Customers: ImageVector by lazy {
        duotone(
            "Odin.Customers",
            Layer("M13.2 8.4a3.2 3.2 0 1 0 6.4 0a3.2 3.2 0 1 0 -6.4 0z", secondary = true),
            Layer("M11 20.2c.4 -3.4 2.5 -5.4 5.4 -5.4s5 2 5.4 5.4a.8 .8 0 0 1 -.8 .8h-9.2a.8 .8 0 0 1 -.8 -.8z", secondary = true),
            Layer("M5.1 7.8a3.7 3.7 0 1 0 7.4 0a3.7 3.7 0 1 0 -7.4 0z"),
            Layer("M2.1 20.1C2.6 16.2 5.2 14 8.8 14s6.2 2.2 6.7 6.1a.8 .8 0 0 1 -.8 .9H2.9a.8 .8 0 0 1 -.8 -.9z"),
        )
    }

    val Payments: ImageVector by lazy {
        duotone(
            "Odin.Payments",
            Layer(
                "M5.8 4h12.4a3.4 3.4 0 0 1 3.4 3.4v9.2a3.4 3.4 0 0 1 -3.4 3.4h-12.4a3.4 3.4 0 0 1 -3.4 -3.4v-9.2a3.4 3.4 0 0 1 3.4 -3.4z",
                secondary = true,
            ),
            Layer("M2.4 7.8h19.2v3.4h-19.2z"),
            Layer("M7 14.4h2.8a1.4 1.4 0 0 1 0 2.8h-2.8a1.4 1.4 0 0 1 0 -2.8z"),
        )
    }

    val More: ImageVector by lazy {
        duotone(
            "Odin.More",
            Layer("M5.4 2.8h2.8a2.6 2.6 0 0 1 2.6 2.6v2.8a2.6 2.6 0 0 1 -2.6 2.6h-2.8a2.6 2.6 0 0 1 -2.6 -2.6v-2.8a2.6 2.6 0 0 1 2.6 -2.6z"),
            Layer("M5.4 13.2h2.8a2.6 2.6 0 0 1 2.6 2.6v2.8a2.6 2.6 0 0 1 -2.6 2.6h-2.8a2.6 2.6 0 0 1 -2.6 -2.6v-2.8a2.6 2.6 0 0 1 2.6 -2.6z"),
            Layer("M15.8 13.2h2.8a2.6 2.6 0 0 1 2.6 2.6v2.8a2.6 2.6 0 0 1 -2.6 2.6h-2.8a2.6 2.6 0 0 1 -2.6 -2.6v-2.8a2.6 2.6 0 0 1 2.6 -2.6z"),
            Layer("M13 6.8a4.2 4.2 0 1 0 8.4 0a4.2 4.2 0 1 0 -8.4 0z", secondary = true),
        )
    }

    private class Layer(val path: String, val evenOdd: Boolean = false, val secondary: Boolean = false)

    private fun duotone(name: String, vararg layers: Layer): ImageVector {
        val b = ImageVector.Builder(
            name = name,
            defaultWidth = 24.dp,
            defaultHeight = 24.dp,
            viewportWidth = 24f,
            viewportHeight = 24f,
        )
        layers.forEach { l ->
            b.addPath(
                pathData = addPathNodes(l.path),
                pathFillType = if (l.evenOdd) PathFillType.EvenOdd else PathFillType.NonZero,
                fill = SolidColor(Color.Black),
                fillAlpha = if (l.secondary) SECONDARY_ALPHA else 1f,
            )
        }
        return b.build()
    }
}

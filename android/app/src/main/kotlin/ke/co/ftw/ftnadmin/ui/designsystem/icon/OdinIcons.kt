package ke.co.ftw.ftnadmin.ui.designsystem.icon

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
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

    val Router: ImageVector by lazy {
        duotone(
            "Odin.Router",
            Layer("M7 12V5M17 12V5", secondary = true, stroke = 2.4f),
            Layer("M5.2 4.6a1.8 1.8 0 1 0 3.6 0a1.8 1.8 0 1 0 -3.6 0z", secondary = true),
            Layer("M15.2 4.6a1.8 1.8 0 1 0 3.6 0a1.8 1.8 0 1 0 -3.6 0z", secondary = true),
            Layer("M5.6 11.6h12.8a3 3 0 0 1 3 3v3.2a3 3 0 0 1 -3 3H5.6a3 3 0 0 1 -3 -3v-3.2a3 3 0 0 1 3 -3zM6.4 16.2a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0 -2.6 0zM10.4 16.2a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0 -2.6 0z", evenOdd = true),
        )
    }

    val Building: ImageVector by lazy {
        duotone(
            "Odin.Building",
            Layer("M3.6 21V6.4a2 2 0 0 1 1.4 -1.9l6 -1.9a2 2 0 0 1 2.6 1.9V21z", secondary = true),
            Layer("M14.8 9.4h3.6a2 2 0 0 1 2 2V21h-5.6z"),
            Layer("M6.8 7.6L7.8 7.6A0.6 0.6 0 0 1 8.4 8.2L8.4 9.2A0.6 0.6 0 0 1 7.8 9.8L6.8 9.8A0.6 0.6 0 0 1 6.2 9.2L6.2 8.2A0.6 0.6 0 0 1 6.8 7.6z"),
            Layer("M10.2 7.6L11.2 7.6A0.6 0.6 0 0 1 11.8 8.2L11.8 9.2A0.6 0.6 0 0 1 11.2 9.8L10.2 9.8A0.6 0.6 0 0 1 9.6 9.2L9.6 8.2A0.6 0.6 0 0 1 10.2 7.6z"),
            Layer("M6.8 11.6L7.8 11.6A0.6 0.6 0 0 1 8.4 12.2L8.4 13.2A0.6 0.6 0 0 1 7.8 13.8L6.8 13.8A0.6 0.6 0 0 1 6.2 13.2L6.2 12.2A0.6 0.6 0 0 1 6.8 11.6z"),
            Layer("M10.2 11.6L11.2 11.6A0.6 0.6 0 0 1 11.8 12.2L11.8 13.2A0.6 0.6 0 0 1 11.2 13.8L10.2 13.8A0.6 0.6 0 0 1 9.6 13.2L9.6 12.2A0.6 0.6 0 0 1 10.2 11.6z"),
        )
    }

    val Device: ImageVector by lazy {
        duotone(
            "Odin.Device",
            Layer("M8.8 2.4L15.2 2.4A3.2 3.2 0 0 1 18.4 5.6L18.4 18.4A3.2 3.2 0 0 1 15.2 21.6L8.8 21.6A3.2 3.2 0 0 1 5.6 18.4L5.6 5.6A3.2 3.2 0 0 1 8.8 2.4z", secondary = true),
            Layer("M12 7.6L12 7.6A1.1 1.1 0 0 1 13.1 8.7L13.1 15.3A1.1 1.1 0 0 1 12 16.4L12 16.4A1.1 1.1 0 0 1 10.9 15.3L10.9 8.7A1.1 1.1 0 0 1 12 7.6z"),
            Layer("M8.7 10.9L15.3 10.9A1.1 1.1 0 0 1 16.4 12L16.4 12A1.1 1.1 0 0 1 15.3 13.1L8.7 13.1A1.1 1.1 0 0 1 7.6 12L7.6 12A1.1 1.1 0 0 1 8.7 10.9z"),
        )
    }

    val Bell: ImageVector by lazy {
        duotone(
            "Odin.Bell",
            Layer("M5.8 16.4v-5a6.2 6.2 0 0 1 12.4 0v5l1.5 2a.7 .7 0 0 1 -.6 1.1H4.9a.7 .7 0 0 1 -.6 -1.1z"),
            Layer("M9.2 20.3h5.6a2.8 2.8 0 0 1 -5.6 0z", secondary = true),
            Layer("M12 2.2L12 2.2A1.1 1.1 0 0 1 13.1 3.3L13.1 4.7A1.1 1.1 0 0 1 12 5.8L12 5.8A1.1 1.1 0 0 1 10.9 4.7L10.9 3.3A1.1 1.1 0 0 1 12 2.2z", secondary = true),
        )
    }

    val Ticket: ImageVector by lazy {
        duotone(
            "Odin.Ticket",
            Layer("M2.6 8a2.6 2.6 0 0 1 2.6 -2.6h13.6A2.6 2.6 0 0 1 21.4 8v1.8a2.2 2.2 0 0 0 0 4.4V16a2.6 2.6 0 0 1 -2.6 2.6H5.2A2.6 2.6 0 0 1 2.6 16v-1.8a2.2 2.2 0 0 0 0 -4.4z", secondary = true),
            Layer("M14.7 7.2L14.7 7.2A1.1 1.1 0 0 1 15.8 8.3L15.8 8.7A1.1 1.1 0 0 1 14.7 9.8L14.7 9.8A1.1 1.1 0 0 1 13.6 8.7L13.6 8.3A1.1 1.1 0 0 1 14.7 7.2z"),
            Layer("M14.7 10.7L14.7 10.7A1.1 1.1 0 0 1 15.8 11.8L15.8 12.2A1.1 1.1 0 0 1 14.7 13.3L14.7 13.3A1.1 1.1 0 0 1 13.6 12.2L13.6 11.8A1.1 1.1 0 0 1 14.7 10.7z"),
            Layer("M14.7 14.2L14.7 14.2A1.1 1.1 0 0 1 15.8 15.3L15.8 15.7A1.1 1.1 0 0 1 14.7 16.8L14.7 16.8A1.1 1.1 0 0 1 13.6 15.7L13.6 15.3A1.1 1.1 0 0 1 14.7 14.2z"),
            Layer("M6.7 10.9L9.5 10.9A1.1 1.1 0 0 1 10.6 12L10.6 12A1.1 1.1 0 0 1 9.5 13.1L6.7 13.1A1.1 1.1 0 0 1 5.6 12L5.6 12A1.1 1.1 0 0 1 6.7 10.9z"),
        )
    }

    val Sliders: ImageVector by lazy {
        duotone(
            "Odin.Sliders",
            Layer("M3.9 5.4L20.1 5.4A1.1 1.1 0 0 1 21.2 6.5L21.2 6.5A1.1 1.1 0 0 1 20.1 7.6L3.9 7.6A1.1 1.1 0 0 1 2.8 6.5L2.8 6.5A1.1 1.1 0 0 1 3.9 5.4z", secondary = true),
            Layer("M3.9 10.9L20.1 10.9A1.1 1.1 0 0 1 21.2 12L21.2 12A1.1 1.1 0 0 1 20.1 13.1L3.9 13.1A1.1 1.1 0 0 1 2.8 12L2.8 12A1.1 1.1 0 0 1 3.9 10.9z", secondary = true),
            Layer("M3.9 16.4L20.1 16.4A1.1 1.1 0 0 1 21.2 17.5L21.2 17.5A1.1 1.1 0 0 1 20.1 18.6L3.9 18.6A1.1 1.1 0 0 1 2.8 17.5L2.8 17.5A1.1 1.1 0 0 1 3.9 16.4z", secondary = true),
            Layer("M5.4 6.5a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z"),
            Layer("M12.8 12a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z"),
            Layer("M7 17.5a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z"),
        )
    }

    val Wrench: ImageVector by lazy {
        duotone(
            "Odin.Wrench",
            Layer("M2.4 8a5.6 5.6 0 1 0 11.2 0a5.6 5.6 0 1 0 -11.2 0z", secondary = true),
            Layer("M9.372 9.372L9.372 9.372A1.8 1.8 0 0 1 11.917 9.372L19.271 16.725A1.8 1.8 0 0 1 19.271 19.271L19.271 19.271A1.8 1.8 0 0 1 16.725 19.271L9.372 11.917A1.8 1.8 0 0 1 9.372 9.372z"),
        )
    }

    val Info: ImageVector by lazy {
        duotone(
            "Odin.Info",
            Layer("M8.2 2.8L15.8 2.8A5.4 5.4 0 0 1 21.2 8.2L21.2 15.8A5.4 5.4 0 0 1 15.8 21.2L8.2 21.2A5.4 5.4 0 0 1 2.8 15.8L2.8 8.2A5.4 5.4 0 0 1 8.2 2.8z", secondary = true),
            Layer("M10.4 7.6a1.6 1.6 0 1 0 3.2 0a1.6 1.6 0 1 0 -3.2 0z"),
            Layer("M12 10.6L12 10.6A1.4 1.4 0 0 1 13.4 12L13.4 16.6A1.4 1.4 0 0 1 12 18L12 18A1.4 1.4 0 0 1 10.6 16.6L10.6 12A1.4 1.4 0 0 1 12 10.6z"),
        )
    }

    val Check: ImageVector by lazy {
        duotone(
            "Odin.Check",
            Layer("M2.4 12a9.6 9.6 0 1 0 19.2 0a9.6 9.6 0 1 0 -19.2 0z", secondary = true),
            Layer("M7.4 12.4l3.2 3.2 6 -6.8", stroke = 2.6f),
        )
    }

    val Sync: ImageVector by lazy {
        duotone(
            "Odin.Sync",
            Layer("M4.4 13.4a7.8 7.8 0 0 0 14 3.2", secondary = true, stroke = 2.6f),
            Layer("M19.6 10.6a7.8 7.8 0 0 0 -14 -3.2", stroke = 2.6f),
            Layer("M3.6 3.6l.6 5.4 5.2 -1.4z"),
            Layer("M20.4 20.4l-.6 -5.4 -5.2 1.4z", secondary = true),
        )
    }

    val Power: ImageVector by lazy {
        duotone(
            "Odin.Power",
            Layer("M7 6.8a8 8 0 1 0 10 0", secondary = true, stroke = 2.8f),
            Layer("M12 2.4L12 2.4A1.4 1.4 0 0 1 13.4 3.8L13.4 11A1.4 1.4 0 0 1 12 12.4L12 12.4A1.4 1.4 0 0 1 10.6 11L10.6 3.8A1.4 1.4 0 0 1 12 2.4z"),
        )
    }

    val Map: ImageVector by lazy {
        duotone(
            "Odin.Map",
            Layer("M3 6.2l5.6 -2.2 6.8 2.4L21 4.2v13.6l-5.6 2.2 -6.8 -2.4L3 19.8z", secondary = true),
            Layer("M12 6.4a3.6 3.6 0 0 1 3.6 3.6c0 2.6 -3.6 6 -3.6 6s-3.6 -3.4 -3.6 -6A3.6 3.6 0 0 1 12 6.4z"),
        )
    }

    val SignOut: ImageVector by lazy {
        duotone(
            "Odin.SignOut",
            Layer("M6 3L11 3A3 3 0 0 1 14 6L14 18A3 3 0 0 1 11 21L6 21A3 3 0 0 1 3 18L3 6A3 3 0 0 1 6 3z", secondary = true),
            Layer("M10 12h10.4M17 8.4l3.6 3.6 -3.6 3.6", stroke = 2.4f),
        )
    }

    val Plus: ImageVector by lazy {
        duotone(
            "Odin.Plus",
            Layer("M12 4L12 4A1.2 1.2 0 0 1 13.2 5.2L13.2 18.8A1.2 1.2 0 0 1 12 20L12 20A1.2 1.2 0 0 1 10.8 18.8L10.8 5.2A1.2 1.2 0 0 1 12 4z"),
            Layer("M5.2 10.8L18.8 10.8A1.2 1.2 0 0 1 20 12L20 12A1.2 1.2 0 0 1 18.8 13.2L5.2 13.2A1.2 1.2 0 0 1 4 12L4 12A1.2 1.2 0 0 1 5.2 10.8z"),
        )
    }

    val Copy: ImageVector by lazy {
        duotone(
            "Odin.Copy",
            Layer("M6 3L12.6 3A3 3 0 0 1 15.6 6L15.6 14A3 3 0 0 1 12.6 17L6 17A3 3 0 0 1 3 14L3 6A3 3 0 0 1 6 3z", secondary = true),
            Layer("M11.4 7L18 7A3 3 0 0 1 21 10L21 18A3 3 0 0 1 18 21L11.4 21A3 3 0 0 1 8.4 18L8.4 10A3 3 0 0 1 11.4 7z"),
        )
    }

    val Lock: ImageVector by lazy {
        duotone(
            "Odin.Lock",
            Layer("M7.6 10.4V7.6a4.4 4.4 0 0 1 8.8 0v2.8", secondary = true, stroke = 2.4f),
            Layer("M7.6 10L16.4 10A3.2 3.2 0 0 1 19.6 13.2L19.6 18A3.2 3.2 0 0 1 16.4 21.2L7.6 21.2A3.2 3.2 0 0 1 4.4 18L4.4 13.2A3.2 3.2 0 0 1 7.6 10z"),
        )
    }

    val Warning: ImageVector by lazy {
        duotone(
            "Odin.Warning",
            Layer("M10.3 3.6a2 2 0 0 1 3.4 0l8 13.8a2 2 0 0 1 -1.7 3H4a2 2 0 0 1 -1.7 -3z", secondary = true),
            Layer("M12 8.4L12 8.4A1.2 1.2 0 0 1 13.2 9.6L13.2 13.6A1.2 1.2 0 0 1 12 14.8L12 14.8A1.2 1.2 0 0 1 10.8 13.6L10.8 9.6A1.2 1.2 0 0 1 12 8.4z"),
            Layer("M10.6 17.4a1.4 1.4 0 1 0 2.8 0a1.4 1.4 0 1 0 -2.8 0z"),
        )
    }

    val Update: ImageVector by lazy {
        duotone(
            "Odin.Update",
            Layer("M8.4 3L15.6 3A5.4 5.4 0 0 1 21 8.4L21 15.6A5.4 5.4 0 0 1 15.6 21L8.4 21A5.4 5.4 0 0 1 3 15.6L3 8.4A5.4 5.4 0 0 1 8.4 3z", secondary = true),
            Layer("M12 7v8.4M8.4 12l3.6 3.6 3.6 -3.6", stroke = 2.4f),
        )
    }

    val Pin: ImageVector by lazy {
        duotone(
            "Odin.Pin",
            Layer("M12 2.6a6.8 6.8 0 0 1 6.8 6.8c0 4.8 -6.8 11.6 -6.8 11.6S5.2 14.2 5.2 9.4A6.8 6.8 0 0 1 12 2.6z", secondary = true),
            Layer("M9.4 9.4a2.6 2.6 0 1 0 5.2 0a2.6 2.6 0 1 0 -5.2 0z"),
        )
    }


    val Person: ImageVector by lazy {
        duotone(
            "Odin.Person",
            Layer("M8 7.8a4 4 0 1 0 8 0a4 4 0 1 0 -8 0z"),
            Layer("M4.4 20.2c.6 -3.8 3.5 -6 7.6 -6s7 2.2 7.6 6a.9 .9 0 0 1 -.9 1H5.3a.9 .9 0 0 1 -.9 -1z", secondary = true),
        )
    }

    val Server: ImageVector by lazy {
        duotone(
            "Odin.Server",
            Layer("M5.4 3.6L18.6 3.6A2.4 2.4 0 0 1 21 6L21 8.6A2.4 2.4 0 0 1 18.6 11L5.4 11A2.4 2.4 0 0 1 3 8.6L3 6A2.4 2.4 0 0 1 5.4 3.6z", secondary = true),
            Layer("M5.4 13L18.6 13A2.4 2.4 0 0 1 21 15.4L21 18A2.4 2.4 0 0 1 18.6 20.4L5.4 20.4A2.4 2.4 0 0 1 3 18L3 15.4A2.4 2.4 0 0 1 5.4 13z"),
        )
    }

    val Timer: ImageVector by lazy {
        duotone(
            "Odin.Timer",
            Layer("M4 13.2a8 8 0 1 0 16 0a8 8 0 1 0 -16 0z", secondary = true),
            Layer("M12 9.2v4.4l2.8 1.8", stroke = 2.2f),
            Layer("M10.5 2.2L13.5 2.2A1.1 1.1 0 0 1 14.6 3.3L14.6 3.3A1.1 1.1 0 0 1 13.5 4.4L10.5 4.4A1.1 1.1 0 0 1 9.4 3.3L9.4 3.3A1.1 1.1 0 0 1 10.5 2.2z"),
        )
    }

    val EyeOff: ImageVector by lazy {
        duotone(
            "Odin.EyeOff",
            Layer("M2.5 12s3.5 -6.5 9.5 -6.5 9.5 6.5 9.5 6.5 -3.5 6.5 -9.5 6.5S2.5 12 2.5 12z", secondary = true),
            Layer("M9 12a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z"),
            Layer("M4.2 4.2l15.6 15.6", stroke = 2.2f),
        )
    }

    val Palette: ImageVector by lazy {
        duotone(
            "Odin.Palette",
            Layer("M2.6 12a9.4 9.4 0 1 0 18.8 0a9.4 9.4 0 1 0 -18.8 0z", secondary = true),
            Layer("M12 2.6a9.4 9.4 0 0 1 0 18.8z"),
        )
    }

    val Wallpaper: ImageVector by lazy {
        duotone(
            "Odin.Wallpaper",
            Layer("M7.4 3L16.6 3A4.4 4.4 0 0 1 21 7.4L21 16.6A4.4 4.4 0 0 1 16.6 21L7.4 21A4.4 4.4 0 0 1 3 16.6L3 7.4A4.4 4.4 0 0 1 7.4 3z", secondary = true),
            Layer("M5.4 18.2l4.4 -5.8 3.4 4.2 2.4 -2.8 3.4 4.4z"),
            Layer("M13.7 8.4a1.9 1.9 0 1 0 3.8 0a1.9 1.9 0 1 0 -3.8 0z"),
        )
    }

    /** Throughput: a pulse line over a soft disc (mock-up `pulse`). */
    val Pulse: ImageVector by lazy {
        duotone(
            "Odin.Pulse",
            Layer("M2.4 12a9.6 9.6 0 1 0 19.2 0a9.6 9.6 0 1 0 -19.2 0z", secondary = true),
            Layer("M4.6 12.4h3l2 -4.8 3.2 9 2.2 -4.2h4.4", stroke = 2.2f),
        )
    }

    /** Latency and plans: a gauge with its needle (mock-up `gauge`). */
    val Gauge: ImageVector by lazy {
        duotone(
            "Odin.Gauge",
            Layer("M2.6 16.2a9.4 9.4 0 0 1 18.8 0v1.4a1.8 1.8 0 0 1 -1.8 1.8H4.4a1.8 1.8 0 0 1 -1.8 -1.8z", secondary = true),
            Layer("M12 18.2a2.2 2.2 0 0 1 -1.7 -3.6l5 -6a.7 .7 0 0 1 1.2 .7l-2.5 7.4a2.2 2.2 0 0 1 -2 1.5z"),
        )
    }

    val Inbox: ImageVector by lazy {
        duotone(
            "Odin.Inbox",
            Layer("M6.4 5L17.6 5A3.4 3.4 0 0 1 21 8.4L21 16.6A3.4 3.4 0 0 1 17.6 20L6.4 20A3.4 3.4 0 0 1 3 16.6L3 8.4A3.4 3.4 0 0 1 6.4 5z", secondary = true),
            Layer("M3 12.6h5.2l1.4 2.4h4.8l1.4 -2.4H21v4a3.4 3.4 0 0 1 -3.4 3.4H6.4A3.4 3.4 0 0 1 3 16.6z"),
        )
    }


    /**
     * One layer of a duotone icon: a filled path, or with [stroke] > 0 a stroked one (round caps and joins, as in the
     * mock-up). [secondary] layers are drawn at [SECONDARY_ALPHA].
     */
    private class Layer(val path: String, val evenOdd: Boolean = false, val secondary: Boolean = false, val stroke: Float = 0f)

    private fun duotone(name: String, vararg layers: Layer): ImageVector {
        val b = ImageVector.Builder(
            name = name,
            defaultWidth = 24.dp,
            defaultHeight = 24.dp,
            viewportWidth = 24f,
            viewportHeight = 24f,
        )
        layers.forEach { l ->
            val alpha = if (l.secondary) SECONDARY_ALPHA else 1f
            if (l.stroke > 0f) {
                b.addPath(
                    pathData = addPathNodes(l.path),
                    stroke = SolidColor(Color.Black),
                    strokeAlpha = alpha,
                    strokeLineWidth = l.stroke,
                    strokeLineCap = StrokeCap.Round,
                    strokeLineJoin = StrokeJoin.Round,
                )
            } else {
                b.addPath(
                    pathData = addPathNodes(l.path),
                    pathFillType = if (l.evenOdd) PathFillType.EvenOdd else PathFillType.NonZero,
                    fill = SolidColor(Color.Black),
                    fillAlpha = alpha,
                )
            }
        }
        return b.build()
    }
}

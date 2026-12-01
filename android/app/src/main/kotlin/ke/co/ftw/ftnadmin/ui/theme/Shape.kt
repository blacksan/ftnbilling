package ke.co.ftw.ftnadmin.ui.theme

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Shapes
import androidx.compose.ui.unit.dp

/**
 * Odin Connect radii (android/design/mock_gen.py): text fields 18, cards 24, sheets and dialogs 28-32.
 * Pills (chips, status pills, the floating bars, buttons) are fully round and use CircleShape directly.
 */
val AppShapes = Shapes(
    extraSmall = RoundedCornerShape(18.dp),
    small = RoundedCornerShape(14.dp),
    medium = RoundedCornerShape(24.dp),
    large = RoundedCornerShape(28.dp),
    extraLarge = RoundedCornerShape(32.dp),
)

/** Corner radius of the text fields (the Sign-in fields and every OutlinedTextField through extraSmall). */
val FieldShape = RoundedCornerShape(18.dp)

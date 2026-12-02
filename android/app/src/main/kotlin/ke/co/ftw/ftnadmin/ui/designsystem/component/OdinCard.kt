package ke.co.ftw.ftnadmin.ui.designsystem.component

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.material3.CardColors
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme

/** Shadow elevation of cards: soft in light (where it separates white cards from the page), a touch more in dark. */
@Composable
fun cardElevation(): Dp = if (MaterialTheme.colorScheme.isDark()) 4.dp else 3.dp

/**
 * The 1 dp card edge: the outline role, with the top-edge highlight blended in on dark (a vertical gradient, so the top
 * edge is lighter than the sides), plain in light.
 */
@Composable
fun cardEdge(): BorderStroke {
    val x = AppTheme.extended
    return if (MaterialTheme.colorScheme.isDark()) {
        BorderStroke(1.dp, Brush.verticalGradient(0f to x.cardHighlight.compositeOver(x.cardOutline), 0.3f to x.cardOutline, 1f to x.cardOutline))
    } else {
        BorderStroke(1.dp, x.cardOutline)
    }
}

/** Soft shadow tinted with the theme's shadow colour, then the 1 dp edge: for chips, the search field and other non-Card pills. */
@Composable
fun Modifier.cardEdges(shape: Shape): Modifier {
    val x = AppTheme.extended
    val e = cardElevation()
    return this
        .shadow(e, shape, clip = false, ambientColor = x.cardShadow, spotColor = x.cardShadow)
        .border(cardEdge(), shape)
}

/**
 * The app's card: Material 3 [androidx.compose.material3.Card] with the Odin edges (1 dp outline in both themes, a tinted soft
 * shadow, and the top highlight in dark). Screens import this instead of the Material one, so the edges are set in one place.
 * A [border] passed by the caller (for example a selected state) replaces the edge. The default colours are the card tone
 * ([tileColors]); pass colours only for a card that means something else (an error or a selected choice).
 */
@Composable
fun OdinCard(
    modifier: Modifier = Modifier,
    shape: Shape = CardDefaults.shape,
    colors: CardColors = tileColors(),
    border: BorderStroke? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val x = AppTheme.extended
    androidx.compose.material3.Card(
        modifier = modifier.shadow(cardElevation(), shape, clip = false, ambientColor = x.cardShadow, spotColor = x.cardShadow),
        shape = shape,
        colors = colors,
        elevation = CardDefaults.cardElevation(0.dp, 0.dp, 0.dp, 0.dp, 0.dp, 0.dp),
        border = border ?: cardEdge(),
        content = content,
    )
}

/** Clickable variant of [OdinCard]. */
@Composable
fun OdinCard(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    shape: Shape = CardDefaults.shape,
    colors: CardColors = tileColors(),
    border: BorderStroke? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val x = AppTheme.extended
    androidx.compose.material3.Card(
        onClick = onClick,
        modifier = modifier.shadow(cardElevation(), shape, clip = false, ambientColor = x.cardShadow, spotColor = x.cardShadow),
        enabled = enabled,
        shape = shape,
        colors = colors,
        elevation = CardDefaults.cardElevation(0.dp, 0.dp, 0.dp, 0.dp, 0.dp, 0.dp),
        border = border ?: cardEdge(),
        content = content,
    )
}

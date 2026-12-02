package ke.co.ftw.ftnadmin.ui.designsystem.component

import ke.co.ftw.ftnadmin.ui.designsystem.mark.OdinLiveMark
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ke.co.ftw.ftnadmin.R

/** Height of the floating header and bottom bar pills (mock-up: 68 px). */
val PillBarHeight = 68.dp

/** Size of the round buttons inside a pill bar (back, alerts). */
val PillButtonSize = 52.dp

/** The mock-up's emphasized curve, cubic-bezier(.2, .8, .2, 1), for the bottom bar and tab slides. */
val OdinEmphasizedEasing = CubicBezierEasing(0.2f, 0.8f, 0.2f, 1f)

/**
 * Space the floating bottom bar takes at the bottom of a tab screen, including the gesture bar. [MainShell] provides it
 * (zero when the rail is shown or the bar is hidden); [TabScaffold] adds it to its content insets so lists, FABs and
 * snackbars stay clear of the bar.
 */
val LocalFloatingBarInsets = staticCompositionLocalOf { WindowInsets(0.dp, 0.dp, 0.dp, 0.dp) }

/** True for a dark scheme (also with wallpaper colours, where the brand flag is not known). */
fun ColorScheme.isDark(): Boolean = background.luminance() < 0.5f

/** Pill bar colour: the raised bar tone in dark, white (lowest container) in light. */
@Composable
@ReadOnlyComposable
fun pillBarColor(): Color {
    val s = MaterialTheme.colorScheme
    return if (s.isDark()) s.surfaceContainerHighest else s.surfaceContainerLowest
}

/** A floating, fully round bar with a soft shadow: the header and the phone bottom bar. */
@Composable
fun FloatingPill(modifier: Modifier = Modifier, content: @Composable RowScope.() -> Unit) {
    val s = MaterialTheme.colorScheme
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = PillBarHeight)
            .shadow(
                elevation = 16.dp,
                shape = CircleShape,
                ambientColor = s.scrim.copy(alpha = if (s.isDark()) 0.45f else 0.16f),
                spotColor = s.scrim.copy(alpha = if (s.isDark()) 0.45f else 0.16f),
            )
            .background(pillBarColor(), CircleShape)
            .padding(8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        content = content,
    )
}

/**
 * The living Odin Connect mark in the header's left slot: a 52 dp box like the alerts button on the right, so both sides
 * balance and the title stays centred. The globe ring is 48 dp, so the bolt tips (about 2 dp past the box) and the widest
 * pulse ring (about 4 dp past it) keep at least 3 dp from the pill's edge. Decorative.
 */
@Composable
fun BrandMark(modifier: Modifier = Modifier) {
    Box(modifier.size(PillButtonSize), contentAlignment = Alignment.Center) {
        OdinLiveMark(size = PillButtonSize, ringDiameter = 48.dp)
    }
}

/** Round 52 dp button on the page colour, as used for back and alerts inside the pill bars. */
@Composable
fun PillIconButton(onClick: () -> Unit, modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    IconButton(
        onClick = onClick,
        modifier = modifier.size(PillButtonSize),
        colors = IconButtonDefaults.iconButtonColors(
            containerColor = MaterialTheme.colorScheme.background,
            contentColor = MaterialTheme.colorScheme.onSurface,
        ),
        content = content,
    )
}

/** Back button for the left slot of [PillTopBar]. */
@Composable
fun PillBackButton(onBack: () -> Unit) {
    PillIconButton(onClick = onBack) {
        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.action_back))
    }
}

/** Centred title (18 sp semibold) with an optional one-line subtitle under it. */
@Composable
fun PillTitle(title: String, modifier: Modifier = Modifier, subtitle: String? = null) {
    Column(modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        PillTitleText(title)
        if (!subtitle.isNullOrBlank()) {
            Text(
                subtitle,
                style = pillSubtitleStyle(),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
internal fun PillTitleText(title: String) {
    Text(
        title,
        // Mock-up header title: 18 sp semibold.
        style = MaterialTheme.typography.titleLarge.copy(fontSize = 18.sp, lineHeight = 24.sp),
        color = MaterialTheme.colorScheme.onSurface,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        textAlign = TextAlign.Center,
    )
}

@Composable
@ReadOnlyComposable
internal fun pillSubtitleStyle() = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.sp)

/**
 * Floating pill header: [navigation] on the left (the brand mark by default, or a back button), [center] in the middle
 * and [actions] on the right. The side slots are at least one button wide so the title stays centred.
 */
@Composable
fun PillTopBar(
    center: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    navigation: @Composable () -> Unit = { BrandMark() },
    actions: @Composable RowScope.() -> Unit = {},
) {
    Box(
        modifier
            .fillMaxWidth()
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
            .padding(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 6.dp),
    ) {
        FloatingPill {
            Box(Modifier.widthIn(min = PillButtonSize), contentAlignment = Alignment.CenterStart) { navigation() }
            Box(Modifier.weight(1f), contentAlignment = Alignment.Center) { center() }
            Row(
                Modifier.widthIn(min = PillButtonSize),
                horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.End),
                verticalAlignment = Alignment.CenterVertically,
                content = actions,
            )
        }
    }
}

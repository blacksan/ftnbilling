package ke.co.ftw.ftnadmin.ui.nav

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.foundation.text.TextAutoSize
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import ke.co.ftw.ftnadmin.ui.designsystem.component.FloatingPill
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinEmphasizedEasing
import ke.co.ftw.ftnadmin.ui.designsystem.component.isDark

/*
 * Bottom bar sizing at 360 dp wide, 1.0 font scale:
 *   bar = 360 - 2 x 12 side margin = 336; inside its 8 dp padding = 320
 *   four unselected tabs = 4 x (10 + 28 + 10) = 192 (the 48 dp minimum touch target)
 *   selected tab budget = 320 - 192 = 128 = 12 + 28 icon + 6 gap + label + 12  ->  label <= 70 dp
 *   "Customers" in Outfit SemiBold: 74 dp at 15 sp, so about 69 dp at 14 sp: fits. At the 1.15 font-scale cap (16.1 sp) it
 *   would need ~79 dp, so autoSize steps it down (12 sp x 1.15 = 13.8 sp, ~68 dp) before any ellipsis.
 */
internal val BAR_SIDE = 12.dp
internal val SELECTED_PAD = 12.dp
internal val UNSELECTED_PAD = 10.dp
internal val LABEL_GAP = 6.dp
internal val LABEL_SIZE = 14.sp
internal const val MAX_LABEL_FONT_SCALE = 1.15f

/** Space kept under tab content for the floating bar: 18 dp gap + 68 dp bar + 10 dp breathing room. */
internal val FloatingBarClearance = 96.dp

/**
 * The phone bottom bar: a floating pill 12 dp from the sides and 18 dp above the gesture bar. Every tab shows its duotone
 * icon; only the selected one shows its label, in a filled pill. TalkBack reads each item as a tab with its name.
 */
@Composable
internal fun FloatingNavBar(selected: Tab?, onSelect: (Tab) -> Unit, modifier: Modifier = Modifier) {
    FloatingPill(
        modifier
            .navigationBarsPadding()
            .padding(start = BAR_SIDE, end = BAR_SIDE, bottom = 18.dp)
            .selectableGroup(),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Tab.entries.forEach { t ->
                val on = t == selected
                // The selected item takes what is left after the four 48 dp tabs; its label shrinks (then, as a last
                // resort, ends in an ellipsis) instead of pushing the other tabs out of the bar.
                NavPillItem(t, on, onClick = { onSelect(t) }, modifier = if (on) Modifier.weight(1f, fill = false) else Modifier)
            }
        }
    }
}

@Composable
internal fun NavPillItem(tab: Tab, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val s = MaterialTheme.colorScheme
    val dark = s.isDark()
    val pill = if (dark) s.primary else s.inverseSurface
    val onPill = if (dark) s.onPrimary else s.inverseOnSurface
    val bg by animateColorAsState(if (selected) pill else pill.copy(alpha = 0f), tween(FADE_MS), label = "navPill")
    val fg by animateColorAsState(if (selected) onPill else s.onSurfaceVariant, tween(FADE_MS), label = "navContent")
    val padding by animateDpAsState(if (selected) SELECTED_PAD else UNSELECTED_PAD, tween(MOVE_MS, easing = OdinEmphasizedEasing), label = "navPadding")
    val name = stringResource(tab.label)
    Row(
        modifier
            .height(52.dp)
            .clip(CircleShape)
            .background(bg)
            .selectable(selected = selected, onClick = onClick, role = Role.Tab)
            .semantics { contentDescription = name }
            .padding(horizontal = padding),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(tab.icon, contentDescription = null, tint = fg, modifier = Modifier.size(28.dp))
        AnimatedVisibility(
            visible = selected,
            enter = expandHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing), expandFrom = Alignment.Start) + fadeIn(tween(FADE_MS)),
            exit = shrinkHorizontally(tween(MOVE_MS, easing = OdinEmphasizedEasing), shrinkTowards = Alignment.Start) + fadeOut(tween(FADE_MS)),
        ) {
            // Large-font users get a larger label, capped at 1.15x so "Customers" still fits beside four tabs.
            val d = LocalDensity.current
            CompositionLocalProvider(LocalDensity provides Density(d.density, d.fontScale.coerceAtMost(MAX_LABEL_FONT_SCALE))) {
                Text(
                    name,
                    style = MaterialTheme.typography.labelLarge.copy(fontSize = LABEL_SIZE),
                    color = fg,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    autoSize = TextAutoSize.StepBased(minFontSize = 12.sp, maxFontSize = LABEL_SIZE),
                    // The item's content description already says the name.
                    modifier = Modifier.padding(start = LABEL_GAP).clearAndSetSemantics {},
                )
            }
        }
    }
}

@Preview(name = "Bottom bar, 360 dp", widthDp = 360, showBackground = true)
@Composable
private fun FloatingNavBar360Preview() {
    AppTheme(darkTheme = true) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            FloatingNavBar(selected = Tab.Customers, onSelect = {})
        }
    }
}

@Preview(name = "Bottom bar, 360 dp, light, font 1.3", widthDp = 360, fontScale = 1.3f, showBackground = true)
@Composable
private fun FloatingNavBar360LargeFontPreview() {
    AppTheme(darkTheme = false) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            FloatingNavBar(selected = Tab.Customers, onSelect = {})
        }
    }
}

package ke.co.ftw.ftnadmin.ui.designsystem.component

import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import android.app.KeyguardManager
import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Button
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ke.co.ftw.ftnadmin.AppContainer
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import ke.co.ftw.ftnadmin.ui.designsystem.theme.GeistMono

val LocalContainer = compositionLocalOf<AppContainer> { error("AppContainer not provided") }

/** Keeps FLAG_SECURE on while this screen is shown, whatever the user setting says. */
@Composable
fun SecureScreen() {
    val security = LocalContainer.current.windowSecurity
    DisposableEffect(security) {
        security.acquire()
        onDispose { security.release() }
    }
}

/** Expressive indeterminate indicator for loading states. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun LoadingSpinner(modifier: Modifier = Modifier) {
    LoadingIndicator(modifier)
}

@Composable
fun CenteredLoading(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) { LoadingSpinner() }
}

@Composable
fun ErrorState(message: String, onRetry: (() -> Unit)?, modifier: Modifier = Modifier) {
    Column(
        modifier.fillMaxSize().padding(24.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            message,
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
        )
        if (onRetry != null) {
            Button(onClick = onRetry, modifier = Modifier.padding(top = 16.dp)) { Text(stringResource(R.string.action_try_again)) }
        }
    }
}

/** Padding inside every card (A4 of the UI audit): one value app-wide. */
val CardPadding = 16.dp

/** Gap between cards and rows in every list. */
val ListGap = 12.dp

/**
 * Empty state of a list or screen: a soft tinted duotone [icon] over the [message] (and an optional [body]). Inside a lazy
 * list it takes its natural height; as a whole screen it centres in the space it is given.
 */
@Composable
fun EmptyState(message: String, modifier: Modifier = Modifier, body: String? = null, icon: ImageVector = OdinIcons.Inbox) {
    Box(modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
            TintedIcon(icon, MaterialTheme.colorScheme.primary, size = 56.dp, iconSize = 28.dp)
            Text(
                message,
                style = if (body != null) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
                color = if (body != null) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
            )
            if (body != null) {
                Text(body, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
            }
        }
    }
}

/** A loose section header between cards (the overline style of the mock-ups), read as a heading by TalkBack. */
@Composable
fun SectionHeader(text: String, modifier: Modifier = Modifier) {
    OverlineLabel(text, modifier.padding(start = 4.dp, top = 8.dp).semantics { heading() })
}

/**
 * A card with a title and its content, [CardPadding] inside. A fixed section name is the overline label; pass
 * [overline] false when the title is data (a name, a serial) so it keeps its case, and [mono] for identifiers.
 */
@Composable
fun SectionCard(
    title: String,
    modifier: Modifier = Modifier,
    overline: Boolean = true,
    mono: Boolean = false,
    content: @Composable () -> Unit,
) {
    Card(modifier = modifier.fillMaxWidth()) {
        Column(Modifier.padding(CardPadding), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            val head = Modifier.semantics { heading() }
            when {
                // Fixed section names read as the overline label; data titles (names, serials) keep their own case.
                overline -> OverlineLabel(title, head, maxLines = 2)
                mono -> MonoText(title, head, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
                else -> Text(title, head, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurface)
            }
            content()
        }
    }
}

/** Machine identifiers (MAC, serial, IP, account or receipt code) in the mono face. Never ellipsised: a long value wraps. */
@Composable
fun MonoText(
    text: String,
    modifier: Modifier = Modifier,
    style: TextStyle = MaterialTheme.typography.bodyMedium,
    color: Color = Color.Unspecified,
    textAlign: TextAlign? = null,
) {
    Text(text, modifier = modifier, style = style.copy(fontFamily = GeistMono), color = color, textAlign = textAlign)
}

/** Label on the left, value on the right. [mono] sets the value in the mono face (MACs, serials, IPs, codes); it wraps, never cuts. */
@Composable
fun LabeledValue(label: String, value: String, modifier: Modifier = Modifier, mono: Boolean = false) {
    Row(modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(0.45f, fill = false))
        val shown = value.ifBlank { "-" }
        val valueModifier = Modifier.weight(0.55f).padding(start = 16.dp)
        if (mono) {
            MonoText(shown, valueModifier, color = MaterialTheme.colorScheme.onSurface, textAlign = TextAlign.End)
        } else {
            Text(
                shown,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.End,
                modifier = valueModifier,
            )
        }
    }
}

enum class Tone { Neutral, Good, Warn, Bad }

/** Text colour of a [Tone]: the status colour itself, as in the mock-up pills. */
@Composable
fun Tone.color(): Color = when (this) {
    Tone.Good -> AppTheme.extended.success
    Tone.Warn -> AppTheme.extended.warning
    Tone.Bad -> MaterialTheme.colorScheme.error
    Tone.Neutral -> MaterialTheme.colorScheme.onSurfaceVariant
}

/**
 * Status pill: the tone's colour on a faint tint of it, with a leading dot. The text wraps to two lines and then ends in an
 * ellipsis; it is never cut flat. The tone is also in the text (callers pass words such as "Online"), so colour is not the
 * only signal.
 */
@Composable
fun StatusChip(text: String, tone: Tone, modifier: Modifier = Modifier) {
    val fg = tone.color()
    val tint = if (MaterialTheme.colorScheme.isDark()) 0.14f else 0.10f
    // The neutral tone's muted grey is too light on its own tint over the light page (4.3:1); its text uses onSurface.
    val ink = if (tone == Tone.Neutral) MaterialTheme.colorScheme.onSurface else fg
    Row(
        modifier
            .background(fg.copy(alpha = tint), CircleShape)
            .padding(horizontal = 10.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(Modifier.size(6.dp).background(fg, CircleShape))
        Text(
            text,
            style = MaterialTheme.typography.labelMedium,
            color = ink,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** Small overline label: 11 sp, upper case, letter-spaced, muted (stat tiles, card headings). */
@Composable
fun OverlineLabel(text: String, modifier: Modifier = Modifier, maxLines: Int = 1) {
    // Upper-cased in the app's current locale, read from the configuration so a locale change recomposes.
    val locale = LocalConfiguration.current.locales[0]
    Text(
        text.uppercase(locale),
        // TalkBack reads the original case, so it does not spell out the capitals letter by letter.
        modifier = modifier.semantics { contentDescription = text },
        style = MaterialTheme.typography.labelSmall.copy(letterSpacing = 1.sp),
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        maxLines = maxLines,
        overflow = TextOverflow.Ellipsis,
    )
}

/** Selected pill colours of the design (bottom bar and chips): primary in dark, the ink inverse surface in light. */
@Composable
fun selectedPillColors(): Pair<Color, Color> {
    val s = MaterialTheme.colorScheme
    return if (s.isDark()) s.primary to s.onPrimary else s.inverseSurface to s.inverseOnSurface
}

/**
 * Filter chip as a fully round pill. Unselected chips use the highest container tone and a 1 dp `outline` border, drawn by
 * the chip itself around the 38 dp pill (not the 48 dp touch box): at least 3:1 against the page, cards and sheets in both
 * themes (light 3.5:1 on the page, 3.8:1 on white; dark 4.1:1 on the page, 3.7:1 on cards). The selected chip is filled
 * with [selectedPillColors]. The soft card edge ([cardEdges]) is for cards, tiles and the search pill only.
 */
@Composable
fun PillChip(
    selected: Boolean,
    onClick: () -> Unit,
    label: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    leadingIcon: (@Composable () -> Unit)? = null,
    trailingIcon: (@Composable () -> Unit)? = null,
    role: Role? = null,
) {
    val s = MaterialTheme.colorScheme
    val (on, onOn) = selectedPillColors()
    if (role != null) {
        // One choice of an exclusive set (tabs, a period, one of two modes): selected/unselected with the given role
        // (Tab or RadioButton) instead of the filter chip's checkbox semantics. Looks the same as the filter chip.
        androidx.compose.material3.Surface(
            selected = selected,
            onClick = onClick,
            modifier = modifier.heightIn(min = 38.dp).semantics { this.role = role },
            enabled = enabled,
            shape = CircleShape,
            color = if (selected) on else s.surfaceContainerHighest,
            contentColor = if (selected) onOn else s.onSurface,
            border = if (selected) null else androidx.compose.foundation.BorderStroke(1.dp, s.outline),
        ) {
            Row(
                Modifier.heightIn(min = 38.dp).padding(horizontal = 12.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                leadingIcon?.invoke()
                androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalTextStyle provides MaterialTheme.typography.labelLarge) { label() }
                trailingIcon?.invoke()
            }
        }
        return
    }
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = label,
        modifier = modifier.heightIn(min = 38.dp),
        enabled = enabled,
        leadingIcon = leadingIcon,
        trailingIcon = trailingIcon,
        shape = CircleShape,
        colors = FilterChipDefaults.filterChipColors(
            containerColor = s.surfaceContainerHighest,
            labelColor = s.onSurface,
            iconColor = s.onSurfaceVariant,
            selectedContainerColor = on,
            selectedLabelColor = onOn,
            selectedLeadingIconColor = onOn,
            selectedTrailingIconColor = onOn,
        ),
        border = FilterChipDefaults.filterChipBorder(
            enabled = enabled,
            selected = selected,
            borderColor = s.outline,
            selectedBorderColor = Color.Transparent,
        ),
    )
}

fun Context.isDeviceSecure(): Boolean = getSystemService(KeyguardManager::class.java)?.isDeviceSecure == true

/**
 * Top bar of the detail screens: the floating pill header with the back button on the left (or the brand mark when there is
 * no [onBack]), the title centred, and [actions] plus the optional settings shortcut on the right.
 */
@Composable
fun AppTopBar(
    title: String,
    onSettings: (() -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    actions: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit = {},
) {
    PillTopBar(
        center = { PillTitle(title) },
        navigation = { if (onBack != null) PillBackButton(onBack) else BrandMark() },
        actions = {
            actions()
            if (onSettings != null) {
                PillIconButton(onClick = onSettings) {
                    androidx.compose.material3.Icon(OdinIcons.Sliders, contentDescription = stringResource(R.string.action_settings))
                }
            }
        },
    )
}

/** Label for a chip: always one line, so a chip never wraps letter by letter in a tight row. */
@Composable
fun ChipLabel(text: String) {
    Text(text, maxLines = 1, softWrap = false, overflow = TextOverflow.Ellipsis)
}

/** Horizontally scrollable chip row. Chips keep their natural width and never shrink. */
@Composable
fun ChipRow(
    modifier: Modifier = Modifier,
    horizontalPadding: androidx.compose.ui.unit.Dp = 16.dp,
    exclusive: Boolean = false,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    Row(
        // An exclusive row (tabs, one period) is a selectable group, so TalkBack reads "n of m".
        (if (exclusive) modifier.selectableGroup() else modifier).fillMaxWidth()
            .horizontalScroll(androidx.compose.foundation.rememberScrollState())
            .padding(horizontal = horizontalPadding),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
        content = content,
    )
}

/** A destructive or negative action (suspend, block, reject, unlink, dismiss, remove): outlined, with error-coloured content. */
@Composable
fun DangerButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    androidx.compose.material3.OutlinedButton(
        onClick = onClick,
        modifier = modifier,
        enabled = enabled,
        colors = androidx.compose.material3.ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
        content = content,
    )
}

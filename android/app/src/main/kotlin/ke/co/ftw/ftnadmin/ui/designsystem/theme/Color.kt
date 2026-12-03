package ke.co.ftw.ftnadmin.ui.designsystem.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color

/** A named light/dark colour pair plus the status colours Material 3 does not define. */
@Immutable
data class Brand(
    val name: String,
    val light: ColorScheme,
    val dark: ColorScheme,
    val extended: ExtendedColors,
    val extendedDark: ExtendedColors,
)

@Immutable
data class ExtendedColors(
    val success: Color,
    val onSuccess: Color,
    val successContainer: Color,
    val onSuccessContainer: Color,
    val warning: Color,
    val onWarning: Color,
    val warningContainer: Color,
    val onWarningContainer: Color,
    /** Gold fill for warning chips and icons; always paired with [onWarningFill] and a label. */
    val warningFill: Color,
    val onWarningFill: Color,
    /** 1 dp edge of cards, unselected chips, the search field and stat tiles (see ui/common/OdinCard.kt). */
    val cardOutline: Color,
    /** Top-edge highlight blended into the card outline (dark only; transparent in light). */
    val cardHighlight: Color,
    /** Tint of the card shadow (the ink colour in light, black in dark). */
    val cardShadow: Color,
    /** Recessed well inside a card (chart panels, the switch track on a card): the mock-up's INSET tone. */
    val inset: Color,
    /** Living brand mark (ui/common/OdinLiveMark.kt, web tokens.css .brandlogo): the bolt, its flash glow, the city lights. */
    val markBolt: Color = Color(0xFFF4B43A),
    val markBoltGlow: Color = Color(0xFFFFD06E),
    val markCity: Color = Color(0xFFFFF3C2),
    val markCityHome: Color = Color(0xFFFFD46B),
    val markCityEdge: Color = Color(0x8C06262A),
)

/**
 * Odin Connect palette (android/design/mock_gen.py `theme()`): deep teal-ink surfaces, the globe's teal and the
 * thunderbolt's gold. Screens never use these directly; they read the [ColorScheme] roles mapped below.
 */
object OdinColors {
    val Teal = Color(0xFF5CC8C2)
    // Darkened from the mock-up's #1B8380 / #A86B00 so primary text on the page and white on gold reach 4.5:1.
    val TealDeep = Color(0xFF187C79)
    val Gold = Color(0xFFF4B43A)
    val GoldDeep = Color(0xFFA46800)
    val Ink = Color(0xFF0E2A30)
    val Night = Color(0xFF0A1316)
}

/** Fixed brand scheme: dynamic colour stays off unless the user turns it on in Settings. */
val OdinConnectBrand = Brand(
    name = "Odin Connect",
    light = lightColorScheme(
        primary = OdinColors.TealDeep,
        onPrimary = Color(0xFFFFFFFF),
        primaryContainer = Color(0xFFCDEDEB),
        onPrimaryContainer = Color(0xFF00302E),
        secondary = OdinColors.GoldDeep,
        onSecondary = Color(0xFFFFFFFF),
        secondaryContainer = Color(0xFFFFE3B0),
        onSecondaryContainer = Color(0xFF2B1A00),
        tertiary = Color(0xFF2D5FA0),
        onTertiary = Color(0xFFFFFFFF),
        tertiaryContainer = Color(0xFFDCE8FA),
        onTertiaryContainer = Color(0xFF0B2A5E),
        error = Color(0xFFB3382A),
        onError = Color(0xFFFFFFFF),
        errorContainer = Color(0xFFFFE1DB),
        onErrorContainer = Color(0xFF5C1209),
        background = Color(0xFFF2F6F6),
        onBackground = OdinColors.Ink,
        surface = Color(0xFFF2F6F6),
        onSurface = OdinColors.Ink,
        surfaceVariant = Color(0xFFE8F0F0),
        onSurfaceVariant = Color(0xFF567075),
        surfaceTint = OdinColors.TealDeep,
        surfaceDim = Color(0xFFDCE4E4),
        surfaceBright = Color(0xFFF8FBFB),
        surfaceContainerLowest = Color(0xFFFFFFFF),
        surfaceContainerLow = Color(0xFFFFFFFF),
        surfaceContainer = Color(0xFFFFFFFF),
        surfaceContainerHigh = Color(0xFFEEF4F4),
        surfaceContainerHighest = Color(0xFFE8F0F0),
        outline = Color(0xFF6F878B),
        outlineVariant = Color(0xFFD3DFDF),
        inverseSurface = OdinColors.Ink,
        inverseOnSurface = Color(0xFFFFFFFF),
        inversePrimary = OdinColors.Teal,
        scrim = Color(0xFF000000),
    ),
    dark = darkColorScheme(
        primary = OdinColors.Teal,
        onPrimary = Color(0xFF06282A),
        primaryContainer = Color(0xFF134447),
        onPrimaryContainer = Color(0xFFBFEDEA),
        secondary = OdinColors.Gold,
        onSecondary = Color(0xFF3A2700),
        secondaryContainer = Color(0xFF4A3510),
        onSecondaryContainer = Color(0xFFFFE0A8),
        tertiary = Color(0xFF8EC5FF),
        onTertiary = Color(0xFF00315B),
        tertiaryContainer = Color(0xFF133A5A),
        onTertiaryContainer = Color(0xFFD2E6FF),
        error = Color(0xFFFF8A7A),
        onError = Color(0xFF4A0D06),
        errorContainer = Color(0xFF4A1C17),
        onErrorContainer = Color(0xFFFFDAD4),
        background = OdinColors.Night,
        onBackground = Color(0xFFEAF3F2),
        surface = OdinColors.Night,
        onSurface = Color(0xFFEAF3F2),
        surfaceVariant = Color(0xFF172A2F),
        onSurfaceVariant = Color(0xFF8CA5A8),
        surfaceTint = OdinColors.Teal,
        surfaceDim = OdinColors.Night,
        surfaceBright = Color(0xFF22363B),
        surfaceContainerLowest = Color(0xFF060E10),
        surfaceContainerLow = Color(0xFF111D21),
        surfaceContainer = Color(0xFF111D21),
        surfaceContainerHigh = Color(0xFF172A2F),
        surfaceContainerHighest = Color(0xFF1A2D32),
        outline = Color(0xFF5F7A7E),
        outlineVariant = Color(0xFF22383D),
        inverseSurface = Color(0xFFEAF3F2),
        inverseOnSurface = OdinColors.Ink,
        inversePrimary = OdinColors.TealDeep,
        scrim = Color(0xFF000000),
    ),
    extended = ExtendedColors(
        // Darkened from #1B7A4B so the success pill (tinted on the page colour) keeps 4.5:1.
        success = Color(0xFF187346),
        onSuccess = Color(0xFFFFFFFF),
        successContainer = Color(0xFFDDEFE5),
        onSuccessContainer = Color(0xFF0B3D24),
        // Darker than the brand gold so warning text keeps 4.5:1 on white cards.
        warning = Color(0xFF8A5A00),
        onWarning = Color(0xFFFFFFFF),
        warningContainer = Color(0xFFFCEBC8),
        onWarningContainer = Color(0xFF3D2700),
        warningFill = Color(0xFFE39A14),
        onWarningFill = Color(0xFF2B1A00),
        // Ink at 6 %: a hairline that separates white cards from the #F2F6F6 page, with the shadow.
        cardOutline = Color(0x0F0E2A30),
        cardHighlight = Color(0x00FFFFFF),
        cardShadow = OdinColors.Ink,
        inset = Color(0xFFEEF3F3),
        // The web logo's bolt gold (#F0AA2A) on the light page; the rest of the mark colours are the defaults.
        markBolt = Color(0xFFF0AA2A),
    ),
    extendedDark = ExtendedColors(
        success = Color(0xFF5BD69B),
        onSuccess = Color(0xFF04301C),
        successContainer = Color(0xFF163A2C),
        onSuccessContainer = Color(0xFFA6F0C9),
        warning = OdinColors.Gold,
        onWarning = Color(0xFF3A2700),
        warningContainer = Color(0xFF3E3115),
        onWarningContainer = Color(0xFFFFE0A8),
        warningFill = OdinColors.Gold,
        onWarningFill = Color(0xFF3A2700),
        // Teal-tinted light #8CC8C8 at 16 %: shadows barely show on dark, so the outline carries the edge.
        cardOutline = Color(0x298CC8C8),
        // White at 7 %, as the mock-up's inset top highlight.
        cardHighlight = Color(0x12FFFFFF),
        cardShadow = Color(0xFF000000),
        inset = Color(0xFF0C171A),
    ),
)

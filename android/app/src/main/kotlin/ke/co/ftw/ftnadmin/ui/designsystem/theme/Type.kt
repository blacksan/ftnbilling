package ke.co.ftw.ftnadmin.ui.designsystem.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.ExperimentalTextApi
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import ke.co.ftw.ftnadmin.R

/** Outfit and Geist Mono (both SIL OFL 1.1) variable fonts in res/font; minSdk 26 supports variable axes. */
@OptIn(ExperimentalTextApi::class)
private fun variable(res: Int, weight: FontWeight) =
    Font(res, weight, variationSettings = FontVariation.Settings(FontVariation.weight(weight.weight)))

/** Brand sans: every UI text. */
val Outfit = FontFamily(
    listOf(FontWeight.Light, FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold, FontWeight.Bold, FontWeight.ExtraBold)
        .map { variable(R.font.outfit_variable, it) },
)

/** Machine identifiers only: MAC, IP, receipt codes. */
val GeistMono = FontFamily(
    listOf(FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold)
        .map { variable(R.font.geist_mono_variable, it) },
)

/** Tabular figures so amounts and counts line up. */
private const val Tnum = "tnum"

private fun style(size: Int, line: Int, weight: FontWeight, tracking: Double = 0.0) = TextStyle(
    fontFamily = Outfit,
    fontWeight = weight,
    fontSize = size.sp,
    lineHeight = line.sp,
    letterSpacing = tracking.sp,
    fontFeatureSettings = Tnum,
)

/** Mock-up scale (11/12/13/14/15/16/18/24/28/44) mapped onto the M3 roles. */
val AppTypography = Typography(
    displayLarge = style(44, 48, FontWeight.SemiBold, -0.9),
    displayMedium = style(40, 44, FontWeight.SemiBold, -0.8),
    displaySmall = style(30, 36, FontWeight.SemiBold, -0.3),
    headlineLarge = style(28, 34, FontWeight.SemiBold, -0.3),
    headlineMedium = style(26, 32, FontWeight.SemiBold, -0.2),
    headlineSmall = style(24, 30, FontWeight.SemiBold, -0.2),
    titleLarge = style(20, 26, FontWeight.SemiBold),
    titleMedium = style(16, 22, FontWeight.SemiBold),
    titleSmall = style(15, 20, FontWeight.Medium),
    bodyLarge = style(16, 24, FontWeight.Normal),
    bodyMedium = style(14, 20, FontWeight.Normal),
    bodySmall = style(13, 18, FontWeight.Normal),
    labelLarge = style(15, 20, FontWeight.SemiBold),
    labelMedium = style(12, 16, FontWeight.SemiBold),
    labelSmall = style(11, 16, FontWeight.SemiBold, 0.5),
)

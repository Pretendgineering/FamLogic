package org.famlogic.core.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.famlogic.core.design.Tokens

/** The colours of one theme and scheme, by the token names in contracts/design/tokens.yaml. */
@Immutable
class FamColors(private val values: Map<String, Long>) {
    private fun c(name: String) = Color(values.getValue(name))
    val bg get() = c("bg")
    val surface get() = c("surface")
    val surface2 get() = c("surface-2")
    val text get() = c("text")
    val muted get() = c("muted")
    val line get() = c("line")
    val accent get() = c("accent")
    val onAccent get() = c("on-accent")
    val accentSoft get() = c("accent-soft")
    val secondary get() = c("secondary")
    val danger get() = c("danger")
    val onDanger get() = c("on-danger")
    val sos get() = c("sos")
    val onSos get() = c("on-sos")
}

/** Sizes for the viewing mode. Fonts are in sp so the device's own font size still applies. */
@Immutable
class FamSizes(private val values: Map<String, Int>) {
    val controlMin: Dp = values.getValue("control-min").dp
    val fontTitle: TextUnit = values.getValue("font-title").sp
    val fontCard: TextUnit = values.getValue("font-card").sp
    val fontBody: TextUnit = values.getValue("font-body").sp
    val fontHint: TextUnit = values.getValue("font-hint").sp
}

private val LocalColors = staticCompositionLocalOf { FamColors(Tokens.themes.getValue(UiPrefs.DEFAULT_THEME).getValue("light")) }
private val LocalDark = staticCompositionLocalOf { false }
private val LocalSizes = staticCompositionLocalOf { FamSizes(Tokens.modes.getValue("standard")) }

/** Read the current look. Screens use these and never hard-code a colour, size or gap. */
object Fam {
    val colors: FamColors @Composable @ReadOnlyComposable get() = LocalColors.current
    val sizes: FamSizes @Composable @ReadOnlyComposable get() = LocalSizes.current

    /** A calendar's colour by its palette name, for the scheme showing now. Unknown names are gray. */
    @Composable
    fun eventColor(name: String): Color {
        val scheme = if (LocalDark.current) "dark" else "light"
        val set = Tokens.eventColors[name] ?: Tokens.eventColors.getValue("gray")
        return Color(set.getValue(scheme))
    }

    /** Spacing steps 1 to 5 (4, 8, 12, 16, 24 dp). */
    fun space(step: Int): Dp = Tokens.space.getValue(step).dp

    /** Corner radius by name: badge, field, card, tile, button. */
    fun radius(name: String): Dp = Tokens.radius.getValue(name).dp

    val serif = FontFamily.Serif
    val sans = FamSans
}

private val FamSans = FontFamily.SansSerif

/** Whether this choice of Colors shows the dark scheme right now. */
fun SchemePref.isDark(systemDark: Boolean): Boolean = when (this) {
    SchemePref.Dark -> true
    SchemePref.Light -> false
    SchemePref.System -> systemDark
}

@Composable
fun FamTheme(prefs: UiPrefs, systemDark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val scheme = if (prefs.scheme.isDark(systemDark)) "dark" else "light"
    val colors = FamColors(Tokens.themes.getValue(prefs.theme).getValue(scheme))
    val sizes = FamSizes(Tokens.modes.getValue(prefs.mode.id))
    CompositionLocalProvider(LocalColors provides colors, LocalSizes provides sizes, LocalDark provides (scheme == "dark")) { content() }
}

/** Text in the design system's own styles. */
@Composable
fun FamText(
    text: String,
    modifier: androidx.compose.ui.Modifier = androidx.compose.ui.Modifier,
    style: FamTextStyle = FamTextStyle.Body,
    color: Color = Fam.colors.text,
    weight: FontWeight? = null,
    maxLines: Int = Int.MAX_VALUE,
    softWrap: Boolean = true,
    textAlign: androidx.compose.ui.text.style.TextAlign? = null,
    textDecoration: androidx.compose.ui.text.style.TextDecoration? = null,
) {
    BasicText(
        text = if (style == FamTextStyle.Section) text.uppercase() else text,
        modifier = modifier,
        maxLines = maxLines,
        softWrap = softWrap,
        style = style.resolve(color, weight).let { it.copy(textAlign = textAlign ?: it.textAlign, textDecoration = textDecoration ?: it.textDecoration) },
    )
}

/** Section is the small uppercase label that heads a group inside a page: hint size, bold, spaced, muted. */
enum class FamTextStyle { Title, Card, Body, Hint, Section, Head }

@Composable
private fun FamTextStyle.resolve(color: Color, weight: FontWeight?): TextStyle {
    val s = Fam.sizes
    return when (this) {
        FamTextStyle.Title -> TextStyle(color = color, fontSize = s.fontTitle, fontFamily = Fam.serif, fontWeight = weight ?: FontWeight.Bold)
        FamTextStyle.Card -> TextStyle(color = color, fontSize = s.fontCard, fontFamily = Fam.serif, fontWeight = weight ?: FontWeight.Bold)
        FamTextStyle.Body -> TextStyle(color = color, fontSize = s.fontBody, fontFamily = Fam.sans, fontWeight = weight)
        FamTextStyle.Hint -> TextStyle(color = color, fontSize = s.fontHint, fontFamily = Fam.sans, fontWeight = weight)
        // Head: a tile or section name, in the serif at body size.
        FamTextStyle.Head -> TextStyle(color = color, fontSize = s.fontBody, fontFamily = Fam.serif, fontWeight = weight ?: FontWeight.Bold)
        FamTextStyle.Section -> TextStyle(color = color, fontSize = s.fontHint, fontFamily = Fam.sans, fontWeight = weight ?: FontWeight.Bold, letterSpacing = 1.sp)
    }
}

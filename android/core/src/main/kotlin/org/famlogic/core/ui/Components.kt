package org.famlogic.core.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.text.TextStyle

enum class ButtonKind { Primary, Secondary, Danger, Tonal, Link }

/**
 * A dashed edge marks something that cannot be used right now, so the state never rests on colour or fading alone.
 */
private fun Modifier.edge(width: Float, color: Color, radius: Float, dashed: Boolean) = drawBehind {
    val w = width.dp.toPx()
    val inset = w / 2
    drawRoundRect(
        color = color,
        topLeft = Offset(inset, inset),
        size = Size(size.width - w, size.height - w),
        cornerRadius = CornerRadius((radius.dp.toPx() - inset).coerceAtLeast(0f)),
        style = Stroke(width = w, pathEffect = if (dashed) PathEffect.dashPathEffect(floatArrayOf(w * 3, w * 2)) else null),
    )
}

/** The same button as the web client: rounded all the way, at least the viewing mode's control size. */
@Composable
fun FamButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    kind: ButtonKind = ButtonKind.Primary,
    enabled: Boolean = true,
    busy: Boolean = false,
) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("button"))
    val (bg, fg, edge) = when (kind) {
        ButtonKind.Primary -> Triple(c.accent, c.onAccent, c.accent)
        ButtonKind.Secondary -> Triple(Color.Transparent, c.accent, c.accent)
        ButtonKind.Danger -> Triple(c.danger, c.onDanger, c.danger)
        // Tonal: the soft accent fill, no edge. Link: quiet text only.
        ButtonKind.Tonal -> Triple(c.accentSoft, c.text, Color.Transparent)
        ButtonKind.Link -> Triple(Color.Transparent, c.accent, Color.Transparent)
    }
    val live = enabled && !busy
    Box(
        modifier = modifier
            .defaultMinSize(minWidth = Fam.sizes.controlMin, minHeight = Fam.sizes.controlMin)
            .alpha(if (live) 1f else 0.55f)
            .background(bg, shape)
            .then(if (edge == Color.Transparent && live) Modifier else Modifier.edge(2f, if (edge == Color.Transparent) c.line else edge, 999f, dashed = !live))
            .semantics {
                role = Role.Button
                if (busy) stateDescription = "Working"
                if (!live) disabled()
            }
            .clickable(enabled = live, onClick = onClick, role = Role.Button, interactionSource = remember { MutableInteractionSource() }, indication = null)
            .padding(horizontal = Fam.space(5), vertical = Fam.space(2)),
        contentAlignment = Alignment.Center,
    ) {
        FamText(if (busy) "$label…" else label, style = FamTextStyle.Body, color = fg, weight = FontWeight.SemiBold, textDecoration = if (kind == ButtonKind.Link) androidx.compose.ui.text.style.TextDecoration.Underline else null)
    }
}

/** A labelled text box with the label above it and a plain error below. */
@Composable
fun FamField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    password: Boolean = false,
    error: String = "",
    keyboardType: KeyboardType = KeyboardType.Text,
    placeholder: String = "",
    singleLine: Boolean = true,
) {
    val c = Fam.colors
    val s = Fam.sizes
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText(label, weight = FontWeight.SemiBold)
        val shape = RoundedCornerShape(Fam.radius("field"))
        var focused by remember { mutableStateOf(false) }
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = singleLine,
            minLines = if (singleLine) 1 else 3,
            textStyle = TextStyle(color = c.text, fontSize = s.fontBody, fontFamily = Fam.sans),
            cursorBrush = SolidColor(c.accent),
            visualTransformation = if (password) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(keyboardType = if (password) KeyboardType.Password else keyboardType),
            modifier = Modifier
                .fillMaxWidth()
                .onFocusChanged { focused = it.isFocused }
                .semantics {
                    contentDescription = label
                    if (error.isNotEmpty()) error(error)
                },
            decorationBox = { inner ->
                Box(
                    Modifier
                        .fillMaxWidth()
                        .defaultMinSize(minHeight = s.controlMin)
                        .background(c.surface2, shape)
                        .then(if (error.isNotEmpty()) Modifier.edge(2f, c.danger, 12f, dashed = true) else if (focused) Modifier.edge(2f, c.accent, 12f, dashed = false) else Modifier)
                        .padding(horizontal = Fam.space(3), vertical = if (singleLine) 0.dp else Fam.space(2)),
                    contentAlignment = if (singleLine) Alignment.CenterStart else Alignment.TopStart,
                ) {
                    if (value.isEmpty() && placeholder.isNotEmpty()) FamText(placeholder, color = c.muted)
                    inner()
                }
            },
        )
        if (error.isNotEmpty()) FamText(error, style = FamTextStyle.Hint, color = c.danger, weight = FontWeight.SemiBold)
    }
}

/** A card: the surface every group of related content sits on. */
@Composable
fun FamCard(modifier: Modifier = Modifier, title: String? = null, content: @Composable () -> Unit) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("card"))
    Column(
        modifier = modifier
            .fillMaxWidth()
            .shadow(1.dp, shape, clip = false)
            .background(c.surface, shape)
            .border(BorderStroke(1.dp, c.line), shape)
            .padding(Fam.space(5)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(3)),
    ) {
        if (title != null) FamText(title, style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        content()
    }
}

enum class BannerKind { Info, Warn, Error, Success }

private fun BannerKind.iconPaths(): List<String> = when (this) {
    BannerKind.Info -> listOf("M21 12a9 9 0 1 1-18 0a9 9 0 0 1 18 0Z", "M12 11v6m0-9v1")
    BannerKind.Warn -> listOf("M12 3 2 21h20L12 3Zm0 6v5m0 3v1")
    BannerKind.Error -> listOf("M8 3h8l5 5v8l-5 5H8l-5-5V8l5-5Zm1 6 6 6m0-6-6 6")
    BannerKind.Success -> listOf("M21 12a9 9 0 1 1-18 0a9 9 0 0 1 18 0Z", "m8 12 3 3 5-6")
}

/** Each kind has its own icon shape (the same ones as the web), so a state never rests on colour alone. */
@Composable
fun FamBanner(kind: BannerKind, text: String, modifier: Modifier = Modifier) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("field"))
    val edge = when (kind) {
        BannerKind.Info -> c.line
        BannerKind.Warn -> c.secondary
        BannerKind.Error -> c.danger
        BannerKind.Success -> c.accent
    }
    val paths = remember(kind) { kind.iconPaths().map { PathParser().parsePathString(it).toPath() } }
    Row(
        modifier = modifier
            .fillMaxWidth()
            .background(c.surface2, shape)
            .border(BorderStroke(2.dp, edge), shape)
            .padding(horizontal = Fam.space(4), vertical = Fam.space(3))
            .semantics { liveRegion = if (kind == BannerKind.Error) LiveRegionMode.Assertive else LiveRegionMode.Polite },
        horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
    ) {
        val iconSize = with(androidx.compose.ui.platform.LocalDensity.current) { (Fam.sizes.fontBody.toDp() * 1.5f) }
        val text0 = c.text
        Canvas(Modifier.size(iconSize)) {
            val scale = size.width / 24f
            withTransform({ scale(scale, scale, pivot = Offset.Zero) }) {
                for (p in paths) drawPath(p, text0, style = Stroke(2f, cap = StrokeCap.Round, join = StrokeJoin.Round))
            }
        }
        FamText(text, modifier = Modifier.weight(1f))
    }
}

/** True inside a [FamChoiceRow]: short options sit side by side as chips instead of one to a line. */
val LocalCompactChoices = androidx.compose.runtime.compositionLocalOf { false }

/** A wrapping row of short choices (names, numbers, kinds), shown as compact chips, as the web does. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun FamChoiceRow(
    horizontalArrangement: Arrangement.Horizontal = Arrangement.spacedBy(Fam.space(2)),
    verticalArrangement: Arrangement.Vertical = Arrangement.spacedBy(Fam.space(2)),
    content: @Composable androidx.compose.foundation.layout.FlowRowScope.() -> Unit,
) {
    androidx.compose.runtime.CompositionLocalProvider(LocalCompactChoices provides true) {
        androidx.compose.foundation.layout.FlowRow(horizontalArrangement = horizontalArrangement, verticalArrangement = verticalArrangement, content = content)
    }
}

/** A switch with its words beside it, on one line, so the words are as easy to press as the switch. For anything that is on or off. */
@Composable
fun FamCheckLine(checked: Boolean, onChange: (Boolean) -> Unit, label: String, text: String = label, modifier: Modifier = Modifier) {
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamSwitch(checked, onChange, label)
        FamText(text, modifier = Modifier.weight(1f))
    }
}

/** A pill switch for anything on or off: the second colour when on, with the thumb to the right so it never rests on colour alone. */
@Composable
fun FamSwitch(checked: Boolean, onChange: (Boolean) -> Unit, label: String, modifier: Modifier = Modifier, enabled: Boolean = true) {
    val c = Fam.colors
    Box(
        modifier
            .defaultMinSize(Fam.sizes.controlMin + 8.dp, Fam.sizes.controlMin)
            .semantics { contentDescription = label; stateDescription = if (checked) "On" else "Off"; if (!enabled) disabled() }
            .clickable(enabled = enabled, role = Role.Switch, onClick = { onChange(!checked) }, interactionSource = remember { MutableInteractionSource() }, indication = null),
        contentAlignment = Alignment.Center,
    ) {
        val track = if (checked) c.secondary else c.surface2
        val edge = if (checked) c.secondary else c.line
        val thumb = if (checked) c.surface else c.muted
        Box(
            Modifier.size(width = 48.dp, height = 28.dp).alpha(if (enabled) 1f else 0.55f).background(track, RoundedCornerShape(999.dp)).border(1.dp, edge, RoundedCornerShape(999.dp)),
            contentAlignment = if (checked) Alignment.CenterEnd else Alignment.CenterStart,
        ) { Box(Modifier.padding(3.dp).size(22.dp).background(thumb, RoundedCornerShape(999.dp))) }
    }
}

/** One option in a short list of choices (a View, a Theme), shown as selected with a tick and an accent edge. */
@Composable
fun FamChoice(
    label: String,
    selected: Boolean,
    onSelect: () -> Unit,
    modifier: Modifier = Modifier,
    hint: String? = null,
    leading: (@Composable () -> Unit)? = null,
) {
    val c = Fam.colors
    val compact = LocalCompactChoices.current && hint == null && leading == null
    // A chip is a pill with a soft outline in the second colour; a chosen one is filled softly. A row choice keeps the tile shape.
    val shape = RoundedCornerShape(if (compact) 999.dp else Fam.radius("tile"))
    Row(
        modifier = modifier
            .then(if (compact) Modifier else Modifier.fillMaxWidth())
            .defaultMinSize(minHeight = Fam.sizes.controlMin)
            .background(if (selected) c.accentSoft else c.surface, shape)
            .edge(if (compact) 1.5f else 2f, if (selected) (if (compact) c.secondary else c.accent) else (if (compact) c.secondary.copy(alpha = .45f) else c.line), if (compact) 999f else 22f, dashed = false)
            .semantics { this.selected = selected }
            .clickable(role = Role.RadioButton, onClick = onSelect, interactionSource = remember { MutableInteractionSource() }, indication = null)
            .padding(horizontal = Fam.space(4), vertical = Fam.space(3)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
    ) {
        if (leading != null) leading()
        if (compact) FamText((if (selected) "\u2713  " else "") + label, weight = FontWeight.Bold)
        else Column(Modifier.weight(1f)) {
            FamText((if (selected) "\u2713  " else "") + label, weight = FontWeight.Bold)
            if (hint != null) FamText(hint, style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

/** A rounded count, as on the groups list. */
@Composable
fun FamBadge(count: Int, modifier: Modifier = Modifier) {
    val c = Fam.colors
    Box(
        modifier = modifier
            .defaultMinSize(minWidth = 24.dp)
            .background(c.accent, RoundedCornerShape(Fam.radius("button")))
            .padding(horizontal = Fam.space(2))
            .semantics { contentDescription = "$count unread" },
        contentAlignment = Alignment.Center,
    ) { FamText(count.toString(), color = c.onAccent, weight = FontWeight.Bold) }
}

/** A still placeholder while something loads. No shimmer: nothing moves. */
@Composable
fun FamSkeleton(lines: Int = 3, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().semantics { contentDescription = "Loading" }, verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        repeat(lines) { i ->
            Box(
                Modifier
                    .fillMaxWidth(if (i == lines - 1) 0.6f else 1f)
                    .defaultMinSize(minHeight = Fam.space(4))
                    .background(Fam.colors.surface2, RoundedCornerShape(Fam.radius("badge"))),
            )
        }
    }
}

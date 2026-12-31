package io.github.pretendgineering.famlogic.launcher

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import androidx.compose.ui.zIndex
import io.github.pretendgineering.famlogic.*

// The buttons down the board's side.

@Composable
internal fun SideButton(label: String, icon: ImageVector, look: Look, height: Dp = 58.dp, compact: Boolean = false, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val tint = if (focused) look.onAccent else look.ink
    // The selected button is drawn above its neighbors, so its ring and grown size are never covered.
    Box(Modifier.zIndex(if (focused) 1f else 0f)) {
        Column(
            Modifier.width(68.dp).height(height).tvFocus(look, look.card, 18.dp, fill = true) { focused = it }.clickable(onClickLabel = label, onClick = onClick),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
        ) {
            Icon(icon, if (compact) label else null, tint = tint, modifier = Modifier.size(24.dp))
            if (!compact) Text(label, color = if (focused) look.onAccent else look.soft, fontSize = 11.sp, maxLines = 1)
        }
        SideBubble(label, focused, look)
    }
}

/** A side button's name, popping out to its left (over everything) while the button is selected. */
@Composable
private fun SideBubble(label: String, shown: Boolean, look: Look) {
    val state = remember { MutableTransitionState(false) }
    // The bubble is a popup (its own window, over everything, the screen saver included), so it hides while
    // the saver is up and comes back for the selected button when the saver ends.
    state.targetState = shown && !TvSaver.on
    if (!state.currentState && !state.targetState && state.isIdle) return
    Popup(popupPositionProvider = LeftOfAnchor, properties = PopupProperties(focusable = false)) {
        AnimatedVisibility(
            state,
            enter = fadeIn(tween(160)) + scaleIn(spring(dampingRatio = .55f, stiffness = Spring.StiffnessMediumLow), initialScale = .6f, transformOrigin = TransformOrigin(1f, .5f)) +
                slideInHorizontally(spring(dampingRatio = .7f, stiffness = Spring.StiffnessMediumLow)) { it / 3 },
            exit = fadeOut(tween(140)) + scaleOut(tween(160), targetScale = .8f, transformOrigin = TransformOrigin(1f, .5f)),
        ) {
            Text(label, Modifier.padding(8.dp).shadow(10.dp, RoundedCornerShape(14.dp)).clip(RoundedCornerShape(14.dp)).background(look.accent).padding(horizontal = 14.dp, vertical = 7.dp),
                color = look.onAccent, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
        }
    }
}

/** Places a popup just to the left of what it's attached to, centered beside it. */
private val LeftOfAnchor = object : PopupPositionProvider {
    override fun calculatePosition(anchorBounds: IntRect, windowSize: IntSize, layoutDirection: LayoutDirection, popupContentSize: IntSize) =
        IntOffset(anchorBounds.left - popupContentSize.width - anchorBounds.width / 8, anchorBounds.top + (anchorBounds.height - popupContentSize.height) / 2)
}

/** Assistant's own button, always at the bottom right: round, in the accent color. */
@Composable
internal fun AssistantOrb(look: Look, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Box(Modifier.zIndex(if (focused) 1f else 0f)) {
        Box(
            Modifier.size(64.dp).tvFocus(look, look.accent, 32.dp, grow = 1.12f, ring = look.ink) { focused = it }.clickable(onClickLabel = "Ask Steward", onClick = onClick),
            contentAlignment = Alignment.Center,
        ) {
            // Steward's own face, the same as on phones and the web: his eye follows the remote's selection.
            StewardOrb(Prefs(LocalContext.current), "display", 64.dp, ring = false, interactive = false)
        }
        StewardActs(64.dp)
        SideBubble("Steward", focused, look)
    }
}

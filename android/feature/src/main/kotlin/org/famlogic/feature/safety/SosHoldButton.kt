package org.famlogic.feature.safety

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.withTimeoutOrNull
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamText

const val SOS_HOLD_MS = 1200L

/**
 * The SOS button: pressed and held until it fills, never tapped. A tap does nothing; a screen reader or switch
 * activation, which cannot hold, starts the same cancel countdown straight away.
 */
@Composable
fun SosHoldButton(onHeld: () -> Unit, enabled: Boolean = true, modifier: Modifier = Modifier) {
    val c = Fam.colors
    var pressed by remember { mutableStateOf(false) }
    val fill by animateFloatAsState(
        if (pressed) 1f else 0f,
        if (pressed) tween(SOS_HOLD_MS.toInt(), easing = LinearEasing) else snap(),
        label = "sos-hold",
    )
    val shape = RoundedCornerShape(Fam.radius("button"))
    Box(
        modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = maxOf(Fam.sizes.controlMin, 56.dp))
            .clip(shape)
            .background(c.surface2, shape)
            .semantics(mergeDescendants = true) {
                role = Role.Button
                contentDescription = "SOS. Press and hold, or activate, to start the countdown."
                if (enabled) onClick("Start the SOS countdown") { onHeld(); true }
            }
            .pointerInput(enabled) {
                if (!enabled) return@pointerInput
                awaitEachGesture {
                    awaitFirstDown()
                    pressed = true
                    val up = withTimeoutOrNull(SOS_HOLD_MS) { waitForUpOrCancellation() }
                    pressed = false
                    if (up == null) {
                        onHeld()
                        // Wait for the finger to lift so one long press starts one countdown.
                        waitForUpOrCancellation()
                    }
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.matchParentSizeFill(fill).background(c.danger))
        FamText(
            if (pressed) "Keep holding" else "Hold for SOS",
            color = if (fill > 0.5f) c.onDanger else c.danger,
            weight = FontWeight.Bold,
        )
    }
}

private fun Modifier.matchParentSizeFill(fraction: Float) = this.fillMaxHeight().fillMaxWidth(fraction.coerceIn(0f, 1f))

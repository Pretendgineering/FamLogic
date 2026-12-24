package org.famlogic.core.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/**
 * The top bar of a screen: an optional round back button, the title in the serif, and one muted line under it.
 * The back button is at least as big as a control, and says where it goes to a screen reader.
 */
@Composable
fun FamPageHead(title: String, hint: String = "", onBack: (() -> Unit)? = null, backLabel: String = "Back", titleColor: Color = Fam.colors.text, modifier: Modifier = Modifier) {
    val c = Fam.colors
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (onBack != null) {
            Box(
                Modifier
                    .size(maxOf(Fam.sizes.controlMin, 48.dp))
                    .background(c.accentSoft, CircleShape)
                    .semantics { contentDescription = backLabel; role = Role.Button }
                    .clickable(role = Role.Button, onClick = onBack, interactionSource = remember { MutableInteractionSource() }, indication = null),
                contentAlignment = Alignment.Center,
            ) { FamIcon(listOf("M15 5l-7 7 7 7"), size = 24.dp, color = c.secondary) }
        }
        Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1)), modifier = Modifier.weight(1f, fill = false)) {
            FamText(title, style = FamTextStyle.Title, color = titleColor, modifier = Modifier.semantics { heading() })
            if (hint.isNotEmpty()) FamText(hint, style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

/** What a screen would add from the corner, such as "Add event". */
class CornerAdd(val label: String, val onClick: () -> Unit)

/** Where the shell shows the corner button. Null where nothing hosts it, as in tests of a single screen. */
val LocalCornerAdd = staticCompositionLocalOf<MutableState<CornerAdd?>?> { null }

/**
 * Puts an extended "+ label" button in the corner of the screen while this is composed. Where no shell hosts the
 * corner, the same button is drawn here instead, so a screen works on its own.
 */
@Composable
fun FamCornerAdd(label: String, onClick: () -> Unit) {
    val host = LocalCornerAdd.current
    val latest by rememberUpdatedState(onClick)
    if (host == null) { FamAddButton(label, onClick); return }
    DisposableEffect(label) {
        val mine = CornerAdd(label) { latest() }
        host.value = mine
        onDispose { if (host.value === mine) host.value = null }
    }
}

/** The extended add button: a plus and the words, raised, in the main colour. */
@Composable
fun FamAddButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = Fam.colors
    val shape = RoundedCornerShape(50)
    Row(
        modifier
            .shadow(6.dp, shape, clip = false)
            .background(c.accent, shape)
            .defaultMinSize(minHeight = maxOf(Fam.sizes.controlMin, 56.dp))
            .semantics { contentDescription = label }
            .clickable(role = Role.Button, onClick = onClick, interactionSource = remember { MutableInteractionSource() }, indication = null)
            .padding(horizontal = Fam.space(5)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamIcon(listOf("M12 5v14M5 12h14"), size = 20.dp, color = c.onAccent)
        FamText(label, color = c.onAccent, weight = FontWeight.Bold, maxLines = 1)
    }
}

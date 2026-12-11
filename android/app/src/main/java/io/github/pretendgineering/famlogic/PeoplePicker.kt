package io.github.pretendgineering.famlogic

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

/** Someone to tag who isn't a family member here: a family display, say ("Kitchen (TV)"). */
data class PickExtra(val id: String, val name: String)

/**
 * Tagging people, the same everywhere: a closed bar saying who's picked ([none] when nobody is,
 * which says what that means here); tapped, it opens a list of the family, one person a row,
 * each tapped to pick or unpick (lit when picked). Everyone at the top picks them all, and
 * unpicking anyone leaves the rest. No checkboxes: the row itself is the switch.
 */
@Composable
fun PeoplePicker(
    people: List<Member>,
    chosen: Set<String>,
    onChange: (Set<String>) -> Unit,
    label: String = "Who",
    none: String = "Nobody yet",
    extras: List<PickExtra> = emptyList(),
    startOpen: Boolean = false,
    extraEmoji: String = "📺",
    // The calendar's "Just me" (my own calendar): a row of its own, null where it isn't offered.
    // Others can still be tagged with it; Everyone and Just me turn each other off.
    justMe: Boolean? = null,
    onJustMe: (Boolean) -> Unit = {},
    me: Member? = null,
    // false: no Everyone row (places, say, where "all of them" isn't a thing).
    showAll: Boolean = true,
) {
    var open by rememberSaveable { mutableStateOf(startOpen) }
    val ids = people.map { it.id } + extras.map { it.id }
    val all = ids.isNotEmpty() && ids.all { it in chosen }
    val names = people.filter { it.id in chosen }.map { it.name } + extras.filter { it.id in chosen }.map { it.name }
    val summary = when {
        all && ids.size > 1 && showAll -> "Everyone"
        justMe == true -> if (names.isEmpty()) "Just me" else "Me, " + names.take(3).joinToString(", ") + if (names.size > 3) " and ${names.size - 3} more" else ""
        names.isEmpty() -> none
        names.size > 3 -> names.take(3).joinToString(", ") + " and ${names.size - 3} more"
        else -> names.joinToString(", ")
    }
    val shape = RoundedCornerShape(12.dp)
    val turn by animateFloatAsState(if (open) 180f else 0f, label = "chevron")
    Column(Modifier.fillMaxWidth().clip(shape).border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)) {
        Row(
            Modifier.fillMaxWidth()
                .clickable(role = Role.Button, onClickLabel = if (open) "Close the list" else "Open the list") { open = !open }
                .semantics { stateDescription = if (open) "Open" else "Closed" }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(label, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.width(10.dp))
            Text(summary, Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.End,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
            Icon(Icons.Filled.ExpandMore, contentDescription = null, modifier = Modifier.padding(start = 6.dp).rotate(turn))
        }
        AnimatedVisibility(open) {
            Column {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Column(Modifier.heightIn(max = 300.dp).verticalScroll(rememberScrollState())) {
                    if (ids.size > 1 && showAll) PickRow(all, "Everyone", { if (!all) onJustMe(false); onChange(if (all) emptySet() else chosen + ids) }) {
                        Box(Modifier.size(28.dp).clip(CircleShape).background(MaterialTheme.colorScheme.secondary), contentAlignment = Alignment.Center) {
                            Text("★", color = MaterialTheme.colorScheme.onSecondary)
                        }
                    }
                    if (justMe != null) PickRow(justMe, "Just me (my own calendar)", {
                        onJustMe(!justMe)
                        if (!justMe && all) onChange(emptySet())
                    }) { if (me != null) Avatar(me, 28) else Avatar("Me", "🙂", "#7d7a90", 28) }
                    people.forEach { p ->
                        PickRow(p.id in chosen, p.name, { onChange(if (p.id in chosen) chosen - p.id else chosen + p.id) }) { Avatar(p, 28) }
                    }
                    extras.forEach { x ->
                        PickRow(x.id in chosen, x.name, { onChange(if (x.id in chosen) chosen - x.id else chosen + x.id) }) {
                            Avatar(x.name, extraEmoji, "#7d7a90", 28)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PickRow(on: Boolean, name: String, onToggle: () -> Unit, face: @Composable () -> Unit) {
    val lit = MaterialTheme.colorScheme.secondaryContainer
    Row(
        Modifier.fillMaxWidth()
            .toggleable(value = on, role = Role.Switch, onValueChange = { onToggle() })
            .background(if (on) lit else MaterialTheme.colorScheme.surface)
            .heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(4.dp).fillMaxHeight().heightIn(min = 48.dp).background(if (on) MaterialTheme.colorScheme.secondary else lit.copy(alpha = 0f)))
        Spacer(Modifier.width(10.dp))
        face()
        Spacer(Modifier.width(12.dp))
        Text(name, Modifier.weight(1f).padding(vertical = 10.dp), fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal,
            color = if (on) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurface)
    }
}

/**
 * One choice from a short list, the same look as [PeoplePicker]: a closed bar showing what's
 * chosen; tapped, it opens a list, one choice a row, lit when chosen. Picking one closes it.
 */
@Composable
fun OptionPicker(label: String, options: List<String>, chosen: String, onPick: (String) -> Unit, names: (String) -> String = { it }) {
    var open by rememberSaveable { mutableStateOf(false) }
    val shape = RoundedCornerShape(12.dp)
    val turn by animateFloatAsState(if (open) 180f else 0f, label = "chevron")
    Column(Modifier.fillMaxWidth().clip(shape).border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)) {
        Row(
            Modifier.fillMaxWidth()
                .clickable(role = Role.Button, onClickLabel = if (open) "Close the list" else "Open the list") { open = !open }
                .semantics { stateDescription = if (open) "Open" else "Closed" }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(label, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.width(10.dp))
            Text(names(chosen), Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.End, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Icon(Icons.Filled.ExpandMore, contentDescription = null, modifier = Modifier.padding(start = 6.dp).rotate(turn))
        }
        AnimatedVisibility(open) {
            Column {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Column(Modifier.heightIn(max = 300.dp).verticalScroll(rememberScrollState())) {
                    options.forEach { o -> PickRow(o == chosen, names(o), { onPick(o); open = false }) { } }
                }
            }
        }
    }
}

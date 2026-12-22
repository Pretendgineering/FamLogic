package org.famlogic.feature.timelines

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.Timeline
import org.famlogic.core.timelines.TimelineDraft
import org.famlogic.core.timelines.TimelineWords
import org.famlogic.core.timelines.TimelinesModel
import org.famlogic.core.timelines.BlockRow
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Timelines, inside the Tools card as on the web: the day laid out in blocks. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TimelinesPanel(model: TimelinesModel, me: String) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    val draft = s.draft
    val assigning = s.assigning
    when {
        s.loading -> FamSkeleton(lines = 3)
        draft != null -> TimelineForm(model, draft)
        assigning != null -> {
            FamText("Who follows ${assigning.timeline.name}", style = FamTextStyle.Card)
            FamText("Person", weight = FontWeight.SemiBold)
            for (p in s.people) FamChoice(p.name, selected = assigning.who == p.membershipId, onSelect = { model.pickWho(p.membershipId) })
            FamText("Now following on: ${TimelineWords.daysWords(assigning.follows[assigning.who] ?: emptyList())}.", style = FamTextStyle.Hint, color = c.muted)
            for ((i, d) in TimelineWords.weekdayNames.withIndex()) FamChoice(d, selected = i in assigning.days, onSelect = { model.toggleDay(i) })
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save", { model.saveAssign() }, enabled = assigning.who.isNotEmpty())
                FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
            }
        }
        else -> {
            TimelineWords_now(s.now)?.let { FamText(it) }
            FamButton("New timeline", { model.startNew() })
            if (s.list.isEmpty()) FamText("No timelines yet. Lay out a day in blocks, then give it to the people or screens that follow it.", color = c.muted)
            for (t in s.list) TimelineCard(model, t, me, s.people.associate { it.membershipId to it.name }, s.busy)
        }
    }
}

private fun TimelineWords_now(n: org.famlogic.core.api.models.TimelineNow?) = n?.let { TimelineWords.nowLine(it) }

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TimelineCard(model: TimelinesModel, t: Timeline, me: String, names: Map<String, String>, busy: String) {
    val c = Fam.colors
    FamText(t.name, weight = FontWeight.SemiBold)
    val owner = if (t.ownerId != me) " \u00b7 ${names[t.ownerId] ?: "Someone"}'s" else ""
    FamText((if (t.audience == Timeline.Audience.group) "Shown to the group" else "Private") + owner + " \u00b7 " + t.zone, style = FamTextStyle.Hint, color = c.muted)
    val say = "${t.name}: " + (t.blocks.joinToString(", ") { "${it.label} ${TimelineWords.spanWords(it.start, it.end)}" }.ifEmpty { "no blocks" })
    val ink = c.text
    val track = c.line
    Canvas(Modifier.fillMaxWidth().height(20.dp).semantics { contentDescription = say }) {
        drawRect(track, Offset.Zero, size)
        for ((i, b) in t.blocks.withIndex()) {
            val parts = if (b.end > b.start) listOf(b.start to b.end) else listOf(b.start to 1440, 0 to b.end)
            for ((a, z) in parts) {
                val left = size.width * a / 1440f
                val width = size.width * (z - a) / 1440f
                drawRect(Color(ink.red, ink.green, ink.blue, listOf(0.8f, 0.6f, 0.45f, 0.7f, 0.55f)[i % 5]), Offset(left, 0f), Size(width, size.height))
            }
        }
    }
    for (b in t.blocks) FamText("${b.label}: ${TimelineWords.spanWords(b.start, b.end)}", style = FamTextStyle.Hint, color = c.muted)
    if (t.nextFrom != null) FamText("A change is waiting and begins when the running block ends.", style = FamTextStyle.Hint, color = c.muted)
    if (t.canEdit) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Edit ${t.name}", { model.startEdit(t) }, kind = ButtonKind.Secondary)
        FamButton("Who follows ${t.name}", { model.startAssign(t) }, kind = ButtonKind.Secondary)
        FamButton("Retire ${t.name}", { model.retire(t) }, kind = ButtonKind.Secondary, busy = busy == "r" + t.id)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TimelineForm(model: TimelinesModel, d: TimelineDraft) {
    FamText(if (d.existing != null) "Edit ${d.existing!!.name}" else "New timeline", style = FamTextStyle.Card)
    FamField("Name", d.name, { v -> model.edit { d0 -> d0.copy(name = v.take(80)) } })
    FamChoice("Show it to everyone in the group", selected = d.shared, onSelect = { model.edit { d0 -> d0.copy(shared = !d0.shared) } })
    for ((i, r) in d.rows.withIndex()) {
        FamText("Block ${i + 1}", weight = FontWeight.SemiBold)
        FamField("Words", r.label, { v -> model.edit { d0 -> d0.copy(rows = d0.rows.replaceAt(i) { x -> x.copy(label = v.take(80)) }) } })
        FamField("From (24 hour, like 07:30)", r.start, { v -> model.edit { d0 -> d0.copy(rows = d0.rows.replaceAt(i) { x -> x.copy(start = v) }) } })
        FamField("To (earlier than From runs overnight)", r.end, { v -> model.edit { d0 -> d0.copy(rows = d0.rows.replaceAt(i) { x -> x.copy(end = v) }) } })
        FamButton("Remove block ${i + 1}", { model.edit { d0 -> d0.copy(rows = d0.rows.filterIndexed { k, _ -> k != i }) } }, kind = ButtonKind.Secondary)
    }
    FamButton("Add a block", { model.edit { d0 -> d0.copy(rows = d0.rows + BlockRow("", "09:00", "10:00")) } }, kind = ButtonKind.Secondary)
    if (d.existing != null) FamChoice("Change the block that is running now too", selected = d.applyNow, onSelect = { model.edit { d0 -> d0.copy(applyNow = !d0.applyNow) } })
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save timeline", { model.save() }, enabled = d.valid)
        FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
    }
}

private fun <T> List<T>.replaceAt(i: Int, change: (T) -> T) = mapIndexed { k, x -> if (k == i) change(x) else x }

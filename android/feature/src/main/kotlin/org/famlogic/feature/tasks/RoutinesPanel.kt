package org.famlogic.feature.tasks

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineHelp
import org.famlogic.core.api.models.RoutineHelpRequest
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.routines.RoutineLabels
import org.famlogic.core.routines.RoutinesModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Routines: what is running for me now, the bank of routines, and for grown-ups the requests for more time or help. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RoutinesPanel(model: RoutinesModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val book = s.book
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.loading) {
            FamSkeleton(lines = 3)
            return@Column
        }
        FamText("Going on now", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.runs.isEmpty()) FamText("Nothing is running. Start a routine below, or wait for its time.", color = c.muted)
        for (r in book.runs) RunCard(r, model, s)
        if (book.help.isNotEmpty()) {
            FamText("Waiting for a grown-up", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (h in book.help) HelpRow(h, model, s.busy)
        }
        s.editing?.let { RoutineEditor(it, s, model); return@Column }
        FamText("Routines", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.bank.isEmpty()) FamText(if (book.canManage) "No routines yet. Make one for mornings, after school or bedtime." else "No routines yet. A grown-up can make some.", color = c.muted)
        for (r in book.bank) BankRow(r, model, s.busy, book.canManage, s.names)
        if (book.canManage) FamButton("New routine", { model.startNew(tonightAtSeven()) }, modifier = Modifier.semantics { contentDescription = "New routine" })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RunCard(r: RoutineRun, model: RoutinesModel, s: org.famlogic.core.routines.RoutinesState) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("card"))
    val done = RoutineLabels.done(r)
    val total = r.steps.size
    Column(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape).padding(Fam.space(3)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamText((r.emoji?.let { "$it " } ?: "") + r.title, weight = FontWeight.SemiBold)
        FamText(
            listOf(model.who(r.memberId), "$done of $total done", RoutineLabels.runNote(r), if (r.source == RoutineRun.Source.once) "Just this once" else "")
                .filter { it.isNotEmpty() }.joinToString(" \u00B7 "),
            style = FamTextStyle.Hint, color = c.muted,
        )
        Box(Modifier.fillMaxWidth().height(8.dp).background(c.line, RoundedCornerShape(4.dp))) {
            Box(Modifier.fillMaxWidth(if (total == 0) 0f else done.toFloat() / total).height(8.dp).background(c.text, RoundedCornerShape(4.dp)))
        }
        val now = RoutineLabels.current(r)
        for (st in r.steps) {
            val isDone = st.doneAt != null
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamCheckbox(
                    isDone, { model.tick(r, st.position, !isDone) },
                    label = (if (isDone) "Undo: " else "Done: ") + st.text, enabled = s.busy != r.id + st.position && r.closedAt == null,
                )
                Column(Modifier.weight(1f)) {
                    FamText((st.picture?.let { "$it " } ?: "") + st.text, weight = if (now?.position == st.position) FontWeight.Bold else FontWeight.Normal, color = if (isDone) c.muted else c.text)
                    val notes = listOf(
                        RoutineLabels.stepTime(st), if (st.missedBefore && !isDone) "Not finished last time" else "", if (st.carried) "From last time" else "",
                    ).filter { it.isNotEmpty() }
                    if (notes.isNotEmpty()) FamText(notes.joinToString(" \u00B7 "), style = FamTextStyle.Hint, color = c.muted)
                }
            }
        }
        if (now != null && r.memberId == model.me && r.closedAt == null) {
            val asked = model.asked(r, now.position)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                val more = RoutineHelp.Kind.more_time in asked
                val help = RoutineHelp.Kind.help in asked
                FamButton(if (more) "More time asked for" else "Ask for more time", { model.ask(r, now.position, RoutineHelpRequest.Kind.more_time) }, kind = ButtonKind.Secondary, enabled = !more)
                FamButton(if (help) "Help asked for" else "Ask for help", { model.ask(r, now.position, RoutineHelpRequest.Kind.help) }, kind = ButtonKind.Secondary, enabled = !help)
            }
        }
        if (r.closedAt == null) FamButton("End this routine", { model.end(r) }, kind = ButtonKind.Secondary, busy = s.busy == "e" + r.id, modifier = Modifier.semantics { contentDescription = "End ${r.title}" })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HelpRow(h: RoutineHelp, model: RoutinesModel, busy: String) {
    FamText(RoutineLabels.helpLine(h, model.who(h.memberId), model.stepText(h.runId, h.position)))
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (h.kind == RoutineHelp.Kind.more_time) FamButton("Give 2 more minutes", { model.answer(h, 120) }, busy = busy == h.id)
        FamButton(if (h.kind == RoutineHelp.Kind.help) "I am helping" else "Not now", { model.answer(h, 0) }, kind = ButtonKind.Secondary, busy = busy == h.id)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun BankRow(r: Routine, model: RoutinesModel, busy: String, canManage: Boolean, names: Map<String, String>) {
    FamText((r.emoji?.let { "$it " } ?: "") + r.title, weight = FontWeight.SemiBold)
    FamText(RoutineLabels.whenLine(r, names) + " \u00B7 " + r.steps.size + (if (r.steps.size == 1) " step" else " steps"), style = FamTextStyle.Hint, color = Fam.colors.muted)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (r.kind == Routine.Kind.routine) FamButton("Start", { model.start(r) }, busy = busy == "s" + r.id, modifier = Modifier.semantics { contentDescription = "Start ${r.title}" })
        if (canManage) FamButton("Change", { model.change(r) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change ${r.title}" })
        if (canManage) FamButton("Bank", { model.bank(r) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Bank ${r.title}" })
    }
}

private fun tonightAtSeven(): String = java.time.LocalDate.now().atTime(19, 0).format(java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm"))

private val repeatChoices = listOf(
    "Every day" to "FREQ=DAILY", "Every weekday" to "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "Every weekend" to "FREQ=WEEKLY;BYDAY=SA,SU", "Every week" to "FREQ=WEEKLY",
)

/** Make or change a routine: its words, who it is for, when it starts, and its steps. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RoutineEditor(e: org.famlogic.core.routines.RoutineEditing, s: org.famlogic.core.routines.RoutinesState, model: RoutinesModel) {
    FamCard(title = if (e.id == null) "New routine" else "Change routine") {
        FamField("Name", e.title, { model.edit(e.copy(title = it.take(100))) })
        FamField("Picture (optional)", e.emoji, { model.edit(e.copy(emoji = it)) })
        FamText("What it is")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("A routine to follow and tick off", { model.edit(e.copy(reference = false)) }, kind = if (!e.reference) ButtonKind.Primary else ButtonKind.Secondary)
            FamButton("A reference to read", { model.edit(e.copy(reference = true)) }, kind = if (e.reference) ButtonKind.Primary else ButtonKind.Secondary)
        }
        if (!e.reference) {
            FamText("Who it is for")
            for ((id, name) in s.names) Tick(name, id in e.who) { model.toggleWho(id) }
            Tick("Starts by itself", e.scheduled) { model.edit(e.copy(scheduled = it)) }
            if (e.scheduled) {
                FamText("How often")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for ((label, rule) in repeatChoices) FamButton(label, { model.edit(e.copy(repeat = rule)) }, kind = if (e.repeat == rule) ButtonKind.Primary else ButtonKind.Secondary)
                }
                org.famlogic.core.ui.FamDateTimeField("First start", e.start, { model.edit(e.copy(start = it)) })
                FamField("Lasts (minutes, 0 for until the next one)", e.lengthMin, { model.edit(e.copy(lengthMin = it)) })
                FamText("Times are in ${e.zone}.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            if (e.scheduled && s.dayKinds.isNotEmpty()) {
                FamText("Only on these kinds of day (none ticked means every day)")
                for ((id, name) in s.dayKinds) Tick(name, id in e.onlyKinds) { model.toggleKind(id, true) }
                FamText("Not on these kinds of day")
                for ((id, name) in s.dayKinds) Tick(name, id in e.exceptKinds) { model.toggleKind(id, false) }
            }
            Tick("Ends when every step is done", e.endWhenDone) { model.edit(e.copy(endWhenDone = it)) }
            Tick("Bring steps left undone to the next time", e.carryover) { model.edit(e.copy(carryover = it)) }
            Tick("Guided: one step at a time with times", e.guided) { model.edit(e.copy(guided = it)) }
            Tick("Essential: keeps starting for someone who is away (medication, animals, a safety check)", e.essential) { model.edit(e.copy(essential = it)) }
        }
        FamText("Steps", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        e.steps.forEachIndexed { i, r ->
            Column(
                verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
                modifier = Modifier.semantics {
                    customActions = listOf(
                        CustomAccessibilityAction("Move step ${i + 1} up") { model.moveStep(i, -1); true },
                        CustomAccessibilityAction("Move step ${i + 1} down") { model.moveStep(i, 1); true },
                    )
                },
            ) {
                FamField("Step ${i + 1}", r.text, { model.editStep(i, r.copy(text = it.take(200))) })
                FamField("Picture for step ${i + 1} (optional)", r.picture, { model.editStep(i, r.copy(picture = it.take(8))) })
                FamField("Minutes for step ${i + 1} (optional)", r.minutes, { model.editStep(i, r.copy(minutes = it)) })
                if (r.minutes.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("About this long", { model.editStep(i, r.copy(kind = org.famlogic.core.api.models.RoutineStep.DurationKind.suggested)) }, kind = if (r.kind == org.famlogic.core.api.models.RoutineStep.DurationKind.suggested) ButtonKind.Primary else ButtonKind.Secondary)
                    FamButton("At least this long", { model.editStep(i, r.copy(kind = org.famlogic.core.api.models.RoutineStep.DurationKind.minimum)) }, kind = if (r.kind == org.famlogic.core.api.models.RoutineStep.DurationKind.minimum) ButtonKind.Primary else ButtonKind.Secondary)
                }
                FamButton("Remove step ${i + 1}", { model.removeStep(i) }, kind = ButtonKind.Secondary)
            }
        }
        FamButton("Add a step", model::addStep, kind = ButtonKind.Secondary)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::saveEdit, enabled = e.valid && s.busy.isEmpty())
            FamButton("Cancel", model::cancelEdit, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun Tick(label: String, on: Boolean, change: (Boolean) -> Unit) {
    Row(Modifier.clickable { change(!on) }, verticalAlignment = Alignment.CenterVertically) {
        FamSwitch(on, change, label = label)
        FamText(label)
    }
}

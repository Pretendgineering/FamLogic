package org.famlogic.feature.meetings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Meeting
import org.famlogic.core.meetings.MeetingWords
import org.famlogic.core.meetings.MeetingsModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Family Meetings, inside the Tools card as on the web: plan a short agenda, go through it topic by topic, take jobs, finish with a summary to confirm. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MeetingsPanel(model: MeetingsModel, me: String, members: List<Pair<String, String>> = emptyList()) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val m = s.current
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    val plan = s.planning
    val preview = s.preview
    val setup = s.setup
    when {
        plan != null -> {
            FamText("Plan a meeting", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            FamField("Title", plan.title, { model.editPlan(plan.copy(title = it)) })
            FamDateTimeField("Date, if you know it", plan.date, { model.editPlan(plan.copy(date = it)) }, dateOnly = true)
            FamField("Topics, one on each line", plan.topics, { model.editPlan(plan.copy(topics = it)) }, singleLine = false)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Plan it", model::plan, enabled = !s.busy && plan.title.isNotBlank())
                FamButton("Cancel", model::cancelPlan, kind = ButtonKind.Secondary)
            }
        }
        setup != null -> {
            FamText("Set up meetings", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            FamField("Topics for every meeting, one on each line", setup.standing, { model.editSetup(setup.copy(standing = it)) }, singleLine = false)
            FamText("Chair follows this chore's rotation", weight = FontWeight.SemiBold)
            FamChoice("Whoever plans the meeting", selected = setup.chairChore.isEmpty(), onSelect = { model.editSetup(setup.copy(chairChore = "")) })
            for ((id, title) in setup.choices) FamChoice(title, selected = setup.chairChore == id, onSelect = { model.editSetup(setup.copy(chairChore = id)) })
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save", model::saveSetup, enabled = !s.busy)
                FamButton("Cancel", model::cancelSetup, kind = ButtonKind.Secondary)
            }
        }
        m != null && preview != null -> {
            FamText("Finish the meeting", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            if (preview.planned.isEmpty()) FamText("No jobs have someone's name on them, so no tasks will be made.")
            else {
                FamText("Tick the jobs to turn into tasks. Each is made once, even if you press Finish again.", style = FamTextStyle.Hint, color = c.muted)
                for (p in preview.planned) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamCheckbox(p.job in s.accepted || p.done, { model.accept(p.job, it) }, "${p.text}, ${s.nameOf(p.assignee)}", enabled = !p.done)
                    FamText("${p.text}: ${s.nameOf(p.assignee)}" + if (p.done) " (already made)" else "")
                }
            }
            if (preview.unassigned.isNotEmpty()) FamText("Still open, so no task: ${preview.unassigned.joinToString("; ") { it.text }}.", style = FamTextStyle.Hint, color = c.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Close the meeting", model::confirm, enabled = !s.busy)
                FamButton("Keep going", model::keepGoing, kind = ButtonKind.Secondary)
            }
        }
        m != null -> Meeting(model, s, m, me, members)
        s.loading -> FamSkeleton(lines = 3)
        else -> {
            FamText("Family meetings", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            if (s.meetings.isEmpty()) FamText("No meetings yet. Plan one with a few topics, then click through them together.", style = FamTextStyle.Hint, color = c.muted)
            for (x in s.meetings) Row(Modifier.fillMaxWidth().clickable { model.openMeeting(x) }, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamText(x.title, weight = FontWeight.Bold)
                FamText(MeetingWords.listState(x), style = FamTextStyle.Hint, color = c.muted)
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Plan a meeting", model::startPlanning, kind = ButtonKind.Secondary)
                FamButton("Set up", model::openSetup, kind = ButtonKind.Secondary, enabled = !s.busy)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Meeting(model: MeetingsModel, s: org.famlogic.core.meetings.MeetingsState, m: Meeting, me: String, members: List<Pair<String, String>>) {
    val c = Fam.colors
    val run = MeetingWords.canRun(m)
    val take = MeetingWords.canTake(m)
    val ended = m.state == Meeting.State.ended
    FamText(m.title, style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
    FamText(MeetingWords.state(m), style = FamTextStyle.Hint, color = c.muted)
    if (m.chair.isNotEmpty()) {
        FamText("Chair: ${s.nameOf(m.chair)}", style = FamTextStyle.Hint, color = c.muted)
        if (run && m.state == Meeting.State.planned) {
            FamText("Change the chair", weight = FontWeight.SemiBold)
            for ((id, name) in members) FamChoice(name, selected = m.chair == id, onSelect = { if (id != m.chair) model.setChair(id) })
        }
    }
    val item = s.item
    if (item == null) FamText("This meeting has no topics yet.", style = FamTextStyle.Hint, color = c.muted)
    else {
        FamText("Topic ${s.step + 1} of ${m.items.size}", style = FamTextStyle.Hint, color = c.muted)
        FamText(item.title, weight = FontWeight.Bold)
        if (item.standing.isNotEmpty()) FamText("Every meeting", style = FamTextStyle.Hint, color = c.muted)
        else if (item.carried) FamText("From the last meeting", style = FamTextStyle.Hint, color = c.muted)
        if (item.text.isNotEmpty()) FamText(item.text)
        if (m.state == Meeting.State.running || ended) {
            FamField("Notes", s.notes, model::typeNotes, singleLine = false)
            if (run && !ended && s.notes != item.notes) FamButton("Save notes", model::saveNotes, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
        FamText("Jobs", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (item.jobs.isEmpty()) FamText("No jobs for this topic.", style = FamTextStyle.Hint, color = c.muted)
        for (j in item.jobs) {
            FamText(j.text + ": " + (if (j.assignee.isNotEmpty()) s.nameOf(j.assignee) else "open") + if (j.task) " (task made)" else "")
            if (take && !j.task && !ended) {
                if (j.assignee.isEmpty()) FamButton("I'll do it", { model.take(j.id, true) }, kind = ButtonKind.Secondary, enabled = !s.busy)
                if (j.assignee == me) FamButton("Give it up", { model.take(j.id, false) }, kind = ButtonKind.Secondary, enabled = !s.busy)
            }
        }
        if (run && !ended) {
            FamField("Add a job", s.jobText, model::typeJob)
            FamText("Who", weight = FontWeight.SemiBold)
            FamChoice("Open: anyone can take it", selected = s.jobWho.isEmpty(), onSelect = { model.pickWho("") })
            for ((id, name) in members) FamChoice(name, selected = s.jobWho == id, onSelect = { model.pickWho(id) })
            FamButton("Add job", model::addJob, kind = ButtonKind.Secondary, enabled = !s.busy && s.jobText.isNotBlank())
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Previous topic", { model.goTo(s.step - 1) }, kind = ButtonKind.Secondary, enabled = s.step > 0)
            FamButton("Next topic", { model.goTo(s.step + 1) }, kind = ButtonKind.Secondary, enabled = s.step < m.items.size - 1)
        }
    }
    if (ended) {
        FamText("Minutes", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(m.minutes.ifEmpty { "No minutes were written." })
    } else if (run && m.state == Meeting.State.running) {
        FamField("Minutes", s.minutes, model::typeMinutes, singleLine = false)
        if (s.minutes != m.minutes) FamButton("Save minutes", model::saveMinutes, kind = ButtonKind.Secondary, enabled = !s.busy)
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (run && m.state == Meeting.State.planned) FamButton("Start the meeting", model::start, enabled = !s.busy)
        if (run && m.state == Meeting.State.running) FamButton("Finish", model::finish, enabled = !s.busy)
        FamButton("Back to meetings", model::back, kind = ButtonKind.Secondary)
        if (run) FamButton("Remove", model::remove, kind = ButtonKind.Secondary, enabled = !s.busy)
    }
}

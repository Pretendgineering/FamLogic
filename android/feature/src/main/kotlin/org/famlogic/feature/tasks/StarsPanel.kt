package org.famlogic.feature.tasks

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Habit
import org.famlogic.core.api.models.RewardItem
import org.famlogic.core.api.models.RewardRequest
import org.famlogic.core.chores.RewardsModel
import org.famlogic.core.chores.RewardsState
import org.famlogic.core.chores.StarLabels
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Stars: my balance and history, the rewards on offer, requests waiting for a grown-up, and the grown-up tools. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun StarsPanel(model: RewardsModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val book = s.book
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        s.adding?.let { AddRewardCard(model, s) }
        s.adjusting?.let { AdjustCard(model, s) }
        s.declining?.let { DeclineRewardCard(model, s) }
        s.addingHabit?.let { AddHabitCard(model, s) }
        s.recording?.let { RecordHabitCard(model, s) }
        if (s.loading) {
            FamSkeleton(lines = 3)
            return@Column
        }
        FamText("${book.balance} ${if (book.balance == 1) "star" else "stars"} to spend", style = FamTextStyle.Title)
        FamText("Rewards", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.items.isEmpty()) {
            FamText(if (book.powers.manage) "No rewards yet. Add one for the family to work towards." else "No rewards yet. A grown-up can add some.", color = c.muted)
        }
        for (i in book.items) RewardRow(i, s, model)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (book.powers.manage) FamButton("Add a reward", model::startAdd)
            if (book.powers.adjust) FamButton("Change someone's stars", model::startAdjust, kind = ButtonKind.Secondary)
        }
        if (book.requests.isNotEmpty()) {
            FamText(if (book.powers.approve) "Requests" else "My requests", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (r in book.requests) RequestRow(r, s, model)
        }
        if (book.powers.manage || (book.habitSettings.enabled && book.habits.isNotEmpty())) {
            FamText("Habits", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            if (book.powers.manage) {
                Row(Modifier.clickable { model.useHabits(!book.habitSettings.enabled) }, verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    FamSwitch(book.habitSettings.enabled, model::useHabits, label = "Use habits")
                    FamText("Use habits")
                }
                if (book.habitSettings.enabled) Row(Modifier.clickable { model.allowDeductions(!book.habitSettings.deductions) }, verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    FamSwitch(book.habitSettings.deductions, model::allowDeductions, label = "Allow taking stars off")
                    FamText("Allow taking stars off")
                }
            }
            if (book.habitSettings.enabled) {
                for (h in book.habits) {
                    FamText(h.title, weight = FontWeight.SemiBold)
                    FamText((if (h.kind == Habit.Kind.build) "Earns " else "Takes off ") + StarLabels.stars(h.points), style = FamTextStyle.Hint, color = c.muted)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        if (book.powers.adjust) FamButton("Record", { model.startRecord(h) }, kind = ButtonKind.Secondary)
                        if (book.powers.manage) FamButton("Remove", { model.retire(h) }, kind = ButtonKind.Secondary)
                    }
                }
                if (book.powers.manage) FamButton("Add a habit", model::startAddHabit)
            }
        }
        FamText("History", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (book.entries.isEmpty()) FamText("Nothing yet. Stars from finished chores show up here.", color = c.muted)
        for (e in s.shownEntries) {
            FamText(StarLabels.entryTitle(e))
            FamText(
                (if (e.amount > 0) "+" else "") + StarLabels.stars(e.amount) + " \u00B7 " + (s.names[e.memberId] ?: "Someone") + " \u00B7 " + TaskTime.show(e.at),
                style = FamTextStyle.Hint, color = c.muted,
            )
        }
        if (book.entries.size > 5) FamButton(if (s.showAll) "Show fewer" else "Show all", { model.showAll(!s.showAll) }, kind = ButtonKind.Secondary)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RewardRow(i: RewardItem, s: RewardsState, model: RewardsModel) {
    val c = Fam.colors
    val why = StarLabels.whyNot(i, s.book.balance)
    FamText(i.title, weight = FontWeight.SemiBold)
    FamText(
        StarLabels.stars(i.cost) + (if (i.approval == RewardItem.Approval.none) " \u00B7 No approval needed" else "") + (if (why.isNotEmpty()) " \u00B7 $why" else ""),
        style = FamTextStyle.Hint, color = c.muted,
    )
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton(
            if (i.approval == RewardItem.Approval.none) "Get it" else "Ask for it", { model.ask(i) }, kind = ButtonKind.Secondary, enabled = why.isEmpty(),
            busy = s.busy == i.id, modifier = Modifier.semantics { contentDescription = "Ask for ${i.title}" },
        )
        if (s.book.powers.manage) FamButton("Remove", { model.remove(i) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove ${i.title}" })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RequestRow(r: RewardRequest, s: RewardsState, model: RewardsModel) {
    FamText(r.title, weight = FontWeight.SemiBold)
    FamText(
        (s.names[r.memberId] ?: "Someone") + " \u00B7 " + StarLabels.stars(r.cost) + " \u00B7 " + StarLabels.requestStatus(r),
        style = FamTextStyle.Hint, color = Fam.colors.muted,
    )
    if (r.status == RewardRequest.Status.pending) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (s.book.powers.approve) {
            FamButton("Approve", { model.approve(r) }, busy = s.busy == r.id, modifier = Modifier.semantics { contentDescription = "Approve ${r.title}" })
            FamButton("Decline", { model.startDecline(r.id) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Decline ${r.title}" })
        }
        FamButton("Cancel request", { model.cancel(r) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Cancel request for ${r.title}" })
    }
}

@Composable
private fun AddRewardCard(model: RewardsModel, s: RewardsState) {
    val a = s.adding ?: return
    FamCard(title = "Add a reward") {
        FamField("What is it", a.title, { model.edit(a.copy(title = it.take(80))) })
        FamField("Cost in stars (at least 1)", a.cost, { model.edit(a.copy(cost = it)) })
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            FamSwitch(a.needsApproval, { model.edit(a.copy(needsApproval = it)) }, label = "A grown-up has to approve it")
            FamText("A grown-up has to approve it")
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Add", model::sendAdd, enabled = a.title.isNotBlank())
            FamButton("Cancel", model::cancelAdd, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AdjustCard(model: RewardsModel, s: RewardsState) {
    val a = s.adjusting ?: return
    FamCard(title = "Change someone's stars") {
        FamText("Use a minus sign to take stars away. The reason is kept in the history.", color = Fam.colors.muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((id, name) in s.names) FamButton(name, { model.edit(a.copy(member = id)) }, kind = if (a.member == id) ButtonKind.Primary else ButtonKind.Secondary)
        }
        FamField("How many stars (for example 3 or -2)", a.amount, { model.edit(a.copy(amount = it)) })
        FamField("Reason", a.reason, { model.edit(a.copy(reason = it.take(200))) })
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::sendAdjust, enabled = a.reason.isNotBlank() && (a.amount.toIntOrNull() ?: 0) != 0)
            FamButton("Cancel", model::cancelAdjust, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun DeclineRewardCard(model: RewardsModel, s: RewardsState) {
    val d = s.declining ?: return
    FamCard(title = "Why not?") {
        FamText("The stars stay with them. The reason is kept with the request.", color = Fam.colors.muted)
        FamField("Reason", d.second, model::reason)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Send", model::sendDecline, enabled = d.second.isNotBlank())
            FamButton("Cancel", model::cancelDecline, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AddHabitCard(model: RewardsModel, s: RewardsState) {
    val a = s.addingHabit ?: return
    FamCard(title = "Add a habit") {
        FamField("Habit", a.title, { model.edit(a.copy(title = it.take(80))) })
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Earns stars", { model.edit(a.copy(deduct = false)) }, kind = if (!a.deduct) ButtonKind.Primary else ButtonKind.Secondary)
            if (s.book.habitSettings.deductions) FamButton("Takes stars off", { model.edit(a.copy(deduct = true)) }, kind = if (a.deduct) ButtonKind.Primary else ButtonKind.Secondary)
        }
        FamField("Stars (at least 1)", a.points, { model.edit(a.copy(points = it)) })
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Add", model::sendAddHabit, enabled = a.title.isNotBlank())
            FamButton("Cancel", model::cancelAddHabit, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RecordHabitCard(model: RewardsModel, s: RewardsState) {
    val r = s.recording ?: return
    val h = s.book.habits.firstOrNull { it.id == r.habitId } ?: return
    val deduct = h.kind == Habit.Kind.deduct
    FamCard(title = "Record: ${h.title}") {
        FamText("Everyone can see this in the history.", color = Fam.colors.muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((id, name) in s.names) FamButton(name, { model.edit(r.copy(member = id)) }, kind = if (r.member == id) ButtonKind.Primary else ButtonKind.Secondary)
        }
        FamField(if (deduct) "Reason" else "Note (optional)", r.reason, { model.edit(r.copy(reason = it)) })
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::sendRecord, enabled = !deduct || r.reason.isNotBlank())
            FamButton("Cancel", model::cancelRecord, kind = ButtonKind.Secondary)
        }
    }
}

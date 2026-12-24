package org.famlogic.feature.tasks

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.ChoreTrade
import org.famlogic.core.chores.ChoreLabels
import org.famlogic.core.chores.ChoreView
import org.famlogic.core.chores.ChoresModel
import org.famlogic.core.chores.ChoresState
import org.famlogic.core.chores.TradeAnswer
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

/**
 * The Chores tab: what is to do now, what was done, what waits for a grown-up and the trades between people.
 * The server decides who may do what; a button the person may not use answers with a plain reason.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ChoresPanel(model: ChoresModel, rewards: org.famlogic.core.chores.RewardsModel? = null, fairness: org.famlogic.core.chores.FairnessModel? = null) {
    val s by model.state.collectAsState()
    var stars by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
    var fair by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
    val canFair = fairness?.state?.collectAsState()?.value?.canSee == true
    val c = Fam.colors
    val me = model.me
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (v in ChoreView.entries) {
                FamButton(v.label, { stars = false; fair = false; model.view(v) }, kind = if (s.view == v && !stars && !fair) ButtonKind.Primary else ButtonKind.Secondary)
            }
            if (rewards != null) FamButton("Stars", { stars = true; fair = false }, kind = if (stars) ButtonKind.Primary else ButtonKind.Secondary)
            if (canFair) FamButton("Fairness", { fair = true; stars = false }, kind = if (fair) ButtonKind.Primary else ButtonKind.Secondary)
        }
        if (fair && fairness != null) {
            FairnessPanel(fairness)
            return@Column
        }
        if (stars && rewards != null) {
            StarsPanel(rewards)
            return@Column
        }
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        s.newChore?.let { NewChoreCard(model, s, it); return@Column }
        if (s.view == ChoreView.Open || s.view == ChoreView.Done) FamButton("New chore", { model.startNewChore(tomorrowAtNine()) }, modifier = Modifier.semantics { contentDescription = "New chore" })
        s.days?.let { DaysCard(model, s, it) }
        s.offering?.let { OfferCard(model, s) }
        s.declining?.let { DeclineCard(model, s) }
        if (s.pending.isNotEmpty()) {
            FamCard(title = "Waiting for a grown-up") {
                for (p in s.pending) {
                    FamText(p.title, weight = FontWeight.SemiBold)
                    val by = p.performers.joinToString(", ") { s.names[it] ?: "Someone" }
                    FamText(
                        "Done by $by" + (if (p.starsPending) " \u00B7 ${p.stars ?: 0} stars" else "") + (if (p.bonusPending) " \u00B7 bonus ${p.bonus ?: 0}" else ""),
                        style = FamTextStyle.Hint, color = c.muted,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamButton("Approve", { model.approve(p) }, busy = s.busy == p.occurrenceId, modifier = Modifier.semantics { contentDescription = "Approve ${p.title}" })
                        FamButton("Decline", { model.startDecline(true, p.occurrenceId) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Decline ${p.title}" })
                    }
                }
            }
        }
        if (s.live.isNotEmpty()) {
            FamCard(title = "Trades") {
                for (t in s.live) TradeRow(t, me, s, model)
            }
        }
        when {
            s.loading -> FamSkeleton(lines = 3)
            s.occurrences.isEmpty() && s.error.isNotEmpty() -> Unit
            s.occurrences.isEmpty() -> FamText(
                if (s.view == ChoreView.Open) "Nothing to do right now. Set up a chore with New chore." else "Nothing finished yet.",
                color = c.muted,
            )
            else -> Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
                for (o in s.occurrences) ChoreCard(o, me, s, model)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TradeRow(t: ChoreTrade, me: String, s: ChoresState, model: ChoresModel) {
    FamText(ChoreLabels.tradeLine(t, me, s.names))
    FamText(ChoreLabels.tradeStatus(t), style = FamTextStyle.Hint, color = Fam.colors.muted)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (t.status == ChoreTrade.Status.offered && t.recipient == me) {
            FamButton("Accept", { model.answer(t, TradeAnswer.Accept) }, busy = s.busy == t.id, modifier = Modifier.semantics { contentDescription = "Accept: ${t.title}" })
            FamButton("No thanks", { model.answer(t, TradeAnswer.Decline) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "No thanks: ${t.title}" })
        } else if (t.offerer == me) {
            FamButton("Take it back", { model.answer(t, TradeAnswer.Withdraw) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Take back: ${t.title}" })
        }
        if (t.status == ChoreTrade.Status.accepted && t.offerer != me && t.recipient != me) {
            FamButton("Approve", { model.answer(t, TradeAnswer.Approve) }, busy = s.busy == t.id, modifier = Modifier.semantics { contentDescription = "Approve trade: ${t.title}" })
            FamButton("Say no", { model.startDecline(false, t.id) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Say no to trade: ${t.title}" })
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ChoreCard(o: ChoreOccurrence, me: String, s: ChoresState, model: ChoresModel) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("card"))
    val open = o.status == ChoreOccurrence.Status.`open`
    Row(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape).padding(Fam.space(3)),
        horizontalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        when (o.status) {
            ChoreOccurrence.Status.`open` ->
                if (o.id in s.waiting) FamCheckbox(true, {}, label = "Waiting to send: ${o.title}", enabled = false)
                else FamCheckbox(false, { model.done(o) }, label = "Done: ${o.title}", enabled = s.busy != o.id)
            ChoreOccurrence.Status.completed -> FamCheckbox(true, { model.undo(o) }, label = "Undo: ${o.title}", enabled = s.busy != o.id)
            else -> Row(Modifier.padding(Fam.space(3))) {}
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            FamText(o.title, weight = FontWeight.SemiBold, color = if (open) c.text else c.muted)
            Meta(ChoreLabels.whoFor(o, me, s.names))
            if (open && o.id in s.waiting) Meta("Waiting to send")
            else if (open) Meta("Due ${TaskTime.show(o.dueAt)}")
            if (o.status == ChoreOccurrence.Status.missed) Meta("Missed")
            if (o.status == ChoreOccurrence.Status.skipped) Meta("Skipped")
            val stars = o.stars ?: 0
            if (open && stars > 0) Meta("$stars ${if (stars == 1) "star" else "stars"}")
            if (open && (o.bonus ?: 0) > 0) Meta("Bonus ${o.bonus}")
            o.completion?.let { Meta("Done by " + it.performers.joinToString(", ") { id -> s.names[id] ?: "Someone" }) }
            ChoreLabels.earned(o).takeIf { it.isNotEmpty() }?.let { Meta(it) }
            ChoreLabels.waitingNote(o).takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint) }
            if (open) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                if (ChoreLabels.canClaim(o)) FamButton("Claim", { model.claim(o) }, kind = ButtonKind.Secondary, busy = s.busy == o.id, modifier = Modifier.semantics { contentDescription = "Claim ${o.title}" })
                if (ChoreLabels.canRelease(o, me)) FamButton("Give up", { model.release(o) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Give up ${o.title}" })
                if (ChoreLabels.canOffer(o, me)) FamButton("Trade", { model.startOffer(o) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Trade ${o.title}" })
                FamButton("Days", { model.openDays(o) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Days for ${o.title}" })
            }
        }
    }
}

private fun tomorrowAtNine(): String = java.time.LocalDate.now().plusDays(1).atTime(9, 0).format(java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm"))

/** Make a chore: a repeating task plus who does it and how it is handed out. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NewChoreCard(model: ChoresModel, s: ChoresState, c: org.famlogic.core.chores.NewChore) {
    FamCard(title = "New chore") {
        FamField("What needs doing", c.title, { model.editNewChore(c.copy(title = it.take(200))) })
        FamText("Who does it")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((m, label) in org.famlogic.core.chores.ChoreModes.labels) FamButton(label, { model.editNewChore(c.copy(mode = m, who = emptyList())) }, kind = if (c.mode == m) ButtonKind.Primary else ButtonKind.Secondary)
        }
        if (org.famlogic.core.chores.ChoreModes.needsPeople(c.mode)) {
            FamText(if (c.mode == org.famlogic.core.api.models.ChoreSettings.Mode.fixed) "Which person" else "Which people")
            for (m in s.members.filter { !it.suspended }) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    FamCheckbox(m.membershipId in c.who, { model.toggleWho(m.membershipId) }, label = m.displayName)
                    FamText(m.displayName)
                }
            }
        }
        FamText("Repeats")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((label, rule) in org.famlogic.core.chores.ChoreModes.repeats) FamButton(label, { model.editNewChore(c.copy(repeat = rule)) }, kind = if (c.repeat == rule) ButtonKind.Primary else ButtonKind.Secondary)
        }
        org.famlogic.core.ui.FamDateTimeField("First one", c.start, { model.editNewChore(c.copy(start = it)) })
        FamField("Hours to do it in", c.dueHours, { model.editNewChore(c.copy(dueHours = it)) })
        FamField("Stars for doing it (0 for none)", c.stars, { model.editNewChore(c.copy(stars = it)) })
        Row(verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(c.approval, { model.editNewChore(c.copy(approval = it)) }, label = "A grown-up checks it before stars are paid")
            FamText("A grown-up checks it before stars are paid")
        }
        if (s.dayKinds.isNotEmpty() && org.famlogic.core.chores.ChoreModes.needsPeople(c.mode)) {
            KindChoices("Only on these kinds of day (none ticked means every day)", s.dayKinds, c.onlyKinds, model::toggleOnlyKind)
            KindChoices("Not on these kinds of day", s.dayKinds, c.exceptKinds, model::toggleExceptKind)
            Meta(ChoreLabels.DAYS_HINT)
        }
        EssentialRow(c.essential) { model.editNewChore(c.copy(essential = it)) }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Make the chore", model::saveNewChore, enabled = c.valid)
            FamButton("Cancel", model::cancelNewChore, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun KindChoices(title: String, kinds: List<Pair<String, String>>, chosen: Set<String>, toggle: (String) -> Unit) {
    FamText(title, weight = FontWeight.SemiBold)
    for ((id, name) in kinds) Row(verticalAlignment = Alignment.CenterVertically) {
        FamCheckbox(id in chosen, { toggle(id) }, label = "$title: $name")
        FamText(name)
    }
}

@Composable
private fun EssentialRow(on: Boolean, change: (Boolean) -> Unit) = Row(verticalAlignment = Alignment.CenterVertically) {
    FamSwitch(on, change, label = ChoreLabels.ESSENTIAL)
    FamText(ChoreLabels.ESSENTIAL)
}

/** Change which kinds of day a chore follows. Only the three day fields change; everything else is saved as it was. */
@Composable
private fun DaysCard(model: ChoresModel, s: ChoresState, d: org.famlogic.core.chores.DaysEdit) {
    FamCard(title = "Days for ${d.title}") {
        if (d.settings == null) FamSkeleton(lines = 2)
        else {
            if (s.dayKinds.isNotEmpty()) {
                KindChoices("Only on days that are (none ticked means every day)", s.dayKinds, d.onlyKinds, model::toggleDaysOnly)
                KindChoices("Not on days that are", s.dayKinds, d.exceptKinds, model::toggleDaysExcept)
            }
            EssentialRow(d.essential, model::daysEssential)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::saveDays, enabled = d.settings != null)
            FamButton("Cancel", model::closeDays, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OfferCard(model: ChoresModel, s: ChoresState) {
    val offer = s.offering ?: return
    val others = model.others
    FamCard(title = "Trade ${offer.occurrence.title}") {
        FamText("It stays yours until they agree. A child needs a grown-up to approve too.", color = Fam.colors.muted)
        if (others.isEmpty()) {
            FamBanner(BannerKind.Error, "There is nobody else in this group to trade with.")
        } else {
            FamText("Offer it to")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (m in others) FamButton(m.displayName, { model.offerTo(m.membershipId) }, kind = if (offer.to == m.membershipId) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamField("Stars you pay them when it is done (0 for none)", offer.stars, model::offerStars)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Offer", model::sendOffer, enabled = offer.to.isNotEmpty())
            FamButton("Cancel", model::cancelOffer, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun DeclineCard(model: ChoresModel, s: ChoresState) {
    val d = s.declining ?: return
    FamCard(title = "Why not?") {
        FamText(
            (if (d.credit) "The chore stays done and no stars are paid." else "Everything stays as it was.") + " The reason is kept with the chore.",
            color = Fam.colors.muted,
        )
        FamField("Reason", d.reason, model::reason)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Send", model::sendDecline, enabled = d.reason.isNotBlank())
            FamButton("Cancel", model::cancelDecline, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun Meta(text: String) = FamText(text, style = FamTextStyle.Hint, color = Fam.colors.muted)

package org.famlogic.feature.polls

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Poll
import org.famlogic.core.polls.PollForm
import org.famlogic.core.polls.PollWords
import org.famlogic.core.polls.PollsModel
import org.famlogic.core.polls.ShowResults
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * The polls on one host (a board, a planned meal): each shows its question and options, lets the person vote, add an option or
 * close it when the server says they may, and shows results only when the poll's setting lets this person see them.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PollsBlock(model: PollsModel, names: Map<String, String> = emptyMap()) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (!s.loaded || (s.polls.isEmpty() && !s.canMake)) return
    s.making?.let { MakePoll(it, s.busy == "new", model); return }
    s.sending?.let { p -> s.polls.firstOrNull { it.id == p.pollId }?.let { SendResult(it, p, s.busy == p.pollId, model) }; return }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        for (p in s.polls) {
            FamCard(title = null) {
                FamText(p.question, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                FamText(PollWords.whenText(p) + if (p.multiple) " · Choose as many as you like" else "", style = FamTextStyle.Hint, color = c.muted)
                for (o in p.options) {
                    val mine = o.id in p.myChoices
                    val counts = if (p.resultsVisible) "  ${o.votes ?: 0} · ${PollWords.percent(o.votes, p.voterCount)}%" else ""
                    FamChoice(o.text + counts, mine, { if (p.canVote && s.busy != p.id) model.choose(p, o.id) })
                    val who = o.voters.orEmpty()
                    if (who.isNotEmpty()) FamText(who.joinToString(", ") { names[it] ?: "Someone" }, style = FamTextStyle.Hint, color = c.muted)
                }
                PollWords.hidden(p).takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
                PollWords.voters(p).takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
                if (p.voted && !p.closed) FamText("Your vote is in. You can change it until the poll closes.", style = FamTextStyle.Hint, color = c.muted)
                if (p.allowAdd && p.canVote) {
                    FamField("Add an option", s.adding[p.id].orEmpty(), { model.typeOption(p.id, it) })
                    FamButton("Add", { model.addOption(p) }, kind = ButtonKind.Secondary, enabled = s.adding[p.id].orEmpty().isNotBlank(), busy = s.busy == p.id)
                }
                PollWords.sentText(p.sentTo).takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
                if (p.closed && p.resultsVisible && p.canClose) FamButton("Send the result on", { model.startSend(p) }, kind = ButtonKind.Secondary)
                if (p.canClose) FamButton("Close poll", { model.close(p) }, kind = ButtonKind.Secondary, busy = s.busy == p.id)
            }
        }
        if (s.canMake) FamButton("Make a poll", model::startMaking, kind = ButtonKind.Secondary)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun MakePoll(f: PollForm, busy: Boolean, model: PollsModel) {
    FamCard(title = "Make a poll") {
        FamField("Question", f.question, { model.edit(f.copy(question = it.take(200))) })
        f.options.forEachIndexed { i, o -> FamField("Option ${i + 1}", o, { v -> model.edit(f.copy(options = f.options.mapIndexed { j, x -> if (j == i) v.take(100) else x })) }) }
        if (f.options.size < 20) FamButton("Add another option", { model.edit(f.copy(options = f.options + "")) }, kind = ButtonKind.Secondary)
        FamChoice("People can choose more than one", f.multiple, { model.edit(f.copy(multiple = !f.multiple)) })
        FamChoice("Votes are anonymous", f.anonymous, { model.edit(f.copy(anonymous = !f.anonymous)) })
        FamChoice("People can add options", f.allowAdd, { model.edit(f.copy(allowAdd = !f.allowAdd)) })
        FamText("Show results", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (r in ShowResults.entries) FamChoice(r.label, f.results == r, { model.edit(f.copy(results = r)) })
        }
        FamDateTimeField("Closes (optional)", f.closes, { model.edit(f.copy(closes = it)) })
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Make poll", model::make, enabled = f.canSave, busy = busy)
            FamButton("Cancel", model::cancelMaking, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SendResult(p: Poll, f: org.famlogic.core.polls.PollSend, busy: Boolean, model: PollsModel) {
    FamCard(title = "Send the result on") {
        FamText("Option to send", weight = FontWeight.SemiBold)
        for (o in p.options) FamChoice(o.text, f.optionId == o.id, { model.editSend { it.copy(optionId = o.id) } })
        FamText("Send it to", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (model.onMeal) FamChoice("This meal's servings", f.to == "meal_servings", { model.editSend { it.copy(to = "meal_servings") } })
            FamChoice("The meal plan", f.to == "meal", { model.editSend { it.copy(to = "meal") } })
            FamChoice("A calendar", f.to == "calendar", { model.editSend { it.copy(to = "calendar") } })
        }
        when (f.to) {
            "meal_servings" -> FamText("The number of people who chose the option above becomes the number of servings for this meal. Nothing else about the meal changes.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            "meal" -> {
                FamDateTimeField("Day", f.day, { v -> model.editSend { it.copy(day = v) } }, dateOnly = true)
                FamText("Meal", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for (slot in listOf("Breakfast", "Lunch", "Dinner")) FamChoice(slot, f.slot == slot, { model.editSend { it.copy(slot = slot) } })
                }
            }
            else -> {
                FamText("Calendar", weight = FontWeight.SemiBold)
                for ((id, name) in f.calendars) FamChoice(name, f.calendarId == id, { model.editSend { it.copy(calendarId = id) } })
                FamDateTimeField("Starts", f.start, { v -> model.editSend { it.copy(start = v) } })
                FamDateTimeField("Ends (optional)", f.end, { v -> model.editSend { it.copy(end = v) } })
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Send", model::send, enabled = f.canSend, busy = busy)
            FamButton("Cancel", model::cancelSend, kind = ButtonKind.Secondary)
        }
    }
}

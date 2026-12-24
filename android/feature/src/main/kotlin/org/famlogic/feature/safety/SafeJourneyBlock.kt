package org.famlogic.feature.safety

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
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SafeJourney
import org.famlogic.core.safety.SafeJourneyModel
import org.famlogic.core.safety.SafeJourneyWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Safe Journey: a watched walk or trip with a time limit, chosen watchers, optional check-ins, more time and a manual safe arrival.
 * Nobody is shown as watching until they say so. A position is shared only when chosen, and emergency services are never contacted.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SafeJourneyBlock(model: SafeJourneyModel, others: List<Member>, location: org.famlogic.feature.map.PhoneLocation = org.famlogic.feature.map.NoPhoneLocation) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Safe Journey", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(SafeJourneyWords.ABOUT, style = FamTextStyle.Hint, color = c.muted)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (!s.loaded) { FamSkeleton(lines = 2); return@Column }
        for (j in s.journeys) JourneyRow(model, j, s.more[j.id].orEmpty(), s.busy)
        if (!model.hasActive(s)) {
            val f = s.form
            FamField("Where to, if you want to say", f.destination, { model.edit(f.copy(destination = it.take(80))) })
            FamField("How long, in minutes", f.minutes, { model.edit(f.copy(minutes = it.filter(Char::isDigit).take(4))) }, keyboardType = KeyboardType.Number)
            FamField("Check in every, in minutes (0 for none)", f.every, { model.edit(f.copy(every = it.filter(Char::isDigit).take(4))) }, keyboardType = KeyboardType.Number)
            FamText("Who to ask to watch", weight = FontWeight.SemiBold)
            if (others.isEmpty()) FamText("Nobody else is in this group yet.", style = FamTextStyle.Hint, color = c.muted)
            for (m in others) {
                org.famlogic.core.ui.FamCheckLine(m.membershipId in f.watchers, { model.toggleWatcher(m.membershipId, it) }, "Ask to watch: ${m.displayName}", text = m.displayName)
            }
            org.famlogic.core.ui.FamCheckLine(f.practice, { model.edit(f.copy(practice = it)) }, "Practice journey", text = "Practice journey: ask nobody")
            org.famlogic.core.ui.FamCheckLine(f.share && !f.practice, { model.edit(f.copy(share = it)) }, "Share where I am with the people watching until this ends", text = "Share where I am with the people watching until this ends")
            if (f.share && !f.practice && !location.allowed) FamButton("Allow this phone to share where it is", location::ask, kind = ButtonKind.Secondary)
            FamButton("Start a Safe Journey", model::start, busy = s.busy == "start", enabled = model.canStart(f) && s.busy.isEmpty())
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun JourneyRow(model: SafeJourneyModel, j: SafeJourney, more: String, busy: String) {
    val c = Fam.colors
    val open = j.state == "active" || j.state == "missed"
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText(SafeJourneyWords.headline(j), weight = FontWeight.SemiBold)
        j.position?.let { p -> if (j.state == "active") FamText(org.famlogic.core.safety.SafetyPositionWords.line(p, model.zoneId())) }
        if (j.state == "active") FamText("Due by ${model.clock(j.expiresAt)}.")
        if (j.mine) {
            FamText(SafeJourneyWords.watching(j))
            val waiting = SafeJourneyWords.waiting(j)
            if (waiting.isNotEmpty()) FamText("Not answered yet: ${waiting.joinToString(", ")}.", style = FamTextStyle.Hint, color = c.muted)
            if (open) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Mark this journey as arrived", { model.arrived(j) }, busy = busy == "a${j.id}", enabled = busy.isEmpty())
                    if (j.state == "active") {
                        if (j.checkInEveryMin > 0) FamButton("Check in", { model.checkIn(j) }, kind = ButtonKind.Secondary, busy = busy == "c${j.id}", enabled = busy.isEmpty())
                        FamButton("End without arriving", { model.end(j) }, kind = ButtonKind.Secondary, busy = busy == "e${j.id}", enabled = busy.isEmpty())
                    }
                }
                if (j.state == "active") {
                    FamField("Add minutes", more, { model.typeMore(j.id, it) }, placeholder = "15", keyboardType = KeyboardType.Number)
                    FamButton("Add time", { model.addTime(j) }, kind = ButtonKind.Secondary, busy = busy == "x${j.id}", enabled = busy.isEmpty())
                }
            }
        } else if (open) {
            if (waitingOnMe(j)) FamButton("I will watch", { model.watch(j) }, busy = busy == "w${j.id}", enabled = busy.isEmpty())
            else FamText("You are watching.", style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

/** The web shows "I will watch" while anyone is still unanswered; the server only lets a named watcher act. */
private fun waitingOnMe(j: SafeJourney) = j.watchers.any { it.state == "requested" }

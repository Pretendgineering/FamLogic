package org.famlogic.feature.safety

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.SafetyCheckInRequest
import org.famlogic.core.safety.SafetyModel
import org.famlogic.core.safety.SafetyWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Safety: check in, who I tell, arrival windows and alerts. Sent and seen are shown apart; practice sends nothing. This does not
 * contact emergency services, and the screen says so. Same words as web/src/safety/Safety.svelte.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SafetyCard(model: SafetyModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val others = model.others(s)
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Safety", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (!s.loaded) { FamSkeleton(lines = 3); return@Column }

        FamText("Check in", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        FamText(SafetyWords.NOT_EMERGENCY, style = FamTextStyle.Hint, color = c.muted)
        FamField("A note, if you like", s.checkNote, model::checkNote)
        Row(verticalAlignment = Alignment.CenterVertically) {
            FamCheckbox(s.practice, model::practice, label = "Practice only: send nothing")
            FamText("Practice only: send nothing")
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("I am safe", { model.checkIn(SafetyCheckInRequest.Kind.safe) }, busy = s.busy == "safe", enabled = s.busy.isEmpty() || s.busy == "safe")
            FamButton("I have arrived", { model.checkIn(SafetyCheckInRequest.Kind.arrived) }, kind = ButtonKind.Secondary, busy = s.busy == "arrived", enabled = s.busy.isEmpty() || s.busy == "arrived")
        }

        FamText("Who I tell", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        if (others.isEmpty()) FamText(SafetyWords.NO_OTHERS, color = c.muted)
        else {
            for (m in others) {
                FamText(m.displayName, weight = FontWeight.SemiBold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    val now = s.roles[m.membershipId].orEmpty()
                    for ((value, text) in SafetyWords.roleChoices) FamChoice(text, now == value, { model.role(m.membershipId, value) }, modifier = Modifier.semantics { contentDescription = "$text, ${m.displayName}" })
                }
            }
            FamButton("Save contacts", { model.saveContacts() }, busy = s.busy == "contacts", enabled = s.busy.isEmpty() || s.busy == "contacts")
            FamText(SafetyWords.contactsLine(s.contacts), style = FamTextStyle.Hint, color = c.muted)
        }

        FamText("Arrival windows", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        if (s.plans.isEmpty()) FamText(SafetyWords.NO_PLANS, color = c.muted)
        for (p in s.plans) {
            FamText("${p.label} for ${p.subject}", weight = FontWeight.SemiBold)
            FamText(SafetyWords.planLine(p), style = FamTextStyle.Hint, color = c.muted)
            if (p.setById == model.me) FamButton("Remove ${p.label}", { model.removePlan(p.id) }, kind = ButtonKind.Secondary, busy = s.busy == "rm${p.id}", enabled = s.busy.isEmpty() || s.busy == "rm${p.id}")
        }
        FamText("Add an arrival window", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamField("Name", s.label, model::label)
        FamText("For", style = FamTextStyle.Hint, color = c.muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamChoice("Me", s.subject.isEmpty(), { model.subject("") })
            for (m in others) FamChoice(m.displayName, s.subject == m.membershipId, { model.subject(m.membershipId) })
        }
        FamText("Days", style = FamTextStyle.Hint, color = c.muted)
        for ((i, name) in SafetyWords.dayNames.withIndex()) Row(verticalAlignment = Alignment.CenterVertically) {
            FamCheckbox(i in s.days, { model.day(i, it) }, label = name)
            FamText(name)
        }
        FamField("From", s.start, model::start, placeholder = "15:00")
        FamField("Until", s.end, model::end, placeholder = "16:00")
        FamField("Extra minutes before anyone is told", s.grace, model::grace)
        FamField("Minutes more before the second group is told, 0 for never", s.escalate, model::escalate)
        Row(verticalAlignment = Alignment.CenterVertically) {
            FamCheckbox(s.planPractice, model::planPractice, label = "Practice only: send nothing, arrival window")
            FamText("Practice only: send nothing")
        }
        FamButton("Add arrival window", { model.addPlan() }, busy = s.busy == "plan", enabled = s.busy.isEmpty() || s.busy == "plan")

        FamText("Alerts", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        if (s.alerts.isEmpty()) FamText(SafetyWords.NO_ALERTS, color = c.muted)
        val myName = model.nameOf(model.me)
        for (a in s.alerts) {
            FamText(SafetyWords.alertLine(a, myName) + if (a.practice) " (practice)" else "", weight = FontWeight.SemiBold)
            for (r in a.recipients) {
                FamText(SafetyWords.recipientLine(r), style = FamTextStyle.Hint, color = c.muted)
                if (r.membershipId == model.me && r.acknowledgedAt.isEmpty()) FamButton("I have seen this", { model.acknowledge(a.id) }, kind = ButtonKind.Secondary, busy = s.busy == "ack${a.id}", enabled = s.busy.isEmpty() || s.busy == "ack${a.id}", modifier = Modifier.semantics { contentDescription = "I have seen this, ${a.subject}" })
            }
        }
    }
}

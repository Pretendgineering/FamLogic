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
import org.famlogic.core.api.models.SafetyRide
import org.famlogic.core.api.models.SafetyRideAnswerRequest
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.safety.SafetyPositionWords
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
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
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Safety: check in, who I tell, arrival windows and alerts. Sent and seen are shown apart; practice sends nothing. This does not
 * contact emergency services, and the screen says so. Same words as web/src/safety/Safety.svelte.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SafetyCard(model: SafetyModel, location: org.famlogic.feature.map.PhoneLocation = org.famlogic.feature.map.NoPhoneLocation) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val others = model.others(s)
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Safety", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (!s.loaded) { FamSkeleton(lines = 3); return@Column }

        FamText("SOS", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        FamText(SafetyWords.SOS_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        if (!location.allowed) FamButton("Allow this phone to share where it is", location::ask, kind = ButtonKind.Secondary)
        if (s.counting > 0) {
            FamText("Sending in ${s.counting}. Press Cancel to stop it.", modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            FamButton("Cancel", model::cancelSos, kind = ButtonKind.Secondary)
        } else {
            Row(verticalAlignment = Alignment.CenterVertically) {
                FamSwitch(s.sosPractice, model::sosPractice, label = "Practice SOS: send nothing")
                FamText("Practice SOS: send nothing")
            }
            SosHoldButton(model::beginSos, enabled = s.busy.isEmpty())
            FamText(SafetyWords.SOS_HOW, style = FamTextStyle.Hint, color = c.muted)
        }
        if (s.contacts.isEmpty()) FamText("Nobody is chosen under Who I tell, so an SOS would reach nobody.", style = FamTextStyle.Hint, color = c.muted)
        for (x in s.sos) {
            FamText((if (x.subjectId == model.me) "Your SOS" else "SOS from ${x.subject}") + (if (x.practice) " (practice)" else "") + (if (x.state == SafetySos.State.resolved) " (ended)" else "") + (if (x.note.isNotEmpty()) ": ${x.note}" else ""), weight = FontWeight.SemiBold)
            for (r in x.recipients) FamText(SafetyWords.sosRecipientLine(r), style = FamTextStyle.Hint, color = c.muted)
            x.position?.let { p -> if (x.state == SafetySos.State.active) FamText(SafetyPositionWords.line(p)) }
            if (x.state == SafetySos.State.active && x.subjectId == model.me && x.recipients.isEmpty()) FamText("Nobody was told.", style = FamTextStyle.Hint, color = c.muted)
            if (x.state == SafetySos.State.active && x.subjectId == model.me) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("I am OK", { model.endSos(x) }, busy = s.busy == "ok${x.id}")
                FamButton("Send again", { model.sosAgain(x) }, kind = ButtonKind.Secondary, busy = s.busy == "sos")
            } else if (x.state == SafetySos.State.active) {
                val links = androidx.compose.ui.platform.LocalUriHandler.current
                val call = s.phones[x.subjectId]?.let { SafetyWords.phoneHref(it) }.orEmpty()
                if (call.isNotEmpty()) FamButton("Call ${x.subject}", { runCatching { links.openUri(call) } }, kind = ButtonKind.Secondary)
                x.position?.let { p -> FamButton("Directions to ${x.subject}", { runCatching { links.openUri(SafetyWords.directionsHref(p)) } }, kind = ButtonKind.Secondary) }
                FamButton("I have seen it", { model.seeSos(x) }, kind = ButtonKind.Secondary, busy = s.busy == "se${x.id}", modifier = Modifier.semantics { contentDescription = "I have seen it, ${x.subject}" })
                FamField("Minutes until you get there", s.eta[x.id].orEmpty(), { model.eta(x.id, it) })
                org.famlogic.core.ui.FamCheckLine(x.id in s.shareDistance, { model.shareDistance(x.id, it) }, "Show ${x.subject} how far away I am", SafetyWords.SHARE_DISTANCE.format(x.subject))
                FamButton("On my way", { model.onMyWaySos(x) }, busy = s.busy == "om${x.id}", modifier = Modifier.semantics { contentDescription = "On my way, ${x.subject}" })
            }
        }

        FamText("Check in", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        FamText(SafetyWords.NOT_EMERGENCY, style = FamTextStyle.Hint, color = c.muted)
        FamField("A note, if you like", s.checkNote, model::checkNote)
        Row(verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(s.practice, model::practice, label = "Practice only: send nothing")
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
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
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
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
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
            FamSwitch(s.planPractice, model::planPractice, label = "Practice only: send nothing, arrival window")
            FamText("Practice only: send nothing")
        }
        FamButton("Add arrival window", { model.addPlan() }, busy = s.busy == "plan", enabled = s.busy.isEmpty() || s.busy == "plan")

        FamText("Nudges", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        FamText("Send to", style = FamTextStyle.Hint, color = c.muted)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (m in others) FamChoice(m.displayName, s.nudgeTo == m.membershipId, { model.nudgeTo(m.membershipId) }, modifier = Modifier.semantics { contentDescription = "Nudge ${m.displayName}" })
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((kind, text) in SafetyWords.nudgeLabels) FamButton(text, { model.nudge(kind) }, kind = ButtonKind.Secondary, enabled = s.nudgeTo.isNotEmpty() && s.busy.isEmpty(), busy = s.busy == "n${kind.value}")
        }
        if (s.nudges.isEmpty()) FamText("No nudges for you yet.", color = c.muted)
        for (n in s.nudges) {
            FamText(SafetyWords.nudgeLine(n))
            if (!n.seen) FamButton("Dismiss", { model.dismissNudge(n.id) }, kind = ButtonKind.Secondary, busy = s.busy == "s${n.id}", modifier = Modifier.semantics { contentDescription = "Dismiss, ${SafetyWords.nudgeLine(n)}" })
        }

        FamText("Pick me up", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        FamText(SafetyWords.RIDE_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        FamField("Where, and anything else", s.rideNote, model::rideNote)
        FamText("Ask", style = FamTextStyle.Hint, color = c.muted)
        for (m in others) Row(verticalAlignment = Alignment.CenterVertically) {
            FamCheckbox(m.membershipId in s.rideTo, { model.rideTo(m.membershipId, it) }, label = "Ask ${m.displayName}")
            FamText(m.displayName)
        }
        FamButton("Ask for a lift", model::askForLift, enabled = s.rideTo.isNotEmpty() && s.busy.isEmpty(), busy = s.busy == "ride")
        if (s.rides.isEmpty()) FamText("No lift requests yet.", color = c.muted)
        for (r in s.rides) {
            FamText((if (r.askerId == model.me) "You asked" else "${r.asker} asks") + " for a lift" + (if (r.note.isNotEmpty()) ": ${r.note}" else "") + " (${SafetyWords.rideStatus(r)})", weight = FontWeight.SemiBold)
            for (a in r.answers) FamText(SafetyWords.rideAnswerLine(a), style = FamTextStyle.Hint, color = c.muted)
            if (r.status == SafetyRide.Status.open && r.askerId == model.me) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("I was picked up", { model.endLift(r, true) }, kind = ButtonKind.Secondary)
                FamButton("Cancel", { model.endLift(r, false) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Cancel the lift request" })
            } else if (r.status == SafetyRide.Status.open) {
                FamField("Minutes until you get there", s.eta[r.id].orEmpty(), { model.eta(r.id, it) })
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("On my way", { model.answerLift(r, SafetyRideAnswerRequest.Answer.on_my_way) }, modifier = Modifier.semantics { contentDescription = "On my way, lift for ${r.asker}" })
                    FamButton("I cannot", { model.answerLift(r, SafetyRideAnswerRequest.Answer.cannot) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "I cannot, lift for ${r.asker}" })
                }
            }
        }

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

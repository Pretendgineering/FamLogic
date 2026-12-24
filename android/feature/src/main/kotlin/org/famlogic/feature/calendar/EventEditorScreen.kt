package org.famlogic.feature.calendar

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import org.famlogic.core.calendar.ChangeScope
import org.famlogic.core.calendar.CalendarModel
import org.famlogic.core.calendar.EventEditorModel
import org.famlogic.core.calendar.EventTarget
import org.famlogic.core.calendar.Repeat
import org.famlogic.core.calendar.RepeatChoice
import org.famlogic.core.calendar.ShareWith
import org.famlogic.core.calendar.reminderLabel
import org.famlogic.core.calendar.reminderOptions
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Opens an editor model for the target and shows it; closes itself when the change is saved. */
@Composable
fun EventEditorScreen(calendar: CalendarModel, target: EventTarget) {
    val editor = remember(target) { calendar.editorFor(target) } ?: return
    val form by editor.state.collectAsState()
    LaunchedEffect(form.done) { if (form.done) calendar.editorDone() }
    val applied by (editor.proposals?.state ?: remember { kotlinx.coroutines.flow.MutableStateFlow(org.famlogic.core.calendar.ProposalsState()) }).collectAsState()
    LaunchedEffect(applied.applied) { if (applied.applied) calendar.editorDone() }
    EventEditor(editor, polls = calendar.polls, onClose = { calendar.edit(null) }, names = calendar.state.collectAsState().value.people.associate { it.membershipId to it.displayName })
}

/** Add an event, or change one. For a repeating event the person first says how much to change. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EventEditor(editor: EventEditorModel, polls: org.famlogic.core.polls.PollsModel? = null, names: Map<String, String> = emptyMap(), onClose: () -> Unit) {
    val s by editor.state.collectAsState()
    val loaded = s.event
    val ad = s.allDay
    FamCard(title = if (editor.isNew) "Add event" else "Change event") {
        if (s.loadError.isNotEmpty()) FamBanner(BannerKind.Error, s.loadError)
        if (s.loading) {
            FamSkeleton(lines = 3)
            return@FamCard
        }
        s.offers?.let { OffersSection(editor, it); return@FamCard }
        if (s.recurring) {
            FamText("This event repeats. Change", weight = FontWeight.SemiBold)
            for (sc in ChangeScope.entries) FamChoice(sc.label, s.scope == sc, { editor.scope(sc) })
        }
        FamField("Title", s.title, editor::title)
        if (loaded == null || s.scope != ChangeScope.Occurrence) {
            FamText("Calendar", weight = FontWeight.SemiBold)
            for (c in editor.writable) {
                FamChoice(c.name, s.calendarId == c.id, { editor.calendar(c.id) }, leading = { Dot(c.color.value, 16) })
            }
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(ad, { editor.allDay(it) }, label = "All day", enabled = loaded == null)
            FamText("All day", modifier = Modifier.weight(1f))
        }
        FamDateTimeField(if (ad) "First day" else "Starts", s.start, editor::start, dateOnly = ad)
        FamDateTimeField(if (ad) "Last day" else "Ends", s.end, editor::end, dateOnly = ad)
        if (!ad) FamText("Times are in ${editor.zone}.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (!s.recurring || s.scope != ChangeScope.Occurrence) {
            FamText("Repeat", weight = FontWeight.SemiBold)
            for (r in Repeat.entries) FamChoice(r.label, s.repeat == RepeatChoice.Preset(r), { editor.repeat(RepeatChoice.Preset(r)) })
            (s.repeat as? RepeatChoice.Custom)?.let { FamChoice(it.label, true, {}) }
            FamText("Remind", weight = FontWeight.SemiBold)
            for (m in reminderOptions(s.reminders)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    FamSwitch(m in s.reminders, { editor.remind(m, it) }, label = reminderLabel(m))
                    FamText(reminderLabel(m), modifier = Modifier.weight(1f))
                }
            }
            FamText("Goes to you and to invited people who have not said no, within five minutes of the time.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            if (s.reminders.isNotEmpty() && s.dayKinds.isNotEmpty()) {
                FamText("Only remind people on these kinds of day (none ticked means every day):", style = FamTextStyle.Hint, color = Fam.colors.muted)
                for ((id, name) in s.dayKinds) Row(verticalAlignment = Alignment.CenterVertically) {
                    FamSwitch(id in s.onlyKinds, { editor.onlyKind(id, it) }, label = "Only remind on $name")
                    FamText(name, modifier = Modifier.weight(1f))
                }
                FamText("Do not remind people on these kinds of day:", style = FamTextStyle.Hint, color = Fam.colors.muted)
                for ((id, name) in s.dayKinds) Row(verticalAlignment = Alignment.CenterVertically) {
                    FamSwitch(id in s.exceptKinds, { editor.exceptKind(id, it) }, label = "Do not remind on $name")
                    FamText(name, modifier = Modifier.weight(1f))
                }
                FamText("Someone whose kind of day is not known is still reminded.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            if (s.held.isNotEmpty()) FamText("Held for you because of your kind of day: ${s.held.joinToString(", ")}.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        }
        FamField("Place", s.location, editor::location)
        FamField("Category (optional)", s.category, editor::category)
        FamField("Notes", s.notes, editor::notes, singleLine = false)
        if (loaded == null) {
            FamText("Share with", weight = FontWeight.SemiBold)
            for (w in ShareWith.entries) FamChoice(w.label, s.share == w, { editor.share(w) })
        }
        editor.invites?.let { InvitesSection(it, editor.hasDate) }
        editor.rides?.let { RidesSection(it, editor.hasDate) }
        editor.leaveBy?.let { LeaveBySection(it) }
        editor.proposals?.let { ProposalsSection(it) }
        val eventId = editor.eventId
        if (polls != null && eventId != null) {
            LaunchedEffect(eventId) { polls.open(editor.groupId, eventId, "") }
            org.famlogic.feature.polls.PollsBlock(polls, names)
        }
        if (s.warn.isNotEmpty()) FamBanner(BannerKind.Warn, s.warn)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2)), modifier = Modifier.padding(top = Fam.space(2))) {
            FamButton(if (s.warn.isNotEmpty()) "Save anyway" else if (loaded == null) "Add event" else "Save", { editor.save(s.warn.isNotEmpty()) }, busy = s.busy)
            if (loaded != null && s.recurring && editor.hasDate) FamButton("Cancel this date", { editor.cancelDate() }, kind = ButtonKind.Secondary, enabled = !s.busy)
            if (loaded != null) FamButton(if (s.confirmDelete) "Delete all dates. Sure?" else if (s.recurring) "Delete all" else "Delete", { editor.delete() }, kind = ButtonKind.Danger, enabled = !s.busy)
            FamButton("Close", onClose, kind = ButtonKind.Secondary)
        }
    }
}

/** Who is invited, and for an invited person their own answer. Shown for an existing event the person can see or change invitations for. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun InvitesSection(model: org.famlogic.core.calendar.InvitesModel, hasDate: Boolean) {
    val s by model.state.collectAsState()
    if (s.loading || !s.visible) return
    val c = Fam.colors
    FamText("Invitations", style = FamTextStyle.Card)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (s.dueAt != null && !model.canEdit) FamText(org.famlogic.core.calendar.answerByText(s.dueAt), style = FamTextStyle.Hint, color = c.muted)
    model.mine?.let { mine ->
        val current = model.current()
        FamText("You are invited${if (mine.required) " and are needed there" else ""}. Your answer: ${current.label}")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (r in org.famlogic.core.calendar.Rsvp.answers) FamButton(r.label, { model.answer(r) }, kind = if (current == r) ButtonKind.Primary else ButtonKind.Secondary, enabled = !s.busy)
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("-", { model.guests(s.guests - 1) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Fewer guests" })
            FamText("${s.guests} extra guest${if (s.guests == 1) "" else "s"}", modifier = Modifier.semantics { contentDescription = "Extra guests: ${s.guests}" })
            FamButton("+", { model.guests(s.guests + 1) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "More guests" })
        }
        if (hasDate) Row(verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(s.thisDateOnly, model::thisDateOnly, label = "Answer for this date only")
            FamText("Answer for this date only", modifier = Modifier.weight(1f))
        }
    }
    if (model.canEdit) {
        FamText(model.summary(), color = c.muted)
        for (m in model.candidates) {
            val p = s.picked[m.membershipId]
            Row(verticalAlignment = Alignment.CenterVertically) {
                FamCheckbox(p?.on == true, { model.pick(m.membershipId, it) }, label = "Invite ${m.displayName}")
                FamText(m.displayName, modifier = Modifier.weight(1f))
                model.answerLabel(m.membershipId)?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
            }
            if (p?.on == true) Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(start = Fam.space(5))) {
                FamCheckbox(p.required, { model.needed(m.membershipId, it) }, label = "${m.displayName} is needed")
                FamText("Needed", modifier = Modifier.weight(1f))
            }
        }
        org.famlogic.core.ui.FamDateTimeField("Answer by (optional)", s.dueInput, model::dueInput)
        FamButton(if (s.dueInput.isBlank()) "No deadline" else "Save deadline", model::saveDue, kind = ButtonKind.Secondary, busy = s.busy)
        FamButton("Save invitations", model::save, kind = ButtonKind.Secondary, busy = s.busy)
        if (s.saved.isNotEmpty()) FamText(s.saved, style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { contentDescription = s.saved })
        FamText("Invited people can open this event but not the rest of its calendar. Who it is shared with is set separately.", style = FamTextStyle.Hint, color = c.muted)
    }
}

/** Who is driving: a drop-off and a pickup, each with a driver, a request waiting on someone, and a record. Seeing a driver shows no location. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RidesSection(model: org.famlogic.core.calendar.RidesModel, hasDate: Boolean) {
    val s by model.state.collectAsState()
    if (s.loading || !s.visible) return
    val c = Fam.colors
    FamText("Who is driving", style = FamTextStyle.Card)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (hasDate) Row(verticalAlignment = Alignment.CenterVertically) {
        FamSwitch(s.thisDateOnly, model::thisDateOnly, label = "This date only")
        FamText("This date only", modifier = Modifier.weight(1f))
    }
    for ((leg, label) in org.famlogic.core.calendar.RideWords.legs) {
        val p = model.prompts(leg)
        FamText(label, weight = FontWeight.SemiBold)
        FamText(org.famlogic.core.calendar.RideWords.text(model.ride(leg), model::nameOf, model.me))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (p.offer) FamButton("I will drive", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.offer) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "I will drive, $label" })
            if (p.answer) {
                FamButton("Yes, I will drive", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.accept) }, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Yes, I will drive, $label" })
                FamButton("No", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.decline) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "No, $label" })
            }
            if (p.stepDown) FamButton("I cannot drive", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.step_down) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "I cannot drive, $label" })
        }
        if (p.swap || p.ask) {
            FamText("Who for ${label.lowercase()}", style = FamTextStyle.Hint, color = c.muted)
            org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (m in model.others) FamChoice(m.displayName, s.chosen[leg] == m.membershipId, { model.choose(leg, m.membershipId) })
            }
            if (p.swap) FamButton("Hand over", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.swap) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Hand over, $label" })
            else FamButton("Ask", { model.act(leg, org.famlogic.core.api.models.CalendarRideRequest.Action.ask) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Ask, $label" })
        }
    }
    if (s.data.log.isNotEmpty()) {
        FamText("Record", weight = FontWeight.SemiBold)
        for (e in s.data.log) FamText(org.famlogic.core.calendar.RideWords.logLine(e, model::nameOf), style = FamTextStyle.Hint, color = c.muted)
    }
    FamText(org.famlogic.core.calendar.RideWords.PRIVACY, style = FamTextStyle.Hint, color = c.muted)
}

/** When to leave (06Q): minutes to get there, typed or taken from a saved trip, time to get ready and time to spare. No location is read. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LeaveBySection(model: org.famlogic.core.calendar.LeaveByModel) {
    val s by model.state.collectAsState()
    if (s.loading || (!model.canEdit && s.current.travelMinutes == null)) return
    FamText("When to leave", style = FamTextStyle.Card)
    org.famlogic.core.calendar.LeaveByWords.text(s.current).takeIf { it.isNotEmpty() }?.let { FamText(it, color = Fam.colors.muted) }
    if (!model.canEdit) return
    if (s.trips.isNotEmpty()) {
        FamText("Use a saved trip", style = FamTextStyle.Hint, color = Fam.colors.muted)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamChoice("Type the minutes", s.trip.isEmpty(), { model.trip("") })
            for (j in s.trips) FamChoice("${j.name} (${j.minutes} min)", s.trip == j.id, { model.trip(j.id) })
        }
    }
    if (s.trip.isEmpty()) FamField("Minutes to get there", s.travel, model::travel)
    FamField("Minutes to get ready (10 if empty)", s.prep, model::prep)
    FamField("Minutes to spare (5 if empty)", s.buffer, model::buffer)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (s.saved.isNotEmpty()) FamBanner(BannerKind.Info, s.saved)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save when to leave", { model.save() }, kind = ButtonKind.Secondary, busy = s.busy)
        if (s.current.travelMinutes != null) FamButton("Remove", { model.clear() }, kind = ButtonKind.Secondary, enabled = !s.busy)
    }
}

/** Another time for an event (06Q): propose a time, answer yes or no, and for someone who may edit it move the event there. Same words as web/src/calendar/EventProposals.svelte. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ProposalsSection(model: org.famlogic.core.calendar.ProposalsModel) {
    val s by model.state.collectAsState()
    if (!model.canEdit && s.proposals.isEmpty()) return
    FamText("Other times", style = FamTextStyle.Card)
    for (p in s.proposals) {
        FamText(org.famlogic.core.calendar.ProposalWords.timeText(p.start, p.end), weight = FontWeight.SemiBold)
        if (p.allDates == true) FamText("Every date, at this time of day", style = FamTextStyle.Hint, color = Fam.colors.muted)
        FamText(org.famlogic.core.calendar.ProposalWords.standing(p), style = FamTextStyle.Hint, color = Fam.colors.muted)
        p.votes?.forEach { v -> FamText("${model.nameOf(v.memberId)}: ${v.vote.value}" + if (v.clash) ", overlaps something of theirs" else "", style = FamTextStyle.Hint, color = Fam.colors.muted) }
        val label = org.famlogic.core.calendar.ProposalWords.timeText(p.start, p.end)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (s.invited) {
                FamButton("Works for me", { model.vote(p.id, true) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Works for me, $label" })
                FamButton("Does not work", { model.vote(p.id, false) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Does not work, $label" })
            }
            if (model.canEdit) FamButton("Move the event here", { model.apply(p.id) }, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Move the event here, $label" })
            if (model.canEdit || model.mine(p)) FamButton("Withdraw", { model.withdraw(p.id) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Withdraw, $label" })
        }
    }
    if (model.canEdit) {
        if (model.canChangeEvery) {
            Row(Modifier.clickable { model.everyDate(!s.everyDate) }, verticalAlignment = Alignment.CenterVertically) {
                org.famlogic.core.ui.FamSwitch(s.everyDate, model::everyDate, label = "Change the time of every date")
                FamText("Change the time of every date")
            }
        }
        if (s.everyDate && model.canChangeEvery) FamField("New time for every date (such as 18:30)", s.newTime, model::newTime)
        else org.famlogic.core.ui.FamDateTimeField("Propose another " + if (model.allDay) "date" else "date and time", s.when_, model::`when`, dateOnly = model.allDay)
        FamButton("Propose this time", { model.propose() }, kind = ButtonKind.Secondary, busy = s.busy)
    }
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
}

/** After a new event is saved: checklists the family linked to this kind of event. Nothing is added until the person says yes. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OffersSection(editor: EventEditorModel, o: org.famlogic.core.calendar.ChecklistOffers) {
    FamText("Add a checklist for ${o.title}?", style = FamTextStyle.Card)
    for (t in o.templates) {
        FamText(t.name, weight = FontWeight.SemiBold)
        FamText(org.famlogic.core.calendar.OfferWords.things(t.items.size), style = FamTextStyle.Hint, color = Fam.colors.muted)
        when (t.id) {
            in o.added -> FamText("Added to your tasks.", color = Fam.colors.muted)
            in o.skipped -> FamText("Skipped.", color = Fam.colors.muted)
            else -> FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Add it", { editor.addOffer(t) }, enabled = !o.busy, modifier = Modifier.semantics { contentDescription = "Add ${t.name}" })
                FamButton("Not now", { editor.skipOffer(t) }, kind = ButtonKind.Secondary, enabled = !o.busy, modifier = Modifier.semantics { contentDescription = "Not now, ${t.name}" })
            }
        }
    }
    if (o.error.isNotEmpty()) FamBanner(BannerKind.Error, o.error)
    FamButton("Done", { editor.finishOffers() }, kind = if (o.open.isEmpty()) ButtonKind.Primary else ButtonKind.Secondary)
}

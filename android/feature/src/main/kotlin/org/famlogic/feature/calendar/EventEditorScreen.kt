package org.famlogic.feature.calendar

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
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Opens an editor model for the target and shows it; closes itself when the change is saved. */
@Composable
fun EventEditorScreen(calendar: CalendarModel, target: EventTarget) {
    val editor = remember(target) { calendar.editorFor(target) } ?: return
    val form by editor.state.collectAsState()
    LaunchedEffect(form.done) { if (form.done) calendar.editorDone() }
    EventEditor(editor, onClose = { calendar.edit(null) })
}

/** Add an event, or change one. For a repeating event the person first says how much to change. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EventEditor(editor: EventEditorModel, onClose: () -> Unit) {
    val s by editor.state.collectAsState()
    val loaded = s.event
    val ad = s.allDay
    FamCard(title = if (editor.isNew) "Add event" else "Change event") {
        if (s.loadError.isNotEmpty()) FamBanner(BannerKind.Error, s.loadError)
        if (s.loading) {
            FamSkeleton(lines = 3)
            return@FamCard
        }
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
            FamCheckbox(ad, { editor.allDay(it) }, label = "All day", enabled = loaded == null)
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
                    FamCheckbox(m in s.reminders, { editor.remind(m, it) }, label = reminderLabel(m))
                    FamText(reminderLabel(m), modifier = Modifier.weight(1f))
                }
            }
            FamText("Goes to you and to invited people who have not said no, within five minutes of the time.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        }
        FamField("Place", s.location, editor::location)
        FamField("Notes", s.notes, editor::notes, singleLine = false)
        if (loaded == null) {
            FamText("Share with", weight = FontWeight.SemiBold)
            for (w in ShareWith.entries) FamChoice(w.label, s.share == w, { editor.share(w) })
        }
        editor.invites?.let { InvitesSection(it, editor.hasDate) }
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
            FamCheckbox(s.thisDateOnly, model::thisDateOnly, label = "Answer for this date only")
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
        FamButton("Save invitations", model::save, kind = ButtonKind.Secondary, busy = s.busy)
        if (s.saved.isNotEmpty()) FamText(s.saved, style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { contentDescription = s.saved })
        FamText("Invited people can open this event but not the rest of its calendar. Who it is shared with is set separately.", style = FamTextStyle.Hint, color = c.muted)
    }
}

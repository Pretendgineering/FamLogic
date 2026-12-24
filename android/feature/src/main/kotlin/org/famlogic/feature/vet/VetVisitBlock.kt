package org.famlogic.feature.vet

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.vet.VetVisitModel
import org.famlogic.core.vet.VetVisitWords

/** "Record a vet visit": what happened, which vet, and, if wanted, one calendar entry for the next appointment. Shown in place of the care buttons while open. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun VetVisitForm(model: VetVisitModel, onRecorded: () -> Unit) {
    val s by model.state.collectAsState()
    val f = s.form
    val c = Fam.colors
    FamText("Record a vet visit", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    FamField("What happened", f.note, { model.edit(f.copy(note = it.take(400))) }, singleLine = false)
    if (s.contacts.isNotEmpty()) {
        FamText("Which vet", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamChoice("Not saying", f.contact.isEmpty(), { model.edit(f.copy(contact = "")) })
            for (k in s.contacts) FamChoice(k.name, f.contact == k.id, { model.edit(f.copy(contact = k.id)) })
        }
    }
    if (s.calendars.isNotEmpty()) {
        FamChoice("Put the next appointment on the calendar", f.putOnCalendar, { model.edit(f.copy(putOnCalendar = !f.putOnCalendar)) })
    }
    if (f.putOnCalendar) {
        FamDateTimeField("Date", f.date, { model.edit(f.copy(date = it)) }, dateOnly = true)
        FamField("Time, if you know it", f.time, { model.edit(f.copy(time = it.take(5))) }, placeholder = "14:30")
        FamText("Calendar", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (k in s.calendars) FamChoice(k.name, f.calendar == k.id, { model.edit(f.copy(calendar = k.id)) })
        }
        FamText("Remind me", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((minutes, label) in VetVisitWords.reminders) FamChoice(label, f.remindMinutes == minutes, { model.edit(f.copy(remindMinutes = minutes)) })
        }
    }
    FamText(VetVisitWords.preview(f, s.calendars), style = FamTextStyle.Hint, color = c.muted)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Cancel", model::cancel, kind = ButtonKind.Secondary)
        FamButton("Record the visit", { model.save(onRecorded) }, busy = s.busy, enabled = model.canSave(s) && !s.busy)
    }
}

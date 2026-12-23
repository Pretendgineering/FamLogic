package org.famlogic.feature.quickadd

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
import org.famlogic.core.quickadd.QuickAddModel
import org.famlogic.core.quickadd.QuickAddPlan
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Quick add: say it in your own words, see what was understood, fix day, time and people, then save. Nothing is written until Save. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun QuickAddCard(model: QuickAddModel, onClose: () -> Unit) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Quick add", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamField("Say it in your own words", s.text, model::text, placeholder = "Dentist Friday at 3pm")
        FamButton("Preview", model::read, kind = ButtonKind.Secondary, busy = s.busy && s.preview == null, enabled = s.text.isNotBlank() && !s.busy)
        val p = s.preview
        val d = s.draft
        if (p != null && d != null) {
            FamText("Add as", weight = FontWeight.SemiBold)
            FamChoice("A task", d.destination == "task", { model.destination("task") })
            FamChoice("An event", d.destination == "event", { model.destination("event") })
            FamField("Title", d.title, model::title)
            FamDateTimeField("Day", d.date, model::date, dateOnly = true)
            FamField("Time (hours and minutes)", d.time, model::time, placeholder = "15:00")
            if (d.repeat.isNotEmpty()) {
                FamText(QuickAddPlan.repeatWords(d.repeat), style = FamTextStyle.Hint, color = c.muted)
                FamButton("Do not repeat", model::noRepeat, kind = ButtonKind.Secondary)
            }
            if (d.destination == "event") {
                if (s.calendars.size > 1) {
                    FamText("Calendar", weight = FontWeight.SemiBold)
                    for (cal in s.calendars) FamChoice(cal.name, s.calendarId == cal.id, { model.calendar(cal.id) })
                }
                if (s.calendarId.isEmpty()) FamBanner(BannerKind.Error, "There is no calendar here you can add events to.")
            }
            val asksWho = (p.questions ?: emptyList()).any { it.field.value == "person" }
            if (asksWho || d.people.isNotEmpty()) {
                FamText(if (d.destination == "event") "Invite" else "For", weight = FontWeight.SemiBold)
                for (m in s.members) FamCheckbox(m.membershipId in d.people, { model.person(m.membershipId, it) }, m.displayName)
            }
            for (q in p.questions ?: emptyList()) FamText(q.message, weight = FontWeight.SemiBold)
            val todo = model.missing()
            if (todo.isNotEmpty()) FamText("Still needed: ${todo.joinToString(", ")}.", style = FamTextStyle.Hint, color = c.muted)
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (p != null) FamButton("Save", model::save, busy = s.busy && s.preview != null, enabled = model.canSave())
            FamButton(if (s.note.isNotEmpty()) "Done" else "Cancel", onClose, kind = ButtonKind.Secondary)
        }
    }
}

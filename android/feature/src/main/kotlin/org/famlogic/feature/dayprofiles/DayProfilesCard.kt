package org.famlogic.feature.dayprofiles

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
import org.famlogic.core.dayprofiles.DayProfilesModel
import org.famlogic.core.dayprofiles.DayWords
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

/** Day profiles: kinds of day (School day, Sick day) and the rules and dates that set them for a person or the group. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DayProfilesCard(model: DayProfilesModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val kinds = s.kinds
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Day profiles", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamText(DayWords.INTRO, style = FamTextStyle.Hint, color = c.muted)
        if (kinds == null) return@Column
        if (kinds.profiles.isEmpty()) {
            FamText(if (kinds.canMake) "No kinds of day yet. Add School day, Sick day or any other below." else "No kinds of day yet. A grown-up can add some.", style = FamTextStyle.Hint, color = c.muted)
        }
        for (p in kinds.profiles) {
            FamText(p.name, weight = FontWeight.SemiBold)
            if (kinds.canMake) FamButton("Remove kind of day ${p.name}", { model.retire(p.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
        if (kinds.canMake) {
            FamField("New kind of day", s.newName, model::newName)
            FamField("Color (such as #3366aa)", s.newColor, model::newColor)
            FamButton("Add kind of day", model::addKind, enabled = !s.busy && s.newName.isNotBlank())
        }
        if (kinds.profiles.isEmpty()) return@Column

        FamText("Days", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (kinds.canAssign) {
            FamText("For", style = FamTextStyle.Hint, color = c.muted)
            FamChoice("Me", s.who == kinds.me, { model.choosePerson(kinds.me) })
            for (m in s.members.filter { it.membershipId != kinds.me }) FamChoice(m.displayName, s.who == m.membershipId, { model.choosePerson(m.membershipId) })
            FamChoice("Everyone in the group", s.who == DayWords.GROUP, { model.choosePerson(DayWords.GROUP) })
        }
        if (s.who != DayWords.GROUP) {
            FamText("The next 14 days", weight = FontWeight.SemiBold)
            for (d in s.days) {
                FamText("${d.date}: ${model.label(d)}" + if (d.conflict) ". Two settings disagree here; the newest is used." else "")
            }
        }
        FamText("What is set", weight = FontWeight.SemiBold)
        if (s.assignments.rules.size + s.assignments.overrides.size == 0) FamText("Nothing is set.", style = FamTextStyle.Hint, color = c.muted)
        val mayRemove = model.canSetHere(s)
        for (o in s.assignments.overrides) {
            FamText("${model.nameOf(o.profileId)}, ${o.from} to ${o.to}, above the usual week (${model.personName(o.subject)})")
            if (mayRemove || o.subject == kinds.me) FamButton("Remove ${model.nameOf(o.profileId)} from ${o.from}", { model.remove(o.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
        for (r in s.assignments.rules) {
            FamText("${model.nameOf(r.profileId)}: ${DayWords.when_(r.weekdays, r.from, r.to)} (${model.personName(r.subject)})")
            if (mayRemove || r.subject == kinds.me) FamButton("Remove ${model.nameOf(r.profileId)} rule", { model.remove(r.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }

        if (mayRemove) {
            FamText("Set a kind of day", weight = FontWeight.SemiBold)
            for (p in kinds.profiles) FamChoice(p.name, s.kindId == p.id, { model.chooseKind(p.id) })
            FamCheckbox(s.aboveRules, model::above, "Just for these dates, above the usual week")
            if (!s.aboveRules) {
                FamText("Days of the week (none ticked means every day)", style = FamTextStyle.Hint, color = c.muted)
                for ((i, n) in DayWords.dayNames.withIndex()) FamCheckbox(i in s.weekdays, { model.toggleDay(i) }, n)
            }
            FamDateTimeField(if (s.aboveRules) "First day" else "From (optional)", s.from, model::from, dateOnly = true)
            FamDateTimeField(if (s.aboveRules) "Last day (optional)" else "To (optional)", s.to, model::to, dateOnly = true)
            s.preview?.let { p ->
                FamText("What would change in the next 14 days", weight = FontWeight.SemiBold)
                if (p.changes.isEmpty()) FamText("Nothing would change.", style = FamTextStyle.Hint, color = c.muted)
                for (ch in p.changes) FamText("${ch.date}: ${model.label(ch.before)} becomes ${model.label(ch.after)}")
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("See what changes", model::look, kind = ButtonKind.Secondary, enabled = !s.busy && model.ready(s))
                FamButton("Save", model::save, enabled = !s.busy && model.ready(s))
            }
        }
    }
}

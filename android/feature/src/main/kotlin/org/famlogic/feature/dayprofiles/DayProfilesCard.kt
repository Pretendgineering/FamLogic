package org.famlogic.feature.dayprofiles

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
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
import org.famlogic.core.ui.FamSwitch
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
            if (p.handover == true) FamText("Change of home", style = FamTextStyle.Hint, color = c.muted)
            if (p.handover == true && kinds.canAssign) {
                FamField("Packing note for ${p.name}", s.packing[p.id] ?: p.packing.orEmpty(), { model.typePacking(p.id, it) }, placeholder = "Swim kit, school bag, charger")
                FamButton("Save packing note for ${p.name}", { model.savePacking(p) }, kind = ButtonKind.Secondary, enabled = !s.busy)
            }
            if (kinds.canMake) FamButton(if (p.handover == true) "Not a change of home: ${p.name}" else "Make a change of home: ${p.name}", { model.toggleHandover(p) }, kind = ButtonKind.Secondary, enabled = !s.busy)
            if (kinds.canMake) FamButton("Remove kind of day ${p.name}", { model.retire(p.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
        if (kinds.canMake) {
            FamField("New kind of day", s.newName, model::newName)
            FamField("Color (such as #3366aa)", s.newColor, model::newColor)
            org.famlogic.core.ui.FamCheckLine(s.newHandover, model::newHandover, "A change into or out of it is a change of home", text = "A change into or out of it is a change of home (the people who set this person's days are reminded the day before)")
            FamButton("Add kind of day", model::addKind, enabled = !s.busy && s.newName.isNotBlank())
        }
        if (kinds.profiles.isEmpty()) { Away(model, kinds.canAssign, kinds.me); return@Column }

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
            FamSwitch(s.aboveRules, model::above, "Just for these dates, above the usual week")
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
        Away(model, kinds.canAssign, kinds.me)
        if (kinds.canAssign) Changes(model)
        if (kinds.canAssign) School(model)
    }
}

/** Time away from chore rotations: passed over in a rotation for those days. */
@Composable
private fun Away(model: DayProfilesModel, canSet: Boolean, me: String) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamText("Away", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(DayWords.AWAY, style = FamTextStyle.Hint, color = c.muted)
    if (s.loaded && s.absences.isEmpty()) FamText("Nobody is away now or coming up.", style = FamTextStyle.Hint, color = c.muted)
    for (a in s.absences) {
        FamText("${model.personName(a.memberId)}: ${a.from}${if (a.until != a.from) " to ${a.until}" else ""}${if (!a.reason.isNullOrEmpty()) ". ${a.reason}" else ""}")
        if ((canSet || a.memberId == me) && a.from <= model.todayText()) FamButton(if (a.memberId == me) "I am back" else "Back now", { model.backAway(a.id) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = (if (a.memberId == me) "I am back, away from " else "Back now, ${model.personName(a.memberId)} away from ") + a.from })
        if (canSet) FamButton("Remove time away for ${model.personName(a.memberId)} from ${a.from}", { model.removeAway(a.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
    }
    FamChoice("Show on my profile when I am away", s.awayShare, { model.toggleShare() })
    if (!canSet) return
    FamText("Add time away", weight = FontWeight.SemiBold)
    FamChoice("The whole household", s.awayHousehold, { model.awayHousehold(!s.awayHousehold) })
    if (s.awayHousehold) {
        FamText("Not away", style = FamTextStyle.Hint, color = c.muted)
        for (m in s.members.filter { !it.suspended }) FamChoice(if (m.membershipId == me) "Me" else m.displayName, m.membershipId in s.awayLeftOut, { model.toggleLeftOut(m.membershipId) })
    } else {
        FamText("Who", style = FamTextStyle.Hint, color = c.muted)
        FamChoice("Me", s.awayWho == me, { model.awayWho(me) })
        for (m in s.members.filter { it.membershipId != me }) FamChoice("${m.displayName} (away)", s.awayWho == m.membershipId, { model.awayWho(m.membershipId) })
    }
    FamDateTimeField("First day", s.awayFrom, model::awayFrom, dateOnly = true)
    FamDateTimeField("Last day (optional)", s.awayUntil, model::awayUntil, dateOnly = true)
    FamField("Reason (optional, private)", s.awayReason, model::awayReason)
    val pausing = model.pausing(s)
    if (pausing.isNotEmpty()) {
        FamText("These routines will not start while ${if (s.awayHousehold) "they are" else "this person is"} away. Keep one running if it must not stop, such as medication or animal care.", style = FamTextStyle.Hint, color = c.muted)
        for (r in pausing) {
            FamText(r.title)
            FamButton("Keep running", { model.keepRunning(r) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Keep running, ${r.title}" })
        }
    }
    FamButton(if (s.awayHousehold) "Set everyone away" else "Add time away", model::addAway, enabled = !s.busy && s.awayFrom.isNotEmpty())
}

/** What a kind of day changes: the times on a wake clock, and which timeline a person follows. */
@Composable
private fun Changes(model: DayProfilesModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val kinds = s.kinds ?: return
    if (s.schedules.isEmpty() && s.timelines.isEmpty()) return
    FamText("What a kind of day changes", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(DayWords.CHANGES, style = FamTextStyle.Hint, color = c.muted)
    if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
    for (sc in s.schedules) {
        FamText("Wake Up Clock: ${sc.label} (${model.personName(sc.subjectId)})", weight = FontWeight.SemiBold)
        for (k in kinds.profiles) {
            val t = model.shown(sc, k.id)
            FamText(k.name, weight = FontWeight.SemiBold)
            FamField("Nearly time (${sc.label}, ${k.name})", t[0], { model.editTimes(sc, k.id, 0, it) })
            FamField("Time to get up (${sc.label}, ${k.name})", t[1], { model.editTimes(sc, k.id, 1, it) })
            FamField("Bedtime (${sc.label}, ${k.name})", t[2], { model.editTimes(sc, k.id, 2, it) })
            FamText(if (sc.kindDays?.get(k.id) != null) "Set for this kind of day." else "Same as usual. Change a time and save to set it.", style = FamTextStyle.Hint, color = c.muted)
            FamButton("Save times for ${k.name}", { model.saveTimes(sc, k.id) }, enabled = !s.busy && s.draft.containsKey("${sc.id}|${k.id}"))
            if (sc.kindDays?.get(k.id) != null) FamButton("Same as usual for ${k.name}", { model.clearTimes(sc, k.id) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
    }
    if (s.timelines.isNotEmpty()) {
        FamText("Timelines", weight = FontWeight.SemiBold)
        for (m in s.members) for (k in kinds.profiles) {
            FamText("${m.displayName}, ${k.name}")
            FamChoice("Usual timeline (${m.displayName}, ${k.name})", (s.followed[m.membershipId]?.get(k.id) ?: "").isEmpty(), { model.pickTimeline(m.membershipId, k.id, "") })
            for (t in s.timelines) FamChoice("${t.name} (${m.displayName}, ${k.name})", s.followed[m.membershipId]?.get(k.id) == t.id, { model.pickTimeline(m.membershipId, k.id, t.id) })
        }
    }
}

/** Reads a school's calendar file (.ics) and marks its days off for one child, as a kind of day. Same words as web/src/dayprofiles/SchoolCalendar.svelte. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun School(model: DayProfilesModel) {
    val s by model.state.collectAsState()
    val kinds = s.kinds ?: return
    val c = Fam.colors
    val context = androidx.compose.ui.platform.LocalContext.current
    val pick = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        runCatching {
            val name = context.contentResolver.query(uri, null, null, null, null)?.use { q -> if (q.moveToFirst()) q.getColumnIndex(android.provider.OpenableColumns.DISPLAY_NAME).takeIf { it >= 0 }?.let(q::getString) else null }.orEmpty()
            name to (context.contentResolver.openInputStream(uri)?.use { it.readBytes().decodeToString() } ?: error("no stream"))
        }.onSuccess { (name, text) -> model.schoolFile(name, text) }.onFailure { model.schoolFileProblem() }
    }
    val people = s.members.filter { !it.suspended }
    val who = s.schoolWho.ifEmpty { people.firstOrNull()?.membershipId.orEmpty() }
    val kind = s.schoolKind.ifEmpty { kinds.profiles.firstOrNull()?.id.orEmpty() }
    FamText("School calendar", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Choose a school calendar file (.ics). Every all-day event in it, such as a holiday or a training day, sets the kind of day you pick for that child. Their weekly rules stay as they are. Importing again replaces the last import for that child and nothing else.", style = FamTextStyle.Hint, color = c.muted)
    FamText("Child", style = FamTextStyle.Hint, color = c.muted)
    org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (m in people) FamChoice(m.displayName, who == m.membershipId, { model.schoolWho(m.membershipId) }, modifier = Modifier.semantics { contentDescription = "Child, ${m.displayName}" })
    }
    FamText("Kind of day for the days off", style = FamTextStyle.Hint, color = c.muted)
    org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (p in kinds.profiles) FamChoice(p.name, kind == p.id, { model.schoolKind(p.id) }, modifier = Modifier.semantics { contentDescription = "Days off are ${p.name}" })
    }
    FamButton(if (s.schoolFile.isEmpty()) "Choose a calendar file" else "Calendar file: ${s.schoolFile}", { pick.launch(arrayOf("text/calendar", "text/*", "*/*")) }, kind = ButtonKind.Secondary)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("See what it sets", { model.importSchool(false) }, kind = ButtonKind.Secondary, enabled = !s.busy && s.schoolIcs.isNotEmpty())
        FamButton("Import", { model.importSchool(true) }, enabled = !s.busy && s.schoolIcs.isNotEmpty())
    }
    val r = s.schoolResult ?: return
    if (r.saved) FamBanner(BannerKind.Success, "Imported ${r.spans.size} stretches of days" + (if (s.schoolFile.isNotEmpty()) " from ${s.schoolFile}" else "") + ".")
    if (r.spans.isEmpty()) FamText("No days off from today on were found in this file.", style = FamTextStyle.Hint, color = c.muted)
    for (sp in r.spans) FamText(if (sp.from == sp.to) sp.from else "${sp.from} to ${sp.to}")
    if (r.skipped > 0) FamText("${r.skipped} events were not all-day events or could not be read, so they were left out.", style = FamTextStyle.Hint, color = c.muted)
    if (!r.saved && r.replaced > 0) FamText("Importing replaces ${r.replaced} stretches from the last import.", style = FamTextStyle.Hint, color = c.muted)
}

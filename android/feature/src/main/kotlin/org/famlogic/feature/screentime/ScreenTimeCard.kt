package org.famlogic.feature.screentime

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
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.LauncherDevice
import org.famlogic.core.screentime.AppDraft
import org.famlogic.core.screentime.ScreenTimeModel
import org.famlogic.core.api.models.LauncherCondition
import org.famlogic.core.screentime.ScreenTimeWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Screen time for a guardian: a child's devices, what each may open and when, extra access, and requests waiting for an answer. The server decides every save and every answer. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ScreenTimeCard(model: ScreenTimeModel, isGroupAdmin: Boolean) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    val device = s.device
    val rules = s.rules
    val granting = s.granting
    when {
        device != null -> DeviceForm(model, device.first, device.second, s.names.toList(), s.busy)
        rules != null -> RulesForm(model, rules, s.busy)
        granting != null -> {
            val (d, g) = granting
            FamCard(title = "Extra access for ${d.name}") {
                FamText("What to give", weight = FontWeight.SemiBold)
                FamChoice("Open an app for a while", g.kind == "temporary", { model.editGrant(g.copy(kind = "temporary")) })
                FamChoice("Approve an app that needs it", g.kind == "approval", { model.editGrant(g.copy(kind = "approval")) })
                FamChoice("Extra minutes today", g.kind == "extra_time", { model.editGrant(g.copy(kind = "extra_time")) })
                if (g.kind != "extra_time") FamField("App name or ID", g.app, { model.editGrant(g.copy(app = it)) })
                if (g.kind == "temporary") FamField("For how many minutes", g.forMinutes.toString(), { model.editGrant(g.copy(forMinutes = it.filter(Char::isDigit).take(4).toIntOrNull() ?: 0)) }, keyboardType = KeyboardType.Number)
                if (g.kind == "extra_time") FamField("Extra minutes", g.minutes.toString(), { model.editGrant(g.copy(minutes = it.filter(Char::isDigit).take(4).toIntOrNull() ?: 0)) }, keyboardType = KeyboardType.Number)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Give access", model::giveAccess, enabled = s.busy.isEmpty() && (g.kind == "extra_time" || g.app.isNotBlank()), busy = s.busy == "grant")
                    FamButton("Cancel", model::cancelGrant, kind = ButtonKind.Secondary)
                }
            }
        }
        else -> {
            FamText("Screen time", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            if (s.requests.isNotEmpty()) {
                FamText("Waiting for an answer", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (r in s.requests) FamCard {
                    FamText("${s.who(r.subjectId)} asks ${ScreenTimeWords.requestWords(r)}", weight = FontWeight.SemiBold)
                    if (!r.note.isNullOrEmpty()) FamText("\"${r.note}\"", style = FamTextStyle.Hint, color = c.muted)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamButton("Approve for ${s.who(r.subjectId)}", { model.answer(r, true) }, busy = s.busy == "ok${r.id}", enabled = s.busy.isEmpty())
                        FamButton("Decline for ${s.who(r.subjectId)}", { model.answer(r, false) }, kind = ButtonKind.Secondary, busy = s.busy == "no${r.id}", enabled = s.busy.isEmpty())
                    }
                }
            }
            FamText("Devices", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            when {
                !s.loaded -> FamSkeleton(lines = 3)
                s.devices.isEmpty() -> FamText("No devices yet. Add a child's phone or tablet to choose which apps it may open, and when.", style = FamTextStyle.Hint, color = c.muted)
                else -> for (d in s.devices) DeviceCard(model, d, s.who(d.subjectId), s.busy)
            }
            if (isGroupAdmin || s.devices.any { it.canEdit } || (s.loaded && s.devices.isEmpty())) FamButton("Add a device", model::newDevice)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeviceCard(model: ScreenTimeModel, d: LauncherDevice, who: String, busy: String) {
    val c = Fam.colors
    FamCard {
        FamText(d.name + if (!d.subjectId.isNullOrEmpty()) " for $who" else "", weight = FontWeight.SemiBold)
        FamText((if (d.managed) "Rules apply." else "Not managed: no rules apply.") + " ${ScreenTimeWords.modeLabel(d.mode)} mode.", style = FamTextStyle.Hint, color = c.muted)
        if (d.managed) FamText("${ScreenTimeWords.levelLabel(d.level)}. ${ScreenTimeWords.levelSays(d.level)}", style = FamTextStyle.Hint, color = c.muted)
        if (d.canEdit) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Rules for ${d.name}", { model.openRules(d) }, kind = ButtonKind.Secondary)
            FamButton("Give ${d.name} extra access", { model.startGrant(d) }, kind = ButtonKind.Secondary)
            FamButton("Take back approvals on ${d.name}", { model.takeBack(d) }, kind = ButtonKind.Secondary, busy = busy == "rv${d.id}", enabled = busy.isEmpty())
            FamButton("Edit ${d.name}", { model.editDevice(d) }, kind = ButtonKind.Secondary)
            FamButton("Remove ${d.name}", { model.remove(d) }, kind = ButtonKind.Secondary, busy = busy == "rd${d.id}", enabled = busy.isEmpty())
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeviceForm(model: ScreenTimeModel, id: String?, d: org.famlogic.core.screentime.DeviceDraft, members: List<Pair<String, String>>, busy: String) {
    FamCard(title = if (id != null) "Edit ${d.name}" else "Add a device") {
        FamField("Name", d.name, { model.typeDevice(d.copy(name = it.take(60))) })
        FamText("Whose device", weight = FontWeight.SemiBold)
        FamChoice("Nobody in particular", d.subjectId.isEmpty(), { model.typeDevice(d.copy(subjectId = "")) })
        for ((mid, name) in members) FamChoice(name, d.subjectId == mid, { model.typeDevice(d.copy(subjectId = mid)) })
        org.famlogic.core.ui.FamCheckLine(d.managed, { model.typeDevice(d.copy(managed = it)) }, "Apply rules on this device (you cannot manage your own)", text = "Apply rules on this device (you cannot manage your own)")
        FamText("Mode", weight = FontWeight.SemiBold)
        for ((mid, label) in ScreenTimeWords.modes) FamChoice(label, d.mode == mid, { model.typeDevice(d.copy(mode = mid)) })
        FamText("What it can enforce", weight = FontWeight.SemiBold)
        for ((lid, label, _) in ScreenTimeWords.levels) FamChoice(label, d.level == lid, { model.typeDevice(d.copy(level = lid)) })
        FamText(ScreenTimeWords.levelSays(d.level), style = FamTextStyle.Hint, color = Fam.colors.muted)
        FamField("Time zone", d.zone, { model.typeDevice(d.copy(zone = it)) })
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save device", model::saveDevice, enabled = d.name.isNotBlank() && busy.isEmpty(), busy = busy == "device")
            FamButton("Cancel", model::cancelDevice, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RulesForm(model: ScreenTimeModel, r: org.famlogic.core.screentime.RulesDraft, busy: String) {
    val c = Fam.colors
    FamCard(title = "Rules for ${r.name}") {
        FamText("FamLogic, the phone, and emergency calls always open. Everything below can be changed at any time.", style = FamTextStyle.Hint, color = c.muted)
        FamText("Apps with no rule", weight = FontWeight.SemiBold)
        FamChoice("Allowed", r.default == "allowed", { model.editRules(r.copy(default = "allowed")) })
        FamChoice("Blocked", r.default == "blocked", { model.editRules(r.copy(default = "blocked")) })
        FamField("Most minutes of apps a day, all together (0 for no limit)", r.dailyMinutes, { model.editRules(r.copy(dailyMinutes = it.filter(Char::isDigit).take(4))) }, keyboardType = KeyboardType.Number)
        FamField("Always open (names, separated by commas)", r.essentials, { model.editRules(r.copy(essentials = it)) })

        FamText("Bedtime", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamChoice("Close apps at bedtime", r.bedEnabled, { model.editRules(r.copy(bedEnabled = !r.bedEnabled)) })
        FamField("Bedtime from", r.bedStart, { model.editRules(r.copy(bedStart = it)) })
        FamField("Bedtime until", r.bedEnd, { model.editRules(r.copy(bedEnd = it)) })
        FamField("Wind down for (minutes)", r.windDown, { model.editRules(r.copy(windDown = it.filter(Char::isDigit).take(3))) }, keyboardType = KeyboardType.Number)

        FamText("School hours", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamChoice("Close apps in school hours", r.schoolEnabled, { model.editRules(r.copy(schoolEnabled = !r.schoolEnabled)) })
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            ScreenTimeWords.weekdays.forEachIndexed { i, name -> FamChoice(name, i in r.schoolDays, { model.editRules(r.copy(schoolDays = if (i in r.schoolDays) r.schoolDays - i else r.schoolDays + i)) }) }
        }
        FamField("School from", r.schoolStart, { model.editRules(r.copy(schoolStart = it)) })
        FamField("School until", r.schoolEnd, { model.editRules(r.copy(schoolEnd = it)) })
        FamField("Still open in school hours (names, separated by commas)", r.schoolAllow, { model.editRules(r.copy(schoolAllow = it)) })

        FamText("Apps", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        r.apps.forEachIndexed { i, a ->
            val name = a.label.ifEmpty { a.app }.ifEmpty { "New app" }
            FamText(name, weight = FontWeight.SemiBold)
            FamField("App name or ID for $name", a.app, { v -> model.editRules(r.copy(apps = r.apps.set(i, a.copy(app = v)))) })
            FamField("Shown as for $name", a.label, { v -> model.editRules(r.copy(apps = r.apps.set(i, a.copy(label = v)))) })
            for ((aid, word) in ScreenTimeWords.access) FamChoice("$word: $name", a.access == aid, { model.editRules(r.copy(apps = r.apps.set(i, a.copy(access = aid)))) })
            FamField("Most minutes a day for $name (0 for no limit)", a.dailyMinutes, { v -> model.editRules(r.copy(apps = r.apps.set(i, a.copy(dailyMinutes = v.filter(Char::isDigit).take(4))))) }, keyboardType = KeyboardType.Number)
            a.original?.let { FamText(ScreenTimeWords.ruleWords(it), style = FamTextStyle.Hint, color = c.muted) }
            fun change(next: AppDraft) = model.editRules(r.copy(apps = r.apps.set(i, next)))
            if (a.conditions.isNotEmpty()) {
                FamText("Opens when", style = FamTextStyle.Hint, color = c.muted)
                FamChoice("All of these are true for $name", a.mode == "all", { change(a.copy(mode = "all")) })
                FamChoice("Any of these is true for $name", a.mode == "any", { change(a.copy(mode = "any")) })
                a.conditions.forEachIndexed { j, cond ->
                    fun swap(next: LauncherCondition) = change(a.copy(conditions = a.conditions.set(j, next)))
                    for ((kind, word) in ScreenTimeWords.conditionKinds) {
                        FamChoice("$word, condition ${j + 1} for $name", cond.kind == kind, { if (cond.kind != kind) swap(ScreenTimeWords.conditionOf(kind)) })
                    }
                    when (cond.kind) {
                        "responsibility" -> for ((k, word) in ScreenTimeWords.jobKinds) FamChoice("$word, condition ${j + 1} for $name", cond.respKind == k, { swap(cond.copy(respKind = k)) })
                        "timeline_block" -> FamField("Part of the day for condition ${j + 1} of $name (blank for any)", cond.label.orEmpty(), { v -> swap(cond.copy(label = v.take(60))) })
                        else -> for ((k, word) in ScreenTimeWords.wakeStates) FamChoice("$word, condition ${j + 1} for $name", cond.state == k, { swap(cond.copy(state = k)) })
                    }
                    FamButton("Remove condition ${j + 1} from $name", { change(a.copy(conditions = a.conditions.filterIndexed { x, _ -> x != j })) }, kind = ButtonKind.Secondary)
                }
            }
            FamButton("Add a condition to $name", { change(a.copy(conditions = a.conditions + ScreenTimeWords.conditionOf("responsibility"))) }, kind = ButtonKind.Secondary)
            FamButton("Remove $name", { model.editRules(r.copy(apps = r.apps.filterIndexed { j, _ -> j != i })) }, kind = ButtonKind.Secondary)
        }
        FamButton("Add an app", { model.editRules(r.copy(apps = r.apps + AppDraft())) }, kind = ButtonKind.Secondary)
        if (r.error.isNotEmpty()) FamBanner(BannerKind.Error, r.error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save rules", model::saveRules, busy = busy == "rules", enabled = busy.isEmpty())
            FamButton("Cancel", model::cancelRules, kind = ButtonKind.Secondary)
        }
    }
}

private fun <T> List<T>.set(i: Int, v: T) = toMutableList().also { it[i] = v }

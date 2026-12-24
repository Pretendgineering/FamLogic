package org.famlogic.feature.health

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.HealthEntry
import org.famlogic.core.health.EntryFilter
import org.famlogic.core.health.HealthModel
import org.famlogic.core.health.HealthState
import org.famlogic.core.health.HealthWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckLine
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamChoiceRow
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Health: your own measurements, water and sleep. Private to the person who kept them; the server decides. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HealthCard(model: HealthModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamCard(title = "Measurements, water and sleep") {
            FamText(HealthWords.PRIVATE, style = FamTextStyle.Hint, color = c.muted)
            if (s.error.isNotEmpty() && s.form == null) FamBanner(BannerKind.Error, s.error)
            FamButton("Add an entry", model::startAdd)
            FamText("Show", weight = FontWeight.SemiBold)
            FamChoiceRow { for (f in EntryFilter.entries) FamChoice(f.label, s.filter == f, { model.filter(f) }) }
            if (!s.loaded) FamSkeleton(lines = 3)
            else if (s.shown.isEmpty()) FamText("No entries yet.", style = FamTextStyle.Hint, color = c.muted)
            for (e in s.shown) Entry(model, s, e)
        }
        if (s.form != null) EntryForm(model, s)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Entry(model: HealthModel, s: HealthState, e: HealthEntry) {
    val c = Fam.colors
    val what = HealthWords.metricLabel(e.metric).ifEmpty { e.kind.value }
    FamText(HealthWords.headline(e), weight = FontWeight.Bold)
    FamText(HealthWords.whenText(e.at), style = FamTextStyle.Hint, color = c.muted)
    if (e.source == HealthEntry.Source.estimated) FamText("Estimated", style = FamTextStyle.Hint, color = c.muted)
    if (!e.note.isNullOrEmpty()) FamText(e.note!!)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Change", { model.startEdit(e) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change $what" })
        FamButton("Delete", { model.delete(e) }, kind = ButtonKind.Secondary, busy = s.busy == "d${e.id}", modifier = Modifier.semantics { contentDescription = "Delete $what" })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun EntryForm(model: HealthModel, s: HealthState) {
    val f = s.form ?: return
    val c = Fam.colors
    val kind = f.kind
    FamCard(title = if (s.editing != null) "Change this entry" else "Add an entry") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.editing == null) {
            FamText("What it is", weight = FontWeight.SemiBold)
            FamChoiceRow {
                FamChoice("A measurement", kind == HealthEntry.Kind.measure, { model.pickKind(HealthEntry.Kind.measure) })
                FamChoice("Water", kind == HealthEntry.Kind.water, { model.pickKind(HealthEntry.Kind.water) })
                FamChoice("Sleep", kind == HealthEntry.Kind.sleep, { model.pickKind(HealthEntry.Kind.sleep) })
            }
        }
        if (kind == HealthEntry.Kind.measure) {
            FamText("What was measured", weight = FontWeight.SemiBold)
            FamChoiceRow {
                for (m in HealthWords.metrics) FamChoice(m.label, f.metric == m.id, { model.pickMetric(m.id) })
                FamChoice("Something else", f.metric == "custom", { model.pickMetric("custom") })
            }
            if (f.metric == "custom") FamField("Name", f.custom, { model.edit(f.copy(custom = it.take(40))) })
        }
        if (kind != HealthEntry.Kind.sleep) {
            FamField(
                if (kind == HealthEntry.Kind.water) "How much" else if (f.metric == "blood_pressure") "Reading, such as 120/80" else "Reading",
                f.value, { model.edit(f.copy(value = it)) },
            )
            FamField("Unit", f.unit, { model.edit(f.copy(unit = it.take(20))) })
            val units = if (kind == HealthEntry.Kind.water) HealthWords.waterUnits else HealthWords.metrics.firstOrNull { it.id == f.metric }?.units.orEmpty()
            if (units.isNotEmpty()) FamChoiceRow { for (u in units) FamChoice(u, f.unit == u, { model.edit(f.copy(unit = u)) }) }
            FamText(HealthWords.KEPT_AS_TYPED, style = FamTextStyle.Hint, color = c.muted)
        } else {
            FamDateTimeField("Began", f.began, { model.edit(f.copy(began = it)) })
            FamText("Quality, if you like", weight = FontWeight.SemiBold)
            FamChoiceRow {
                FamChoice("Not said", f.quality == null, { model.edit(f.copy(quality = null)) })
                for (q in 1..5) FamChoice("$q of 5", f.quality == q, { model.edit(f.copy(quality = q)) })
            }
            FamCheckLine(f.nap, { model.edit(f.copy(nap = it)) }, "This was a nap")
        }
        FamDateTimeField(if (kind == HealthEntry.Kind.sleep) "Ended" else "When", f.at, { model.edit(f.copy(at = it)) })
        FamField("A note, if you like", f.note, { model.edit(f.copy(note = it.take(500))) })
        FamCheckLine(f.estimated, { model.edit(f.copy(estimated = it)) }, "This is an estimate")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", model::save, busy = s.busy == "save", enabled = s.busy != "save" && (kind == HealthEntry.Kind.sleep || f.value.isNotBlank()))
            FamButton("Cancel", model::close, kind = ButtonKind.Secondary)
        }
    }
}

package org.famlogic.feature.pantry

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.pantry.PantryForm
import org.famlogic.core.pantry.PantryModel
import org.famlogic.core.pantry.PantryWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** The pantry, as on the web: what is on hand, with dated changes and a reason; only a confirmed purchase adds what was bought. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PantryCard(model: PantryModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Pantry") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val f = s.form
        val ok = model.canSave(f)
        when {
            !s.loaded -> FamSkeleton(lines = 3)
            f is PantryForm.Add -> {
                FamText("Add a stock item", style = FamTextStyle.Card)
                FamField("Name", f.name, { model.edit(f.copy(name = it.take(120))) })
                FamField("Unit, such as g or tins", f.unit, { model.edit(f.copy(unit = it.take(20))) })
                FamField("Where it is kept", f.location, { model.edit(f.copy(location = it.take(60))) })
                Buttons(model, "Add", ok, s.busy)
            }
            f is PantryForm.Buy -> {
                FamText("Record a purchase", style = FamTextStyle.Card)
                FamText("Only what actually came home. Checking a shopping line does not change the pantry.", style = FamTextStyle.Hint, color = c.muted)
                FamField("What", f.name, { model.edit(f.copy(name = it.take(120))) })
                FamField("How much", f.quantity, { model.edit(f.copy(quantity = it)) }, keyboardType = KeyboardType.Decimal)
                FamField("Unit", f.unit, { model.edit(f.copy(unit = it.take(20))) })
                Buttons(model, "Add to the pantry", ok, s.busy)
            }
            f is PantryForm.Open -> {
                FamText(f.item.name, style = FamTextStyle.Card)
                FamText("On hand: ${PantryWords.onHand(f.item)}")
                FamText("What happened", weight = FontWeight.SemiBold)
                for ((r, label) in PantryWords.reasons) FamChoice(label, f.reason == r, { model.edit(f.copy(reason = r)) })
                FamField("How much", f.change, { model.edit(f.copy(change = it)) }, keyboardType = KeyboardType.Decimal)
                FamText("Batches and dates", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (l in s.lots.filter { it.itemId == f.item.id }) {
                    FamText(PantryWords.batchLine(l))
                    Closings(model, l, s.busy)
                }
                FamText(PantryWords.DATE_NOTE, style = FamTextStyle.Hint, color = c.muted)
                FamField("How much is in the batch", f.lotQty, { model.edit(f.copy(lotQty = it)) }, keyboardType = KeyboardType.Decimal)
                FamDateTimeField("Use by", f.lotUseBy, { model.edit(f.copy(lotUseBy = it)) }, dateOnly = true)
                FamDateTimeField("Best before", f.lotBest, { model.edit(f.copy(lotBest = it)) }, dateOnly = true)
                FamDateTimeField("Opened on, if it is", f.lotOpened, { model.edit(f.copy(lotOpened = it)) }, dateOnly = true)
                FamButton("Add the batch", { model.addLot() }, kind = ButtonKind.Secondary, enabled = !s.busy)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Save", { model.save() }, busy = s.busy, enabled = ok && !s.busy)
                    FamButton("Remove this item", { model.retire() }, kind = ButtonKind.Secondary, enabled = !s.busy)
                    FamButton("Close", { model.cancel() }, kind = ButtonKind.Secondary)
                }
                if (f.history.isNotEmpty()) {
                    FamText("History", weight = FontWeight.SemiBold)
                    for (h in f.history) FamText(PantryWords.historyLine(h))
                }
            }
            else -> {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Record a purchase", { model.startBuy() }, kind = ButtonKind.Secondary)
                    FamButton("Add a stock item", { model.startAdd() }, kind = ButtonKind.Secondary)
                }
                FamText("Remind me when food is due", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow {
                    for (d in PantryWords.reminderDays) FamChoice(PantryWords.reminderWords(d), s.remind == d, { model.setReminder(d) })
                }
                FamText(PantryWords.REMIND_NOTE, style = FamTextStyle.Hint, color = c.muted)
                val soon = PantryWords.dueSoon(s.lots)
                if (soon.isNotEmpty()) {
                    FamText("Use soon", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    for (l in soon) {
                        FamText(l.name, weight = FontWeight.SemiBold)
                        FamText(PantryWords.soonLine(l), style = FamTextStyle.Hint, color = c.muted)
                        Closings(model, l, s.busy)
                    }
                }
                if (s.items.isEmpty()) FamText("No stock yet", color = c.muted)
                for (i in s.items) FamChoice(i.name, selected = false, onSelect = { model.show(i) }, hint = PantryWords.onHand(i) + (if (!i.location.isNullOrEmpty()) ", ${i.location}" else ""))
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Buttons(model: PantryModel, save: String, ok: Boolean, busy: Boolean) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
        FamButton(save, { model.save() }, busy = busy, enabled = ok && !busy)
    }
}

/** What happened to a batch. Each button names the food for a screen reader. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Closings(model: PantryModel, l: org.famlogic.core.api.models.PantryLot, busy: Boolean) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for ((how, label) in PantryWords.closings) {
            FamButton(label, { model.closeLot(l, how) }, kind = ButtonKind.Secondary, enabled = !busy, modifier = Modifier.semantics { contentDescription = "$label ${l.name}" })
        }
    }
}

package org.famlogic.feature.pantry

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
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

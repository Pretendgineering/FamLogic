package org.famlogic.feature.recipes

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.Recipe
import org.famlogic.core.recipes.IngredientRow
import org.famlogic.core.recipes.RecipeDraft
import org.famlogic.core.recipes.RecipeWords
import org.famlogic.core.recipes.RecipesModel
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

/** Recipes, in the Groups tab as on the web. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RecipesCard(model: RecipesModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Recipes") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val d = s.draft
        when {
            s.loading -> FamSkeleton(lines = 3)
            d != null -> RecipeForm(model, d)
            else -> {
                FamButton("New recipe", { model.startNew() })
                if (s.list.isEmpty()) FamText("No recipes yet. Save the ones the family cooks again and again.", color = c.muted)
                for (r in s.list) {
                    FamText(r.title, weight = FontWeight.SemiBold)
                    FamText(RecipeWords.meta(r), style = FamTextStyle.Hint, color = c.muted)
                    FamButton(if (s.openId == r.id) "Close ${r.title}" else "Open ${r.title}", { model.toggle(r) }, kind = ButtonKind.Secondary)
                    if (s.openId == r.id) RecipeBody(model, r, s.servings, s.scaled, s.busy)
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RecipeBody(model: RecipesModel, r: Recipe, servings: Int, scaled: List<org.famlogic.core.api.models.RecipeIngredient>, busy: String) {
    val c = Fam.colors
    FamText("Servings", weight = FontWeight.SemiBold)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Fewer servings", { model.setServings(r, servings - 1) }, kind = ButtonKind.Secondary, enabled = servings > 1)
        FamText(servings.toString(), weight = FontWeight.Bold)
        FamButton("More servings", { model.setServings(r, servings + 1) }, kind = ButtonKind.Secondary, enabled = servings < 200)
    }
    FamText("Ingredients", weight = FontWeight.SemiBold)
    for (g in scaled) FamText("\u2022 " + RecipeWords.line(g))
    if (servings != r.servings) FamText("This is a preview. The saved recipe still serves ${r.servings}.", style = FamTextStyle.Hint, color = c.muted)
    FamText("Steps", weight = FontWeight.SemiBold)
    for ((i, st) in r.steps.withIndex()) FamText("${i + 1}. $st")
    if (r.canEdit) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Edit ${r.title}", { model.startEdit(r) }, kind = ButtonKind.Secondary)
        FamButton("Retire ${r.title}", { model.retire(r) }, kind = ButtonKind.Secondary, busy = busy == "r" + r.id)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RecipeForm(model: RecipesModel, d: RecipeDraft) {
    FamText(if (d.existing != null) "Edit ${d.existing!!.title}" else "New recipe", style = FamTextStyle.Card)
    FamField("Title", d.title, { v -> model.edit { it.copy(title = v.take(120)) } })
    FamField("Servings", d.servings, { v -> model.edit { it.copy(servings = v.filter(Char::isDigit).take(3)) } }, keyboardType = KeyboardType.Number)
    FamChoice("Show it to everyone in the group", selected = d.shared, onSelect = { model.edit { it.copy(shared = !it.shared) } })
    for ((i, r) in d.rows.withIndex()) {
        FamText("Ingredient ${i + 1}", weight = FontWeight.SemiBold)
        FamField("Name", r.name, { v -> model.edit { x -> x.copy(rows = x.rows.mapIndexed { k, g -> if (k == i) g.copy(name = v.take(160)) else g }) } })
        FamField("Amount (blank for none)", r.qty, { v -> model.edit { x -> x.copy(rows = x.rows.mapIndexed { k, g -> if (k == i) g.copy(qty = v) else g }) } }, keyboardType = KeyboardType.Decimal)
        FamField("Unit", r.unit, { v -> model.edit { x -> x.copy(rows = x.rows.mapIndexed { k, g -> if (k == i) g.copy(unit = v.take(24)) else g }) } })
        FamChoice("To taste, never scaled", selected = r.toTaste, onSelect = { model.edit { x -> x.copy(rows = x.rows.mapIndexed { k, g -> if (k == i) g.copy(toTaste = !g.toTaste) else g }) } })
        FamButton("Remove ingredient ${i + 1}", { model.edit { x -> x.copy(rows = x.rows.filterIndexed { k, _ -> k != i }) } }, kind = ButtonKind.Secondary)
    }
    FamButton("Add an ingredient", { model.edit { it.copy(rows = it.rows + IngredientRow()) } }, kind = ButtonKind.Secondary)
    FamField("Steps, one on each line", d.steps, { v -> model.edit { it.copy(steps = v) } }, singleLine = false)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save recipe", { model.save() }, enabled = d.valid)
        FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
    }
}

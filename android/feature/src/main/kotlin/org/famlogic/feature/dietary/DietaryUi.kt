package org.famlogic.feature.dietary

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Profile
import org.famlogic.core.dietary.DietaryModel
import org.famlogic.core.dietary.DietaryWords
import org.famlogic.core.dietary.FoodDraft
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

/** Food on a person's card: what they avoid or prefer, shared on purpose so a planner can use it without any medical detail. Stays out of the way when the server says this person may not see tags. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun FoodBlock(model: DietaryModel, groupId: String?, p: Profile) {
    LaunchedEffect(p.id, groupId) { if (groupId != null) model.open(groupId, p.id, p.mine) }
    val s by model.food.collectAsState()
    if (!s.visible || p.species.isNotEmpty()) return
    val c = Fam.colors
    FamText("Food", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Shared with the people who plan meals. It says what to avoid, never why.", style = FamTextStyle.Hint, color = c.muted)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (s.tags.isEmpty()) FamText("Nothing recorded.", style = FamTextStyle.Hint, color = c.muted)
    for (t in s.tags) {
        FamText(t.label, weight = FontWeight.Bold)
        FamText(DietaryWords.detail(t), style = FamTextStyle.Hint, color = c.muted)
        FamButton("Remove ${t.label}", { model.remove(t) }, kind = ButtonKind.Secondary, enabled = !s.busy)
    }
    val d = s.adding
    if (d != null) {
        FamField("What", d.label, { model.edit(d.copy(label = it)) })
        FamText("Kind", weight = FontWeight.SemiBold)
        for ((k, l) in DietaryWords.kinds) FamChoice(l, selected = d.kind == k, onSelect = { model.edit(d.copy(kind = k)) })
        FamText("How firm", weight = FontWeight.SemiBold)
        for ((k, l) in DietaryWords.levels) FamChoice(l, selected = d.level == k, onSelect = { model.edit(d.copy(level = k)) })
        FamDateTimeField("Only until (optional)", d.until, { model.edit(d.copy(until = it)) }, dateOnly = true)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Add", model::add, enabled = !s.busy && d.label.isNotBlank())
            FamButton("Cancel", model::cancelAdding, kind = ButtonKind.Secondary)
        }
    } else FamButton("Add a food tag", model::startAdding, kind = ButtonKind.Secondary)
}

/** One planned meal's ingredients matched against the food tags of the people with a card. Matching is by name only, so nothing here ever says a meal is safe. A swap sits beside a flagged ingredient and never clears it. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MealCheck(model: DietaryModel, groupId: String, mealId: String, ingredients: List<String>, onUse: ((String, String) -> Unit)? = null) {
    LaunchedEffect(mealId) { model.clearCheck() }
    val s by model.check.collectAsState()
    val sw by model.swaps.collectAsState()
    val c = Fam.colors
    if (ingredients.isEmpty()) FamText("Add a recipe to this meal to check it against food tags.", style = FamTextStyle.Hint, color = c.muted)
    else FamButton("Check this meal against food tags", { model.checkMeal(groupId, ingredients) }, kind = ButtonKind.Secondary, enabled = !s.busy)
    if (s.said.isNotEmpty()) FamBanner(BannerKind.Info, s.said)
    val r = s.result
    if (r != null) {
        FamText(DietaryWords.checkedFor(r.result.diners), style = FamTextStyle.Hint, color = c.muted)
        if (r.result.conflicts.isEmpty()) FamText("No tag matched these ingredients by name.")
        else for (x in r.result.conflicts) {
            FamText("${r.names[x.person] ?: "Someone"}: ${DietaryWords.conflictLevel(x.level)} ${x.label}, in ${x.ingredient}")
            for (w in x.swaps.orEmpty()) {
                FamText(DietaryWords.fromYourList(w), style = FamTextStyle.Hint, color = c.muted)
                if (onUse != null) FamButton("Use ${w.use} for this meal only", { onUse(x.ingredient, w.use) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Use ${w.use} for this meal only, instead of ${x.ingredient}" })
            }
        }
        if (r.result.unchecked.isNotEmpty()) FamText("Not checked, so not clear: ${r.result.unchecked.joinToString(", ")}.", style = FamTextStyle.Hint, color = c.muted)
        r.result.swapNote?.takeIf { it.isNotEmpty() }?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
        FamText(r.result.note, style = FamTextStyle.Hint, color = c.muted)
    }
    FamButton(if (sw.open) "Close food swaps" else "Food swaps", { if (sw.open) model.closeSwaps() else model.openSwaps(groupId) }, kind = ButtonKind.Secondary)
    if (sw.open) FoodSwaps(model, groupId, sw)
}

/** The group's own list of what to use instead. */
@Composable
private fun FoodSwaps(model: DietaryModel, groupId: String, s: org.famlogic.core.dietary.SwapsState) {
    val c = Fam.colors
    FamText("Food swaps", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
    FamText(DietaryWords.SWAPS_NOTE, style = FamTextStyle.Hint, color = c.muted)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Info, s.error)
    if (s.swaps.isEmpty()) FamText("No swaps yet.", style = FamTextStyle.Hint, color = c.muted)
    for (w in s.swaps) {
        FamText(DietaryWords.swapLine(w))
        FamButton("Remove", { model.removeSwap(groupId, w) }, kind = ButtonKind.Secondary, enabled = !s.busy, modifier = Modifier.semantics { contentDescription = "Remove the swap for ${w.insteadOf}" })
    }
    if (s.note.isNotEmpty()) FamText(s.note, style = FamTextStyle.Hint, color = c.muted)
    FamField("Instead of", s.insteadOf, { model.editSwap(insteadOf = it.take(80)) })
    FamField("Use", s.use, { model.editSwap(use = it.take(80)) })
    FamField("A note, if useful", s.extra, { model.editSwap(extra = it.take(200)) })
    FamButton("Add the swap", { model.addSwap(groupId) }, enabled = s.insteadOf.isNotBlank() && s.use.isNotBlank() && !s.busy)
}

package org.famlogic.feature.meals

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import org.famlogic.core.api.models.Meal
import org.famlogic.core.meals.MealWords
import org.famlogic.core.meals.MealsModel
import org.famlogic.core.meals.MealsState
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

/**
 * The meal plan, in the Groups tab as on the web: a week of slots. A meal moves by pressing, holding and
 * dragging it to another day or slot (a short hold, so a quick swipe still scrolls), or with the screen
 * reader actions, with no visible arrow buttons.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MealsCard(model: MealsModel, polls: org.famlogic.core.polls.PollsModel? = null, dietary: org.famlogic.core.dietary.DietaryModel? = null) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Meal plan") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val planning = s.planning
        val detail = s.detail
        when {
            !s.loaded -> FamSkeleton(lines = 3)
            planning != null -> PlanForm(model, s)
            detail != null -> DetailForm(model, s, polls, dietary)
            else -> Week(model, s)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Week(model: MealsModel, s: MealsState) {
    val c = Fam.colors
    val bounds = remember { mutableStateMapOf<String, Rect>() }
    var dragging by remember { mutableStateOf("") }
    var over by remember { mutableStateOf("") }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Earlier week", { model.shift(-1) }, kind = ButtonKind.Secondary)
        FamButton("Later week", { model.shift(1) }, kind = ButtonKind.Secondary)
    }
    FamText("${MealWords.dayLabel(s.days.first())} to ${MealWords.dayLabel(s.days.last())}", weight = FontWeight.Bold)
    for (day in s.days) {
        FamText(MealWords.dayLabel(day), weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        for (slot in s.slots) {
            val key = "$day|$slot"
            val hot = over == key
            Column(
                Modifier
                    .onGloballyPositioned { bounds[key] = it.boundsInRoot() }
                    .border(BorderStroke(if (hot) 3.dp else 1.dp, if (hot) c.text else c.line), RoundedCornerShape(Fam.radius("tile")))
                    .padding(Fam.space(2)),
                verticalArrangement = Arrangement.spacedBy(Fam.space(1)),
            ) {
                FamText(slot, style = FamTextStyle.Hint, color = c.muted)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for (m in s.mealsIn(day, slot)) MealChip(model, s, m, dragging == m.id, bounds,
                        onStart = { dragging = m.id }, onOver = { over = it }, onEnd = { target ->
                            dragging = ""; over = ""
                            if (target != null) {
                                val (d, sl) = target.split("|")
                                model.move(m, LocalDate.parse(d), sl)
                            }
                        })
                    FamButton("Plan $slot on ${MealWords.dayLabel(day)}", { model.startPlan(day, slot) }, kind = ButtonKind.Secondary)
                }
            }
        }
    }
    FamText("Shopping preview for the week", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (s.shopping.isEmpty()) FamText("Nothing to buy yet. Plan a meal with a recipe to see what it needs.", color = c.muted)
    for (l in s.shopping) FamText(MealWords.shoppingLine(l))
}

@Composable
private fun MealChip(
    model: MealsModel,
    s: MealsState,
    m: Meal,
    lifted: Boolean,
    bounds: Map<String, Rect>,
    onStart: () -> Unit,
    onOver: (String) -> Unit,
    onEnd: (String?) -> Unit,
) {
    val c = Fam.colors
    var origin by remember { mutableStateOf(Offset.Zero) }
    var pos by remember { mutableStateOf(Offset.Zero) }
    var target by remember { mutableStateOf<String?>(null) }
    Column(
        Modifier
            .onGloballyPositioned { origin = it.positionInRoot() }
            .border(BorderStroke(2.dp, c.text), RoundedCornerShape(Fam.radius("field")))
            .clickable(role = Role.Button, onClickLabel = "Open ${m.title}") { model.open(m) }
            .pointerInput(m.id, m.day, m.slot) {
                detectDragGesturesAfterLongPress(
                    onDragStart = { off -> pos = origin + off; target = null; onStart() },
                    onDrag = { change, delta ->
                        change.consume()
                        pos += delta
                        target = bounds.entries.firstOrNull { pos.x in it.value.left..it.value.right && pos.y in it.value.top..it.value.bottom }?.key
                        onOver(target.orEmpty())
                    },
                    onDragEnd = { onEnd(target) },
                    onDragCancel = { onEnd(null) },
                )
            }
            .semantics {
                customActions = listOf(
                    CustomAccessibilityAction("Move ${m.title} to the earlier day") { model.nudge(m, -1, 0); true },
                    CustomAccessibilityAction("Move ${m.title} to the later day") { model.nudge(m, 1, 0); true },
                    CustomAccessibilityAction("Move ${m.title} to the earlier slot") { model.nudge(m, 0, -1); true },
                    CustomAccessibilityAction("Move ${m.title} to the later slot") { model.nudge(m, 0, 1); true },
                )
            }
            .padding(horizontal = Fam.space(3), vertical = Fam.space(2)),
    ) {
        FamText(MealWords.mealLine(m), color = if (lifted) c.muted else c.text)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PlanForm(model: MealsModel, s: MealsState) {
    val p = s.planning ?: return
    FamText("Plan ${p.slot} on ${MealWords.dayLabel(p.day)}", style = FamTextStyle.Card)
    if (p.ideas.isNotEmpty()) {
        FamText("Had before", weight = FontWeight.SemiBold)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (i in p.ideas) FamButton(i.title + if (i.times > 1) " (${i.times})" else "", { model.useIdea(i) }, kind = ButtonKind.Secondary)
        }
    }
    FamText("Recipe", weight = FontWeight.SemiBold)
    FamChoice("No recipe, just a description", p.recipeId.isEmpty(), { model.editPlan { it.copy(recipeId = "") } })
    for (r in s.recipes) FamChoice(r.title, p.recipeId == r.id, { model.editPlan { it.copy(recipeId = r.id) } })
    if (p.recipeId.isEmpty()) FamField("What is it", p.text, { v -> model.editPlan { it.copy(text = v.take(160)) } })
    FamField("Servings", p.servings, { v -> model.editPlan { it.copy(servings = v.filter(Char::isDigit).take(3)) } })
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Plan it", model::savePlan, enabled = model.canPlan(p) && !s.busy)
        FamButton("Cancel", model::cancelPlan, kind = ButtonKind.Secondary)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DetailForm(model: MealsModel, s: MealsState, polls: org.famlogic.core.polls.PollsModel?, dietary: org.famlogic.core.dietary.DietaryModel?) {
    val d = s.detail ?: return
    val m = d.meal
    FamText(m.title, style = FamTextStyle.Card)
    FamText("${m.slot} on ${MealWords.dayLabel(LocalDate.parse(m.day))}" + (m.recipeRev?.let { ", recipe version $it" } ?: ""), style = FamTextStyle.Hint, color = Fam.colors.muted)
    if (m.newerRev != null) FamText("The recipe has a newer version (${m.newerRev}). This meal keeps version ${m.recipeRev} until you update it.")
    FamField("Servings", d.servings, { v -> model.editDetail { it.copy(servings = v.filter(Char::isDigit).take(3)) } })
    FamText("Cook", weight = FontWeight.SemiBold)
    FamChoice("Nobody yet", d.cookId.isEmpty(), { model.editDetail { it.copy(cookId = "") } })
    for (k in s.cooks) FamChoice(k.name, d.cookId == k.id, { model.editDetail { it.copy(cookId = k.id) } })
    val swaps = m.swaps.orEmpty()
    if (swaps.isNotEmpty()) {
        FamText("Swapped for this meal only", weight = FontWeight.SemiBold, modifier = androidx.compose.ui.Modifier.semantics { heading() })
        for (v in swaps) {
            FamText(MealWords.swapLine(v))
            FamButton("Use ${v.insteadOf} again", { model.clearSwap(v.insteadOf) }, kind = ButtonKind.Secondary, enabled = !s.busy)
        }
        FamText(MealWords.SWAP_NOTE, style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
    if (dietary != null) org.famlogic.feature.dietary.MealCheck(dietary, model.groupId.orEmpty(), m.id, s.recipes.firstOrNull { it.id == m.recipeId }?.ingredients.orEmpty(), onUse = model::useSwap)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save", model::saveDetail)
        if (m.newerRev != null) FamButton("Use the newest recipe version", model::useLatestRecipe, kind = ButtonKind.Secondary)
        FamButton("Take it off the plan", model::takeOff, kind = ButtonKind.Secondary)
        FamButton("Close", model::closeDetail, kind = ButtonKind.Secondary)
    }
    // The dinner poll sits under the meal's details, as on the web.
    if (polls != null) {
        androidx.compose.runtime.LaunchedEffect(m.id) { polls.open(model.groupId.orEmpty(), m.id, "meal") }
        org.famlogic.feature.polls.PollsBlock(polls, s.cooks.associate { it.id to it.name })
    }
}

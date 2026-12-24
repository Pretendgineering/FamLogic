package org.famlogic.feature.meals

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.performTextReplacement
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChangeMealRequest
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.MealPreviewLine
import org.famlogic.core.api.models.PlanMealRequest
import org.famlogic.core.meals.MealCook
import org.famlogic.core.meals.MealIdea
import org.famlogic.core.meals.MealRecipe
import org.famlogic.core.meals.MealWords
import org.famlogic.core.meals.MealsBackend
import org.famlogic.core.meals.MealsModel
import org.famlogic.core.meals.NoMealsBackend
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakeMeals : MealsBackend by NoMealsBackend {
    val log = mutableListOf<String>()
    val all = mutableListOf(
        Meal("ml1", "2026-12-22", "Dinner", "Pasta night", 4, "rc1", 2, null, null, 3),
        Meal("ml2", "2026-12-23", "Lunch", "Leftover pasta", 2, null, null, "ml1", "m-g2", null),
    )
    override suspend fun meals(groupId: String, from: LocalDate, days: Int) = all.toList()
    override suspend fun shopping(groupId: String, from: LocalDate, days: Int) =
        listOf(MealPreviewLine("Pasta", listOf("Pasta night"), 200.0, "g"), MealPreviewLine("Salt", listOf("Pasta night"), null, null, true))
    override suspend fun plan(groupId: String, request: PlanMealRequest): Meal {
        log += "plan ${request.day} ${request.slot} title=${request.title} recipe=${request.recipeId} servings=${request.servings}"
        return Meal("ml9", request.day, request.slot, request.title ?: "Pasta", request.servings ?: 4).also { all += it }
    }
    override suspend fun change(groupId: String, mealId: String, request: ChangeMealRequest): Meal {
        log += "change $mealId day=${request.day} slot=${request.slot} servings=${request.servings} cook=${request.cookId} latest=${request.useLatestRecipe}"
        val i = all.indexOfFirst { it.id == mealId }
        all[i] = all[i].copy(day = request.day ?: all[i].day, slot = request.slot ?: all[i].slot, servings = request.servings ?: all[i].servings, cookId = request.cookId ?: all[i].cookId)
        return all[i]
    }
    override suspend fun remove(groupId: String, mealId: String) { log += "remove $mealId"; all.removeAll { it.id == mealId } }
    override suspend fun setSwap(groupId: String, mealId: String, insteadOf: String, use: String): Meal {
        log += "swap $mealId $insteadOf>$use"
        val i = all.indexOfFirst { it.id == mealId }
        all[i] = all[i].copy(swaps = (all[i].swaps.orEmpty().filter { it.insteadOf != insteadOf }) + org.famlogic.core.api.models.MealSwap(insteadOf, use))
        return all[i]
    }
    override suspend fun clearSwap(groupId: String, mealId: String, insteadOf: String): Meal {
        log += "unswap $mealId $insteadOf"
        val i = all.indexOfFirst { it.id == mealId }
        all[i] = all[i].copy(swaps = all[i].swaps.orEmpty().filter { it.insteadOf != insteadOf })
        return all[i]
    }
    override suspend fun recipes(groupId: String) = listOf(MealRecipe("rc1", "Pasta"))
    override suspend fun ideas(groupId: String, day: LocalDate) = listOf(MealIdea("Pasta", "rc1", 3), MealIdea("Soup", null, 1))
    override suspend fun cooks(groupId: String) = listOf(MealCook("m-g1", "Mira Cedar"), MealCook("m-g2", "Joss Cedar"))
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class MealsTest {
    @get:Rule val rule = createComposeRule()
    private val monday = LocalDate.of(2026, 12, 21)
    private fun model(b: MealsBackend) = MealsModel({ b }, CoroutineScope(Dispatchers.Unconfined), today = { LocalDate.of(2026, 12, 23) }).also { it.open("g1") }

    @Test fun weeksStartOnMondayAndNudgeStaysInTheGrid() {
        assertEquals(monday, MealWords.weekStart(LocalDate.of(2026, 12, 27)))
        val days = MealWords.weekDays(monday)
        val slots = listOf("Breakfast", "Lunch", "Dinner")
        assertEquals(days[2] to "Dinner", MealWords.nudge(days, slots, days[1], "Dinner", 1, 0))
        assertEquals(days[1] to "Lunch", MealWords.nudge(days, slots, days[1], "Dinner", 0, -1))
        assertNull(MealWords.nudge(days, slots, days[0], "Breakfast", -1, 0))
        assertNull(MealWords.nudge(days, slots, days[6], "Dinner", 0, 1))
    }

    @Test fun showsTheWeekMealsAndShoppingPreview() {
        val m = model(FakeMeals())
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Mon 21 Dec to Sun 27 Dec").assertExists()
        rule.onNodeWithText("Pasta night").assertExists()
        rule.onNodeWithText("Leftover pasta (leftovers)").assertExists()
        rule.onNodeWithText("200 g Pasta for Pasta night").assertExists()
        rule.onNodeWithText("Salt, to taste for Pasta night").assertExists()
    }

    @Test fun planningAMealWithADescription() {
        val b = FakeMeals()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Plan Lunch on Mon 21 Dec").performClick()
        rule.onNodeWithText("Plan it").performClick()
        assertTrue(b.log.isEmpty())
        rule.onNodeWithContentDescription("What is it").performTextReplacement("Soup")
        rule.onNodeWithText("Plan it").performClick()
        assertEquals(listOf("plan 2026-12-21 Lunch title=Soup recipe=null servings=4"), b.log)
    }

    @Test fun mealsHadBeforeFillInThePlan() {
        val b = FakeMeals()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Plan Lunch on Mon 21 Dec").performClick()
        rule.onNodeWithText("Had before").assertExists()
        rule.onNodeWithText("Soup").performClick()
        rule.onNodeWithText("Plan it").performClick()
        assertEquals(listOf("plan 2026-12-21 Lunch title=Soup recipe=null servings=4"), b.log)
        b.log.clear()
        rule.onNodeWithText("Plan Dinner on Mon 21 Dec").performClick()
        rule.onNodeWithText("Pasta (3)").performClick()
        rule.onNodeWithText("Plan it").performClick()
        assertEquals(listOf("plan 2026-12-21 Dinner title=null recipe=rc1 servings=4"), b.log)
    }

    @Test fun planningAMealFromARecipe() {
        val b = FakeMeals()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Plan Dinner on Tue 22 Dec").performClick()
        rule.onNodeWithText("Pasta").performClick()
        rule.onNodeWithText("Plan it").performClick()
        assertEquals(listOf("plan 2026-12-22 Dinner title=null recipe=rc1 servings=4"), b.log)
    }

    @Test fun detailSavesServingsAndCookAndTakesAMealOff() {
        val b = FakeMeals()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Pasta night").performClick()
        rule.onNodeWithText("The recipe has a newer version (3). This meal keeps version 2 until you update it.").assertExists()
        rule.onNodeWithContentDescription("Servings").performTextReplacement("6")
        rule.onNodeWithText("Joss Cedar").performClick()
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("change ml1 day=null slot=null servings=6 cook=m-g2 latest=null"), b.log)
        rule.onNodeWithText("Pasta night").performClick()
        rule.onNodeWithText("Use the newest recipe version").performClick()
        rule.onNodeWithText("Pasta night").performClick()
        rule.onNodeWithText("Take it off the plan").performClick()
        assertEquals(listOf("change ml1 day=null slot=null servings=6 cook=m-g2 latest=null", "change ml1 day=null slot=null servings=null cook=null latest=true", "remove ml1"), b.log)
        rule.onNodeWithText("Pasta night").assertDoesNotExist()
    }

    @Test fun aMealMovesWithTheScreenReaderActions() {
        val b = FakeMeals()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        m.nudge(b.all[0], 1, 0)
        m.nudge(b.all[0], 0, -1)
        assertEquals(listOf("change ml1 day=2026-12-23 slot=Dinner servings=null cook=null latest=null", "change ml1 day=2026-12-23 slot=Lunch servings=null cook=null latest=null"), b.log)
        // The edges do nothing.
        m.nudge(b.all[1], 0, 0)
        assertEquals(2, b.log.size)
    }

    @Test fun movingToAnotherWeekChangesTheRange() {
        val m = model(FakeMeals())
        m.shift(1)
        assertEquals(LocalDate.of(2026, 12, 28), m.state.value.start)
        m.shift(-2)
        assertEquals(LocalDate.of(2026, 12, 14), m.state.value.start)
    }

    @Test fun aSwapOnOneMealIsShownAndCanBeTakenOff() {
        val b = FakeMeals()
        b.all[0] = b.all[0].copy(swaps = listOf(org.famlogic.core.api.models.MealSwap("peanut butter", "sunflower seed butter")))
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { MealsCard(m) } }
        rule.onNodeWithText("Pasta night").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Swapped for this meal only").assertExists()
        rule.onNodeWithText("sunflower seed butter instead of peanut butter.").assertExists()
        rule.onNodeWithText(MealWords.SWAP_NOTE).assertExists()
        rule.onNodeWithText("Use peanut butter again").performClick(); rule.waitForIdle()
        assertEquals("unswap ml1 peanut butter", b.log.last())
        rule.onNodeWithText("Swapped for this meal only").assertDoesNotExist()
    }

    @Test fun theShoppingLineSaysWhatItWasBoughtInsteadOf() {
        val l = MealPreviewLine("Sunflower seed butter", listOf("Pasta night"), 1.0, "jar", null, "peanut butter")
        assertEquals("1 jar Sunflower seed butter for Pasta night, instead of peanut butter", MealWords.shoppingLine(l))
    }
}

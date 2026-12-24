package org.famlogic.core.meals

import java.io.IOException
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.MealsApi
import org.famlogic.core.api.apis.RecipesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.ChangeMealRequest
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.MealPreviewLine
import org.famlogic.core.api.models.PlanMealRequest
import org.famlogic.core.recipes.RecipeWords
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Dates and words for the meal plan (the same as web/src/meals/weeks.ts). */
object MealWords {
    fun weekStart(d: LocalDate): LocalDate = d.with(java.time.temporal.TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
    fun weekDays(start: LocalDate): List<LocalDate> = (0L until 7L).map { start.plusDays(it) }

    /** "Mon 21 Dec". */
    fun dayLabel(d: LocalDate): String = d.format(DateTimeFormatter.ofPattern("EEE d MMM", Locale.getDefault()))

    /** Where a meal goes when nudged: dx changes the day, dy the slot. Null at an edge. */
    fun nudge(days: List<LocalDate>, slots: List<String>, day: LocalDate, slot: String, dx: Int, dy: Int): Pair<LocalDate, String>? {
        val di = days.indexOf(day)
        val si = slots.indexOf(slot)
        if (di < 0 || si < 0) return null
        val nd = di + dx
        val ns = si + dy
        if (nd !in days.indices || ns !in slots.indices || (nd == di && ns == si)) return null
        return days[nd] to slots[ns]
    }

    fun mealLine(m: Meal) = m.title + if (m.leftoverOf != null) " (leftovers)" else ""

    fun shoppingLine(l: MealPreviewLine): String {
        val what = if (l.toTaste == true) "${l.name}, to taste"
        else listOf(if (l.quantity != null) RecipeWords.amount(l.quantity) else "", l.unit ?: "", l.name).filter { it.isNotEmpty() }.joinToString(" ")
        return "$what for ${l.meals.joinToString(", ")}" + (if (!l.swappedFor.isNullOrEmpty()) ", instead of ${l.swappedFor}" else "")
    }

    fun swapLine(v: org.famlogic.core.api.models.MealSwap) = "${v.use} instead of ${v.insteadOf}."
    const val SWAP_NOTE = "The recipe is unchanged, and the food tag check above still looks at the recipe's own ingredients. A swap does not make a meal safe: check the labels."
}

data class MealRecipe(val id: String, val title: String, val ingredients: List<String> = emptyList())
data class MealCook(val id: String, val name: String)

interface MealsBackend {
    suspend fun meals(groupId: String, from: LocalDate, days: Int): List<Meal>
    suspend fun slots(groupId: String): List<String>
    suspend fun shopping(groupId: String, from: LocalDate, days: Int): List<MealPreviewLine>
    suspend fun plan(groupId: String, request: PlanMealRequest): Meal
    suspend fun change(groupId: String, mealId: String, request: ChangeMealRequest): Meal
    suspend fun remove(groupId: String, mealId: String)
    suspend fun recipes(groupId: String): List<MealRecipe>
    suspend fun cooks(groupId: String): List<MealCook>
    suspend fun setSwap(groupId: String, mealId: String, insteadOf: String, use: String): Meal = error("no server")
    suspend fun clearSwap(groupId: String, mealId: String, insteadOf: String): Meal = error("no server")
    /** Meals had before, for a day; never fails the screen. */
    suspend fun ideas(groupId: String, day: LocalDate): List<MealIdea> = emptyList()
}

data class MealIdea(val title: String, val recipeId: String?, val times: Int)

object NoMealsBackend : MealsBackend {
    override suspend fun meals(groupId: String, from: LocalDate, days: Int): List<Meal> = emptyList()
    override suspend fun slots(groupId: String): List<String> = listOf("Breakfast", "Lunch", "Dinner")
    override suspend fun shopping(groupId: String, from: LocalDate, days: Int): List<MealPreviewLine> = emptyList()
    override suspend fun plan(groupId: String, request: PlanMealRequest): Meal = error("no server")
    override suspend fun change(groupId: String, mealId: String, request: ChangeMealRequest): Meal = error("no server")
    override suspend fun remove(groupId: String, mealId: String) = error("no server")
    override suspend fun recipes(groupId: String): List<MealRecipe> = emptyList()
    override suspend fun cooks(groupId: String): List<MealCook> = emptyList()
}

class ApiMealsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : MealsBackend {
    private val api = MealsApi(baseUrl, client)
    private val recipesApi = RecipesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun meals(groupId: String, from: LocalDate, days: Int) = guarded { api.listMeals(groupId, from.toString(), days).meals }
    override suspend fun slots(groupId: String) = guarded { api.getMealSlots(groupId).slots }
    override suspend fun shopping(groupId: String, from: LocalDate, days: Int) = guarded { api.previewMealShopping(groupId, from.toString(), days).lines }
    override suspend fun plan(groupId: String, request: PlanMealRequest) = guarded { api.planMeal(groupId, request) }
    override suspend fun change(groupId: String, mealId: String, request: ChangeMealRequest) = guarded { api.changeMeal(groupId, mealId, request) }
    override suspend fun remove(groupId: String, mealId: String) = guarded { api.removeMeal(groupId, mealId) }
    override suspend fun recipes(groupId: String) = guarded { recipesApi.listRecipes(groupId).recipes.map { r -> MealRecipe(r.id, r.title, r.ingredients.map { it.name }) } }
    override suspend fun setSwap(groupId: String, mealId: String, insteadOf: String, use: String) = guarded { api.setMealSwap(groupId, mealId, org.famlogic.core.api.models.SetMealSwapRequest(insteadOf, use)) }
    override suspend fun clearSwap(groupId: String, mealId: String, insteadOf: String) = guarded { api.clearMealSwap(groupId, mealId, insteadOf) }
    override suspend fun ideas(groupId: String, day: LocalDate) = guarded { api.suggestMeals(groupId, day.toString()).suggestions.map { MealIdea(it.title, it.recipeId, it.times) } }
    override suspend fun cooks(groupId: String) = guarded { groups.listMembers(groupId).members.filter { !it.suspended }.map { MealCook(it.membershipId, it.displayName) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class Planning(val day: LocalDate, val slot: String, val recipeId: String = "", val text: String = "", val servings: String = "4", val ideas: List<MealIdea> = emptyList())
data class MealDetail(val meal: Meal, val servings: String, val cookId: String)

data class MealsState(
    val loaded: Boolean = false,
    val start: LocalDate = MealWords.weekStart(LocalDate.now()),
    val slots: List<String> = listOf("Breakfast", "Lunch", "Dinner"),
    val meals: List<Meal> = emptyList(),
    val shopping: List<MealPreviewLine> = emptyList(),
    val recipes: List<MealRecipe> = emptyList(),
    val cooks: List<MealCook> = emptyList(),
    val planning: Planning? = null,
    val detail: MealDetail? = null,
    val busy: Boolean = false,
    val error: String = "",
) {
    val days: List<LocalDate> get() = MealWords.weekDays(start)
    fun mealsIn(day: LocalDate, slot: String) = meals.filter { it.day == day.toString() && it.slot == slot }
}

/** The meal plan: a week of slots. A meal moves by press, hold and drag, or by the accessibility actions the screen offers. */
class MealsModel(
    private val backend: () -> MealsBackend?,
    private val scope: CoroutineScope,
    private val today: () -> LocalDate = { LocalDate.now() },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(MealsState(start = MealWords.weekStart(today())))
    val state: StateFlow<MealsState> = _state
    var groupId: String? = null
        private set

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = MealsState(start = MealWords.weekStart(today()))
        this.groupId = groupId
        val g = groupId
        scope.launch {
            val b = backend() ?: return@launch
            val r = runCatching { b.recipes(g) }.getOrNull()
            val c = runCatching { b.cooks(g) }.getOrNull()
            _state.update { it.copy(recipes = r ?: it.recipes, cooks = c ?: it.cooks) }
            load()
        }
    }

    fun clear() { groupId = null; _state.value = MealsState(start = MealWords.weekStart(today())) }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        val from = _state.value.start
        try {
            val m = b.meals(g, from, 7)
            val s = b.slots(g)
            val p = b.shopping(g, from, 7)
            _state.update { it.copy(loaded = true, meals = m, slots = s, shopping = p, error = "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loaded = true) }
            problem(e, "Could not load the meal plan.")
        }
    }

    fun shift(weeks: Int) {
        _state.update { it.copy(start = it.start.plusDays(7L * weeks)) }
        scope.launch { load() }
    }

    private fun act(fallback: String, block: suspend (MealsBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try { block(b, g); load() } catch (e: ShellProblem) { problem(e, fallback) }
            _state.update { it.copy(busy = false) }
        }
    }

    // Planning
    fun startPlan(day: LocalDate, slot: String) {
        _state.update { it.copy(planning = Planning(day, slot)) }
        val b = backend() ?: return
        val g = groupId ?: return
        scope.launch {
            // Ideas from past weeks are a convenience: a failure just leaves the list empty.
            val ideas = runCatching { b.ideas(g, day) }.getOrDefault(emptyList())
            _state.update { s -> s.copy(planning = s.planning?.takeIf { it.day == day && it.slot == slot }?.copy(ideas = ideas) ?: s.planning) }
        }
    }
    fun useIdea(i: MealIdea) = editPlan { it.copy(recipeId = i.recipeId.orEmpty(), text = if (i.recipeId == null) i.title else "") }
    fun editPlan(f: (Planning) -> Planning) = _state.update { s -> s.copy(planning = s.planning?.let(f)) }
    fun cancelPlan() = _state.update { it.copy(planning = null) }
    fun canPlan(p: Planning?) = p != null && (p.recipeId.isNotEmpty() || p.text.isNotBlank())

    fun savePlan() {
        val p = _state.value.planning ?: return
        if (!canPlan(p)) return
        _state.update { it.copy(planning = null) }
        val n = p.servings.trim().toIntOrNull()
        val req = PlanMealRequest(
            day = p.day.toString(), slot = p.slot,
            title = if (p.recipeId.isEmpty()) p.text.trim() else null,
            recipeId = p.recipeId.ifEmpty { null },
            servings = if (n != null && n >= 1) n else null,
        )
        act("That did not work.") { b, g -> b.plan(g, req) }
    }

    // Details
    fun open(m: Meal) = _state.update { it.copy(detail = MealDetail(m, m.servings.toString(), m.cookId.orEmpty())) }
    fun editDetail(f: (MealDetail) -> MealDetail) = _state.update { s -> s.copy(detail = s.detail?.let(f)) }
    fun closeDetail() = _state.update { it.copy(detail = null) }

    fun saveDetail() {
        val d = _state.value.detail ?: return
        _state.update { it.copy(detail = null) }
        val n = d.servings.trim().toIntOrNull()
        val servings = if (n != null && n >= 1 && n != d.meal.servings) n else null
        val cook = if (d.cookId != d.meal.cookId.orEmpty()) d.cookId else null
        if (servings == null && cook == null) return
        act("That did not work.") { b, g -> b.change(g, d.meal.id, ChangeMealRequest(servings = servings, cookId = cook)) }
    }

    /** Uses something else for one ingredient of this meal only. The recipe is not changed and the food tag check still looks at the recipe's own ingredients. */
    fun useSwap(insteadOf: String, use: String) = swap("Could not record the swap.") { b, g, id -> b.setSwap(g, id, insteadOf, use) }
    fun clearSwap(insteadOf: String) = swap("Could not take the swap off.") { b, g, id -> b.clearSwap(g, id, insteadOf) }

    private fun swap(fallback: String, call: suspend (MealsBackend, String, String) -> Meal) {
        val g = groupId ?: return
        val d = _state.value.detail ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val m = call(b, g, d.meal.id)
                _state.update { s -> s.copy(detail = s.detail?.takeIf { it.meal.id == m.id }?.copy(meal = m) ?: s.detail) }
                load()
            } catch (e: ShellProblem) { problem(e, fallback) }
            _state.update { it.copy(busy = false) }
        }
    }

    fun useLatestRecipe() {
        val d = _state.value.detail ?: return
        _state.update { it.copy(detail = null) }
        act("That did not work.") { b, g -> b.change(g, d.meal.id, ChangeMealRequest(useLatestRecipe = true)) }
    }

    fun takeOff() {
        val d = _state.value.detail ?: return
        _state.update { it.copy(detail = null) }
        act("That did not work.") { b, g -> b.remove(g, d.meal.id) }
    }

    /** Moves a meal to another day or slot (drag drop, or an accessibility action). */
    fun move(m: Meal, day: LocalDate, slot: String) {
        if (m.day == day.toString() && m.slot == slot) return
        act("That did not work.") { b, g -> b.change(g, m.id, ChangeMealRequest(day = day.toString(), slot = slot)) }
    }

    /** One step left, right, up or down; used by the accessibility actions. */
    fun nudge(m: Meal, dx: Int, dy: Int) {
        val s = _state.value
        val to = MealWords.nudge(s.days, s.slots, LocalDate.parse(m.day), m.slot, dx, dy) ?: return
        move(m, to.first, to.second)
    }
}

package org.famlogic.core.recipes

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.RecipesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Recipe
import org.famlogic.core.api.models.RecipeIngredient
import org.famlogic.core.api.models.SaveRecipeRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Plain words for recipes (the same as web/src/recipes/words.ts). */
object RecipeWords {
    /** "1.5", "200" and so on, without a trailing zero. */
    fun amount(q: Double?): String {
        if (q == null) return ""
        val r = Math.round(q * 100) / 100.0
        return if (r == Math.floor(r)) r.toLong().toString() else r.toString()
    }

    /** One ingredient line as it is read aloud: "200 g Pasta" or "Salt, to taste". */
    fun line(g: RecipeIngredient): String {
        val qty = if (g.toTaste == true) "" else listOf(amount(g.quantity), g.unit ?: "").filter { it.isNotEmpty() }.joinToString(" ")
        val base = if (qty.isNotEmpty()) "$qty ${g.name}" else g.name
        val extra = listOf(if (g.toTaste == true) "to taste" else "", g.note ?: "").filter { it.isNotEmpty() }.joinToString(", ")
        return if (extra.isNotEmpty()) "$base, $extra" else base
    }

    /** Blank is no quantity (null), a number is a number, anything else is [BAD]. */
    const val BAD = -1.0
    fun parseQuantity(text: String): Double? {
        val t = text.trim()
        if (t.isEmpty()) return null
        val n = t.replace(',', '.').toDoubleOrNull()
        return if (n != null && n.isFinite() && n >= 0) n else BAD
    }

    fun stepsFrom(text: String): List<String> = text.split('\n').map { it.trim() }.filter { it.isNotEmpty() }

    fun meta(r: Recipe) = "Serves ${r.servings} \u00b7 " + (if (r.audience == Recipe.Audience.group) "Shown to the group" else "Private") + " \u00b7 Version ${r.rev}"
}

interface RecipesBackend {
    suspend fun list(groupId: String): List<Recipe>
    suspend fun scale(groupId: String, recipeId: String, servings: Int): List<RecipeIngredient>
    suspend fun save(groupId: String, existing: Recipe?, request: SaveRecipeRequest)
    suspend fun retire(groupId: String, recipeId: String)
}

object NoRecipesBackend : RecipesBackend {
    override suspend fun list(groupId: String): List<Recipe> = emptyList()
    override suspend fun scale(groupId: String, recipeId: String, servings: Int): List<RecipeIngredient> = emptyList()
    override suspend fun save(groupId: String, existing: Recipe?, request: SaveRecipeRequest) = error("no server")
    override suspend fun retire(groupId: String, recipeId: String) = error("no server")
}

class ApiRecipesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : RecipesBackend {
    private val api = RecipesApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listRecipes(groupId).recipes }
    override suspend fun scale(groupId: String, recipeId: String, servings: Int) = guarded { api.scaleRecipe(groupId, recipeId, servings).ingredients }
    override suspend fun save(groupId: String, existing: Recipe?, request: SaveRecipeRequest) {
        guarded { if (existing == null) api.createRecipe(groupId, request) else api.reviseRecipe(groupId, existing.id, request) }
    }
    override suspend fun retire(groupId: String, recipeId: String) = guarded { api.retireRecipe(groupId, recipeId) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class IngredientRow(val qty: String = "", val unit: String = "", val name: String = "", val toTaste: Boolean = false)

data class RecipeDraft(
    val existing: Recipe? = null,
    val title: String = "",
    val servings: String = "4",
    val shared: Boolean = false,
    val rows: List<IngredientRow> = listOf(IngredientRow()),
    val steps: String = "",
) {
    val valid get() = title.isNotBlank() && (servings.trim().toIntOrNull() ?: 0) in 1..200 &&
        rows.all { it.name.isNotBlank() && RecipeWords.parseQuantity(it.qty) != RecipeWords.BAD }
}

data class RecipesState(
    val loading: Boolean = true,
    val list: List<Recipe> = emptyList(),
    val openId: String = "",
    /** Servings being previewed for the open recipe, and its scaled ingredients; never saved. */
    val servings: Int = 0,
    val scaled: List<RecipeIngredient> = emptyList(),
    val draft: RecipeDraft? = null,
    val busy: String = "",
    val error: String = "",
)

/** Recipes: a kitchen reference and an ingredient source. Scaling is a preview from the server and never changes the saved recipe. */
class RecipesModel(
    private val backend: () -> RecipesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(RecipesState())
    val state: StateFlow<RecipesState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = RecipesState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = RecipesState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    /** A recipe asked for by id (a search result): opens it once the list is known; nothing happens when it is not there. */
    fun reveal(recipeId: String) { wanted = recipeId; showWanted() }
    private var wanted: String? = null
    private fun showWanted() {
        val id = wanted ?: return
        val r = _state.value.list.firstOrNull { it.id == id } ?: return
        wanted = null
        if (_state.value.openId != r.id) toggle(r)
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            _state.update { it.copy(loading = false, list = list, error = if (keepError) it.error else "") }
            showWanted()
        } catch (e: ShellProblem) {
            _state.update { it.copy(loading = false) }
            problem(e, "Could not load recipes.")
        }
    }

    fun toggle(r: Recipe) {
        if (_state.value.openId == r.id) { _state.update { it.copy(openId = "", scaled = emptyList(), servings = 0) }; return }
        _state.update { it.copy(openId = r.id, servings = r.servings, scaled = r.ingredients) }
    }

    fun setServings(r: Recipe, n: Int) {
        val g = groupId ?: return
        val want = n.coerceIn(1, 200)
        _state.update { it.copy(servings = want) }
        if (want == r.servings) { _state.update { it.copy(scaled = r.ingredients) }; return }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val scaled = b.scale(g, r.id, want)
                _state.update { if (it.openId == r.id && it.servings == want) it.copy(scaled = scaled, error = "") else it }
            } catch (e: ShellProblem) { problem(e, "Could not scale that.") }
        }
    }

    fun startNew() = _state.update { it.copy(draft = RecipeDraft()) }
    fun startEdit(r: Recipe) = _state.update {
        it.copy(draft = RecipeDraft(r, r.title, r.servings.toString(), r.audience == Recipe.Audience.group,
            r.ingredients.map { g -> IngredientRow(g.quantity?.let(RecipeWords::amount) ?: "", g.unit ?: "", g.name, g.toTaste == true) }.ifEmpty { listOf(IngredientRow()) }, r.steps.joinToString("\n")))
    }
    fun edit(change: (RecipeDraft) -> RecipeDraft) = _state.update { s -> s.copy(draft = s.draft?.let(change)) }
    fun cancel() = _state.update { it.copy(draft = null) }

    private fun act(key: String, block: suspend (RecipesBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try { block(b, g) } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun save() {
        val d = _state.value.draft ?: return
        if (!d.valid) return
        val ingredients = d.rows.map {
            val q = RecipeWords.parseQuantity(it.qty)
            RecipeIngredient(
                name = it.name.trim(),
                quantity = if (!it.toTaste && q != null && q >= 0) q else null,
                unit = it.unit.trim().takeIf { u -> u.isNotEmpty() },
                toTaste = if (it.toTaste) true else null,
            )
        }
        _state.update { it.copy(draft = null, openId = if (d.existing != null) "" else it.openId) }
        act("save") { b, g -> b.save(g, d.existing, SaveRecipeRequest(d.title.trim(), d.servings.trim().toInt(), ingredients, RecipeWords.stepsFrom(d.steps), d.shared)) }
    }

    fun retire(r: Recipe) = act("r" + r.id) { b, g -> b.retire(g, r.id) }
}

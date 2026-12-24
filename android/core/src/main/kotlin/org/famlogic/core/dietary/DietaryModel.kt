package org.famlogic.core.dietary

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.DietaryApi
import org.famlogic.core.api.apis.ProfilesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateDietaryTagRequest
import org.famlogic.core.api.models.DietaryCheckRequest
import org.famlogic.core.api.models.AddDietarySwapRequest
import org.famlogic.core.api.models.DietaryCheckResult
import org.famlogic.core.api.models.DietarySwap
import org.famlogic.core.api.models.DietaryTag
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** A check and the names of the people it covered. */
data class DietaryChecked(val result: DietaryCheckResult, val names: Map<String, String>)

/** What Food tags and the meal check need from the server. The server decides who may see or add a tag. */
interface DietaryBackend {
    /** The tags on one person's card, or null when this person may not see them (the section then stays out of the way). */
    suspend fun tags(groupId: String, person: String): List<DietaryTag>?
    suspend fun add(groupId: String, person: String, kind: CreateDietaryTagRequest.Kind, label: String, level: CreateDietaryTagRequest.Level, until: String, mine: Boolean)
    suspend fun remove(groupId: String, tagId: String)
    /** Checks ingredient names against the tags of everyone with a person card here. Never says a meal is safe. */
    suspend fun check(groupId: String, ingredients: List<String>): DietaryChecked
    /** The group's own list of what to use instead. Starts empty. A swap shows beside a flagged ingredient and never clears it. */
    suspend fun swaps(groupId: String): Pair<List<DietarySwap>, String> = emptyList<DietarySwap>() to ""
    suspend fun addSwap(groupId: String, insteadOf: String, use: String, note: String): Unit = error("no server")
    suspend fun removeSwap(groupId: String, swapId: String): Unit = error("no server")
}

object NoDietaryBackend : DietaryBackend {
    override suspend fun tags(groupId: String, person: String): List<DietaryTag>? = emptyList()
    override suspend fun add(groupId: String, person: String, kind: CreateDietaryTagRequest.Kind, label: String, level: CreateDietaryTagRequest.Level, until: String, mine: Boolean) = error("no server")
    override suspend fun remove(groupId: String, tagId: String) = error("no server")
    override suspend fun check(groupId: String, ingredients: List<String>): DietaryChecked = error("no server")
}

class ApiDietaryBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : DietaryBackend {
    private val api = DietaryApi(baseUrl, client)
    private val profiles = ProfilesApi(baseUrl, client)

    override suspend fun tags(groupId: String, person: String): List<DietaryTag>? = try {
        guarded { api.listDietaryTags(groupId, person).tags }
    } catch (e: NotAllowed) { null }

    override suspend fun add(groupId: String, person: String, kind: CreateDietaryTagRequest.Kind, label: String, level: CreateDietaryTagRequest.Level, until: String, mine: Boolean) {
        guarded {
            api.createDietaryTag(groupId, CreateDietaryTagRequest(person, kind, label, level, newChangeId(), until.ifBlank { null },
                if (mine) CreateDietaryTagRequest.Source.self else CreateDietaryTagRequest.Source.planner))
        }
    }

    override suspend fun remove(groupId: String, tagId: String) = guarded { api.deleteDietaryTag(groupId, tagId) }

    override suspend fun check(groupId: String, ingredients: List<String>): DietaryChecked = try {
        guarded {
            val people = profiles.listProfiles(groupId).profiles.filter { it.species.isEmpty() && !it.memorial }
            DietaryChecked(
                api.checkDietary(groupId, DietaryCheckRequest(people.map { it.id }, ingredients)),
                people.associate { it.id to it.preferredName.ifEmpty { it.name } },
            )
        }
    } catch (e: NotAllowed) {
        throw ShellProblem("Not checked: you do not have access to food tags here.")
    }

    override suspend fun swaps(groupId: String) = guarded { api.listDietarySwaps(groupId).let { it.swaps to it.note } }
    override suspend fun addSwap(groupId: String, insteadOf: String, use: String, note: String) { guarded { api.addDietarySwap(groupId, AddDietarySwapRequest(insteadOf, use, note.ifBlank { null })) } }
    override suspend fun removeSwap(groupId: String, swapId: String) { guarded { api.deleteDietarySwap(groupId, swapId) } }

    private class NotAllowed : Exception()

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        when (e.statusCode) {
            401 -> throw ShellProblem("You were signed out. Sign in again.", signedOut = true)
            403, 404 -> throw NotAllowed()
            else -> throw ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
        }
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** The same wording as the web (web/src/profiles/DietaryTags.svelte and web/src/meals/Dietary.svelte). */
object DietaryWords {
    val kinds = listOf(
        CreateDietaryTagRequest.Kind.allergy to "Allergy", CreateDietaryTagRequest.Kind.intolerance to "Intolerance",
        CreateDietaryTagRequest.Kind.religious to "Religious", CreateDietaryTagRequest.Kind.ethical to "Ethical",
        CreateDietaryTagRequest.Kind.dislike to "Dislike", CreateDietaryTagRequest.Kind.custom to "Other",
    )
    val levels = listOf(
        CreateDietaryTagRequest.Level.required to "Must avoid", CreateDietaryTagRequest.Level.strong to "Strongly prefer to avoid",
        CreateDietaryTagRequest.Level.ordinary to "Prefer to avoid",
    )

    fun kind(k: DietaryTag.Kind) = when (k) {
        DietaryTag.Kind.allergy -> "Allergy"; DietaryTag.Kind.intolerance -> "Intolerance"; DietaryTag.Kind.religious -> "Religious"
        DietaryTag.Kind.ethical -> "Ethical"; DietaryTag.Kind.dislike -> "Dislike"; DietaryTag.Kind.custom -> "Other"
    }

    fun level(l: DietaryTag.Level) = when (l) {
        DietaryTag.Level.required -> "Must avoid"; DietaryTag.Level.strong -> "Strongly prefer to avoid"; DietaryTag.Level.ordinary -> "Prefer to avoid"
    }

    /** One tag's second line: kind, how firm, and an end date for a temporary one. */
    fun detail(t: DietaryTag) = "${kind(t.kind)} \u00B7 ${level(t.level)}" + if (t.until.isNotEmpty()) " \u00B7 until ${t.until}" else ""

    /** The meal check's wording for how firm a tag is. */
    fun conflictLevel(level: String) = when (level) {
        "required" -> "Must avoid"; "strong" -> "Strongly prefers to avoid"; "ordinary" -> "Prefers to avoid"; else -> level
    }

    const val SWAPS_NOTE = "Your group's own list of what to use instead. It starts empty. A swap shows beside a flagged ingredient and never clears it."
    fun swapLine(w: DietarySwap) = "Instead of ${w.insteadOf}, use ${w.use}" + (if (w.note.isNotEmpty()) ". ${w.note}" else "")
    fun fromYourList(w: DietarySwap) = "From your list: use ${w.use}" + (if (w.note.isNotEmpty()) ". ${w.note.trimEnd('.')}" else "") + "."

    fun checkedFor(n: Int) = "Checked for $n ${if (n == 1) "person" else "people"} with a card."
}

data class FoodDraft(
    val label: String = "",
    val kind: CreateDietaryTagRequest.Kind = CreateDietaryTagRequest.Kind.allergy,
    val level: CreateDietaryTagRequest.Level = CreateDietaryTagRequest.Level.required,
    val until: String = "",
)

data class FoodState(
    val tags: List<DietaryTag> = emptyList(),
    val visible: Boolean = true,
    val adding: FoodDraft? = null,
    val busy: Boolean = false,
    val error: String = "",
)

data class SwapsState(
    val open: Boolean = false,
    val swaps: List<DietarySwap> = emptyList(),
    val note: String = "",
    val insteadOf: String = "",
    val use: String = "",
    val extra: String = "",
    val busy: Boolean = false,
    val error: String = "",
)

data class MealCheckState(val result: DietaryChecked? = null, val said: String = "", val busy: Boolean = false)

class DietaryModel(
    private val backend: () -> DietaryBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _food = MutableStateFlow(FoodState())
    val food: StateFlow<FoodState> = _food
    private val _check = MutableStateFlow(MealCheckState())
    val check: StateFlow<MealCheckState> = _check
    private val _swaps = MutableStateFlow(SwapsState())
    val swaps: StateFlow<SwapsState> = _swaps
    private var groupId: String? = null
    private var person: String? = null
    private var mine = false

    /** Show one person's tags. Another person starts from a clean section. */
    fun open(groupId: String, person: String, mine: Boolean) {
        if (this.person != person) _food.value = FoodState()
        this.groupId = groupId; this.person = person; this.mine = mine
        scope.launch { load() }
    }

    fun clear() { groupId = null; person = null; _food.value = FoodState(); _check.value = MealCheckState() }

    private suspend fun load() {
        val g = groupId ?: return
        val p = person ?: return
        val b = backend() ?: return
        try {
            val tags = b.tags(g, p)
            _food.update { if (tags == null) it.copy(visible = false) else it.copy(tags = tags, visible = true, error = "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _food.update { it.copy(error = e.message ?: "Could not load food tags.") }
        }
    }

    private fun act(fallback: String, call: suspend (DietaryBackend, String) -> Unit) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            _food.update { it.copy(busy = true) }
            try {
                call(b, g)
                _food.update { it.copy(error = "") }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _food.update { it.copy(error = e.message ?: fallback) }
            } finally {
                _food.update { it.copy(busy = false) }
                load()
            }
        }
    }

    fun startAdding() = _food.update { it.copy(adding = FoodDraft(), error = "") }
    fun cancelAdding() = _food.update { it.copy(adding = null) }
    fun edit(d: FoodDraft) = _food.update { it.copy(adding = d) }

    fun add() {
        val d = _food.value.adding ?: return
        val p = person ?: return
        if (d.label.isBlank()) return
        act("Could not add this.") { b, g ->
            b.add(g, p, d.kind, d.label.trim(), d.level, d.until, mine)
            _food.update { it.copy(adding = null) }
        }
    }

    fun remove(t: DietaryTag) = act("Could not remove this.") { b, g -> b.remove(g, t.id) }

    /** Checks a meal's ingredients. If it cannot be checked it says so; it never implies a meal is safe. */
    fun checkMeal(groupId: String, ingredients: List<String>) {
        scope.launch {
            val b = backend() ?: return@launch
            _check.value = MealCheckState(busy = true)
            try {
                _check.value = MealCheckState(result = b.check(groupId, ingredients))
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _check.value = MealCheckState(said = if (e.message?.startsWith("Not checked") == true) e.message!! else "Not checked: could not reach the food tags.")
            }
        }
    }

    fun clearCheck() { _check.value = MealCheckState() }

    // The group's food swap list.
    private suspend fun loadSwaps(g: String) {
        val b = backend() ?: return
        try {
            val (list, note) = b.swaps(g)
            _swaps.update { it.copy(swaps = list, note = note, error = "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _swaps.update { it.copy(error = "Could not load the swap list.") }
        } catch (e: Exception) {
            _swaps.update { it.copy(error = "You do not have access to the swap list here.") }
        }
    }

    fun openSwaps(groupId: String) { _swaps.update { it.copy(open = true, error = "") }; scope.launch { loadSwaps(groupId) } }
    fun closeSwaps() = _swaps.update { it.copy(open = false) }
    fun editSwap(insteadOf: String? = null, use: String? = null, extra: String? = null) =
        _swaps.update { it.copy(insteadOf = insteadOf ?: it.insteadOf, use = use ?: it.use, extra = extra ?: it.extra) }

    fun addSwap(groupId: String) {
        val s = _swaps.value
        if (s.insteadOf.isBlank() || s.use.isBlank()) return
        swapAct(groupId, "Could not add the swap.") { b -> b.addSwap(groupId, s.insteadOf.trim(), s.use.trim(), s.extra.trim()); _swaps.update { it.copy(insteadOf = "", use = "", extra = "") } }
    }

    fun removeSwap(groupId: String, w: DietarySwap) = swapAct(groupId, "Could not remove the swap.") { b -> b.removeSwap(groupId, w.id) }

    private fun swapAct(g: String, fallback: String, call: suspend (DietaryBackend) -> Unit) {
        _swaps.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                call(b)
                loadSwaps(g)
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _swaps.update { it.copy(error = fallback) }
            } catch (e: Exception) {
                _swaps.update { it.copy(error = "You may not change the swap list.") }
            }
            _swaps.update { it.copy(busy = false) }
        }
    }
}

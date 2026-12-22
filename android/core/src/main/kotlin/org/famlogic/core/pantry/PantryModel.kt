package org.famlogic.core.pantry

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.PantryApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AddPantryItemRequest
import org.famlogic.core.api.models.AdjustPantryRequest
import org.famlogic.core.api.models.ConfirmPurchaseRequest
import org.famlogic.core.api.models.PantryAdjustment
import org.famlogic.core.api.models.PantryItem
import org.famlogic.core.api.models.PurchaseLine
import org.famlogic.core.recipes.RecipeWords
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What the Pantry shows (the same as web/src/pantry/Pantry.svelte). */
object PantryWords {
    /** The reasons a person can pick, in the web's order and words. */
    val reasons = listOf(
        AdjustPantryRequest.Reason.used to "Used",
        AdjustPantryRequest.Reason.discarded to "Thrown away",
        AdjustPantryRequest.Reason.donated to "Given away",
        AdjustPantryRequest.Reason.frozen to "Moved to the freezer",
        AdjustPantryRequest.Reason.correction to "Correction",
    )

    /** "Pasta 500 g, cupboard". */
    fun line(i: PantryItem) = i.name + " " + onHand(i) + (if (!i.location.isNullOrEmpty()) ", ${i.location}" else "")
    fun onHand(i: PantryItem) = RecipeWords.amount(i.quantity) + (if (!i.unit.isNullOrEmpty()) " ${i.unit}" else "")

    /** "+2, purchase  2026-12-22". */
    fun historyLine(h: PantryAdjustment) = (if (h.delta > 0) "+" else "") + RecipeWords.amount(h.delta) + ", ${h.reason}  ${h.at.take(10)}"

    /** Used, thrown away, given away and frozen take stock out; a correction is signed by the amount typed. */
    fun delta(reason: AdjustPantryRequest.Reason, q: Double) = if (reason == AdjustPantryRequest.Reason.correction) q else -q
}

interface PantryBackend {
    suspend fun items(groupId: String): List<PantryItem>
    suspend fun history(groupId: String, itemId: String): List<PantryAdjustment>
    suspend fun add(groupId: String, request: AddPantryItemRequest)
    suspend fun adjust(groupId: String, itemId: String, request: AdjustPantryRequest)
    suspend fun purchase(groupId: String, line: PurchaseLine)
    suspend fun retire(groupId: String, itemId: String)
}

object NoPantryBackend : PantryBackend {
    override suspend fun items(groupId: String): List<PantryItem> = emptyList()
    override suspend fun history(groupId: String, itemId: String): List<PantryAdjustment> = emptyList()
    override suspend fun add(groupId: String, request: AddPantryItemRequest) = error("no server")
    override suspend fun adjust(groupId: String, itemId: String, request: AdjustPantryRequest) = error("no server")
    override suspend fun purchase(groupId: String, line: PurchaseLine) = error("no server")
    override suspend fun retire(groupId: String, itemId: String) = error("no server")
}

class ApiPantryBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : PantryBackend {
    private val api = PantryApi(baseUrl, client)
    override suspend fun items(groupId: String) = guarded { api.listPantry(groupId).items }
    override suspend fun history(groupId: String, itemId: String) = guarded { api.listPantryAdjustments(groupId, itemId).adjustments }
    override suspend fun add(groupId: String, request: AddPantryItemRequest) { guarded { api.addPantryItem(groupId, request) } }
    override suspend fun adjust(groupId: String, itemId: String, request: AdjustPantryRequest) { guarded { api.adjustPantryItem(groupId, itemId, request) } }
    override suspend fun purchase(groupId: String, line: PurchaseLine) { guarded { api.confirmPurchase(groupId, ConfirmPurchaseRequest(listOf(line))) } }
    override suspend fun retire(groupId: String, itemId: String) { guarded { api.retirePantryItem(groupId, itemId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

sealed interface PantryForm {
    data class Add(val name: String = "", val unit: String = "", val location: String = "") : PantryForm
    data class Buy(val name: String = "", val quantity: String = "", val unit: String = "") : PantryForm
    data class Open(val item: PantryItem, val reason: AdjustPantryRequest.Reason = AdjustPantryRequest.Reason.used, val change: String = "", val history: List<PantryAdjustment> = emptyList()) : PantryForm
}

data class PantryState(
    val loaded: Boolean = false,
    val items: List<PantryItem> = emptyList(),
    val form: PantryForm? = null,
    val busy: Boolean = false,
    val error: String = "",
)

/** The pantry: what is on hand. Stock changes only as dated events with a reason, and only a confirmed purchase adds what was bought. */
class PantryModel(
    private val backend: () -> PantryBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(PantryState())
    val state: StateFlow<PantryState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = PantryState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = PantryState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            _state.update { it.copy(loaded = true, items = b.items(g), error = "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loaded = true) }
            problem(e, "Could not load the pantry.")
        }
    }

    fun startAdd() = _state.update { it.copy(form = PantryForm.Add()) }
    fun startBuy() = _state.update { it.copy(form = PantryForm.Buy()) }
    fun cancel() = _state.update { it.copy(form = null) }
    fun edit(f: PantryForm) = _state.update { it.copy(form = f) }

    fun show(item: PantryItem) {
        _state.update { it.copy(form = PantryForm.Open(item)) }
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            // The history is a convenience: if it cannot be read the item still opens.
            val h = runCatching { b.history(g, item.id) }.getOrDefault(emptyList())
            _state.update { s -> val f = s.form; if (f is PantryForm.Open && f.item.id == item.id) s.copy(form = f.copy(history = h)) else s }
        }
    }

    fun canSave(f: PantryForm?): Boolean = when (f) {
        is PantryForm.Add -> f.name.isNotBlank()
        is PantryForm.Buy -> f.name.isNotBlank() && f.quantity.isNotBlank()
        is PantryForm.Open -> f.change.isNotBlank()
        null -> false
    }

    fun save() {
        val g = groupId ?: return
        val f = _state.value.form ?: return
        if (!canSave(f)) return
        val q = when (f) {
            is PantryForm.Buy -> RecipeWords.parseQuantity(f.quantity)
            is PantryForm.Open -> RecipeWords.parseQuantity(f.change)
            else -> 0.0
        }
        if (f !is PantryForm.Add && (q == null || q == RecipeWords.BAD || q <= 0)) {
            _state.update { it.copy(error = if (f is PantryForm.Buy) "Enter how much came home, such as 2 or 0.5." else "Enter how much, such as 1 or 0.5.") }
            return
        }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                when (f) {
                    is PantryForm.Add -> b.add(g, AddPantryItemRequest(f.name.trim(), f.unit.trim().ifEmpty { null }, f.location.trim().ifEmpty { null }))
                    is PantryForm.Buy -> b.purchase(g, PurchaseLine(f.name.trim(), q!!, f.unit.trim().ifEmpty { null }))
                    is PantryForm.Open -> b.adjust(g, f.item.id, AdjustPantryRequest(PantryWords.delta(f.reason, q!!), f.reason))
                }
            } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = false, form = if (failed) it.form else null) }
            val keep = _state.value.error.takeIf { failed }
            load()
            if (keep != null) _state.update { it.copy(error = keep) }
        }
    }

    fun retire() {
        val g = groupId ?: return
        val f = _state.value.form as? PantryForm.Open ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try { b.retire(g, f.item.id) } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = false, form = if (failed) it.form else null) }
            val keep = _state.value.error.takeIf { failed }
            load()
            if (keep != null) _state.update { it.copy(error = keep) }
        }
    }
}

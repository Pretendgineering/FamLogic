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
import org.famlogic.core.api.models.AddPantryLotRequest
import org.famlogic.core.api.models.AdjustPantryRequest
import org.famlogic.core.api.models.ClosePantryLotRequest
import org.famlogic.core.api.models.PantryLot
import org.famlogic.core.api.models.PantryReminder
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

    /** What can be said about a batch that is finished with. */
    val closings = listOf(
        ClosePantryLotRequest.How.used to "Used",
        ClosePantryLotRequest.How.discarded to "Thrown away",
        ClosePantryLotRequest.How.donated to "Given away",
        ClosePantryLotRequest.How.frozen to "Frozen",
    )

    /** A batch is due soon when its date is within a week or already past. A date passing removes nothing. */
    fun dueSoon(lots: List<PantryLot>) = lots.filter { it.due != null && it.days <= 7 }

    private fun dayWords(d: String, locale: java.util.Locale): String = runCatching {
        java.time.format.DateTimeFormatter.ofPattern("EEE d MMM", locale).format(java.time.LocalDate.parse(d))
    }.getOrDefault(d)

    /** "Use by Sat 26 Dec, in 2 days". Empty when the batch has no date. */
    fun lotWords(l: PantryLot, locale: java.util.Locale = java.util.Locale.getDefault()): String {
        val due = l.due ?: return ""
        val label = if (l.dueKind == PantryLot.DueKind.use_by) "Use by" else "Best before"
        val rel = when {
            l.days < 0 -> "${-l.days} ${if (l.days == -1) "day" else "days"} ago"
            l.days == 0 -> "today"
            else -> "in ${l.days} ${if (l.days == 1) "day" else "days"}"
        }
        return "$label ${dayWords(due, locale)}, $rel"
    }

    /** "Pasta, 500 g. Use by Sat 26 Dec, in 2 days. The date has passed: check it yourself before you use it." Never says a food is safe or unsafe. */
    fun soonLine(l: PantryLot, locale: java.util.Locale = java.util.Locale.getDefault()): String =
        RecipeWords.amount(l.quantity) + (if (!l.unit.isNullOrEmpty()) " ${l.unit}" else "") + ". " + lotWords(l, locale) + "." +
            (if (l.days < 0) " The date has passed: check it yourself before you use it." else "")

    fun batchLine(l: PantryLot, locale: java.util.Locale = java.util.Locale.getDefault()): String =
        RecipeWords.amount(l.quantity) + (if (!l.unit.isNullOrEmpty()) " ${l.unit}" else "") +
            (if (l.due != null) ". ${lotWords(l, locale)}" else "") + (if (!l.openedOn.isNullOrEmpty()) ". Opened ${dayWords(l.openedOn!!, locale)}" else "")

    const val DATE_NOTE = "A date is only a note. Nothing is taken off the stock until you say what happened to a batch. FamLogic cannot tell you a food is safe."
    const val REMIND_NOTE = "One notice a day at most. It says only that some food is due soon."
    val reminderDays = listOf(0, 1, 2, 3, 5, 7, 14)
    fun reminderWords(d: Int) = if (d == 0) "Never" else if (d == 1) "Within 1 day" else "Within $d days"
}

interface PantryBackend {
    suspend fun items(groupId: String): List<PantryItem>
    suspend fun history(groupId: String, itemId: String): List<PantryAdjustment>
    suspend fun add(groupId: String, request: AddPantryItemRequest)
    suspend fun adjust(groupId: String, itemId: String, request: AdjustPantryRequest)
    suspend fun purchase(groupId: String, line: PurchaseLine)
    suspend fun retire(groupId: String, itemId: String)
    suspend fun lots(groupId: String): List<PantryLot> = emptyList()
    suspend fun addLot(groupId: String, itemId: String, request: AddPantryLotRequest): Unit = error("no server")
    suspend fun closeLot(groupId: String, lotId: String, how: ClosePantryLotRequest.How): Unit = error("no server")
    suspend fun reminder(groupId: String): Int = 0
    suspend fun setReminder(groupId: String, days: Int): Unit = error("no server")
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
    override suspend fun lots(groupId: String) = guarded { api.listPantryLots(groupId).lots }
    override suspend fun addLot(groupId: String, itemId: String, request: AddPantryLotRequest) { guarded { api.addPantryLot(groupId, itemId, request) } }
    override suspend fun closeLot(groupId: String, lotId: String, how: ClosePantryLotRequest.How) { guarded { api.closePantryLot(groupId, lotId, ClosePantryLotRequest(how)) } }
    override suspend fun reminder(groupId: String) = guarded { api.getPantryReminder(groupId).days }
    override suspend fun setReminder(groupId: String, days: Int) { guarded { api.setPantryReminder(groupId, PantryReminder(days)) } }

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
    data class Open(val item: PantryItem, val reason: AdjustPantryRequest.Reason = AdjustPantryRequest.Reason.used, val change: String = "", val history: List<PantryAdjustment> = emptyList(), val lotQty: String = "", val lotUseBy: String = "", val lotBest: String = "", val lotOpened: String = "") : PantryForm
}

data class PantryState(
    val loaded: Boolean = false,
    val items: List<PantryItem> = emptyList(),
    val lots: List<PantryLot> = emptyList(),
    val remind: Int = 0,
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
            val items = b.items(g)
            // Batches and the reminder are extras: an older server without them still shows the stock.
            val lots = runCatching { b.lots(g) }.getOrDefault(emptyList())
            val remind = runCatching { b.reminder(g) }.getOrDefault(0)
            _state.update { it.copy(loaded = true, items = items, lots = lots, remind = remind, error = "") }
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

    fun setReminder(days: Int) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try { b.setReminder(g, days); _state.update { it.copy(remind = days, error = "") } } catch (e: ShellProblem) { problem(e, "Could not save the reminder.") }
        }
    }

    /** Says what happened to a batch; the item's stock follows from it on the server. */
    fun closeLot(lot: PantryLot, how: ClosePantryLotRequest.How) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try { b.closeLot(g, lot.id, how) } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = false) }
            val keep = _state.value.error.takeIf { failed }
            load()
            _state.update { s -> val f = s.form; if (f is PantryForm.Open) s.items.firstOrNull { it.id == f.item.id }?.let { i -> s.copy(form = f.copy(item = i)) } ?: s.copy(form = null) else s }
            if (keep != null) _state.update { it.copy(error = keep) }
        }
    }

    fun addLot() {
        val g = groupId ?: return
        val f = _state.value.form as? PantryForm.Open ?: return
        val q = RecipeWords.parseQuantity(f.lotQty)
        if (q == null || q == RecipeWords.BAD || q <= 0) { _state.update { it.copy(error = "Enter how much is in this batch, such as 1 or 0.5.") }; return }
        if (f.lotUseBy.isBlank() && f.lotBest.isBlank()) { _state.update { it.copy(error = "Give a use-by day or a best-before day.") }; return }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                b.addLot(g, f.item.id, AddPantryLotRequest(quantity = q, useBy = f.lotUseBy.ifBlank { null }, bestBefore = f.lotBest.ifBlank { null }, openedOn = f.lotOpened.ifBlank { null }))
            } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = false, form = if (!failed && it.form is PantryForm.Open) (it.form as PantryForm.Open).copy(lotQty = "", lotUseBy = "", lotBest = "", lotOpened = "") else it.form) }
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

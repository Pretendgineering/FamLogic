package org.famlogic.core.chores

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Habit
import org.famlogic.core.api.models.HabitSettings
import org.famlogic.core.api.models.RewardEntry
import org.famlogic.core.api.models.RewardItem
import org.famlogic.core.api.models.RewardRequest
import org.famlogic.core.session.ShellProblem

/** Plain words for stars, the same as the web (web/src/chores/stars.ts). */
object StarLabels {
    fun stars(n: Int) = "$n ${if (n == 1 || n == -1) "star" else "stars"}"

    fun entryTitle(e: RewardEntry): String = e.habitTitle ?: when (e.kind) {
        RewardEntry.Kind.earn -> e.reason?.takeIf { it.isNotEmpty() } ?: "Earned"
        RewardEntry.Kind.bonus -> e.reason?.takeIf { it.isNotEmpty() } ?: "Bonus"
        RewardEntry.Kind.redeem -> e.reason?.takeIf { it.isNotEmpty() } ?: "Spent on a reward"
        RewardEntry.Kind.reversal -> "Corrected: ${e.reason?.takeIf { it.isNotEmpty() } ?: "a mistake"}"
        else -> e.reason?.takeIf { it.isNotEmpty() } ?: "Changed by a grown-up"
    }

    /** Why a reward cannot be asked for yet, or empty if it can. */
    fun whyNot(i: RewardItem, balance: Int): String = if (i.retired) "No longer offered" else if (balance >= i.cost) "" else "${stars(i.cost - balance)} to go"

    fun requestStatus(r: RewardRequest): String = when (r.status) {
        RewardRequest.Status.pending -> "Waiting for a grown-up"
        RewardRequest.Status.approved -> "Approved"
        RewardRequest.Status.declined -> if (!r.note.isNullOrEmpty()) "Declined: ${r.note}" else "Declined"
        else -> "Cancelled"
    }
}

data class AddingReward(val title: String = "", val cost: String = "", val needsApproval: Boolean = true)
data class AddingHabit(val title: String = "", val deduct: Boolean = false, val points: String = "")
data class RecordingHabit(val habitId: String, val member: String, val reason: String = "")
data class Adjusting(val member: String, val amount: String = "", val reason: String = "")

data class RewardsState(
    val loading: Boolean = true,
    val book: StarBook = StarBook(0, emptyList(), emptyList(), emptyList(), RewardPowers()),
    val names: Map<String, String> = emptyMap(),
    val showAll: Boolean = false,
    val busy: String = "",
    val error: String = "",
    val adding: AddingReward? = null,
    val adjusting: Adjusting? = null,
    val declining: Pair<String, String>? = null,
    val addingHabit: AddingHabit? = null,
    val recording: RecordingHabit? = null,
) {
    val shownEntries get() = if (showAll) book.entries else book.entries.take(5)
}

/** Stars: my balance and history, the rewards on offer, requests waiting for a grown-up, and the grown-up tools. */
class RewardsModel(
    private val backend: () -> RewardsBackend?,
    private val members: () -> Map<String, String>,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(RewardsState())
    val state: StateFlow<RewardsState> = _state
    private var groupId: String? = null
    private var me: String = ""

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = RewardsState()
        this.groupId = groupId
        me = membershipId
        reload()
    }

    fun clear() { groupId = null; _state.value = RewardsState() }

    fun reload() { scope.launch { load() } }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val book = b.book(g, me)
            _state.update { it.copy(book = book, names = members(), loading = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = e.message ?: "Could not load stars.") }
        }
    }

    private fun act(key: String, block: suspend (RewardsBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                block(b, g)
            } catch (e: ShellProblem) {
                failed = true
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not do that.") }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun showAll(on: Boolean) = _state.update { it.copy(showAll = on) }
    fun ask(i: RewardItem) = act(i.id) { b, g -> b.ask(g, i.id) }
    fun approve(r: RewardRequest) = act(r.id) { b, g -> b.approve(g, r.id) }
    fun cancel(r: RewardRequest) = act(r.id) { b, g -> b.cancel(g, r.id) }
    fun remove(i: RewardItem) = act(i.id) { b, g -> b.remove(g, i.id) }

    fun startAdd() = _state.update { it.copy(adding = AddingReward()) }
    fun edit(a: AddingReward) = _state.update { it.copy(adding = a.copy(cost = a.cost.filter { c -> c.isDigit() }.trimStart('0').take(4))) }
    fun cancelAdd() = _state.update { it.copy(adding = null) }
    fun sendAdd() {
        val a = _state.value.adding ?: return
        val t = a.title.trim()
        if (t.isEmpty()) return
        _state.update { it.copy(adding = null) }
        act("add") { b, g -> b.add(g, t, a.cost.toIntOrNull()?.coerceAtLeast(1) ?: 1, a.needsApproval) }
    }

    fun startAdjust() {
        val first = members().keys.firstOrNull { it != me } ?: me
        _state.update { it.copy(adjusting = Adjusting(first)) }
    }
    fun edit(a: Adjusting) = _state.update { it.copy(adjusting = a.copy(amount = a.amount.filterIndexed { i, c -> c.isDigit() || (i == 0 && c == '-') }.take(5))) }
    fun cancelAdjust() = _state.update { it.copy(adjusting = null) }
    fun sendAdjust() {
        val a = _state.value.adjusting ?: return
        val n = a.amount.toIntOrNull() ?: return
        val why = a.reason.trim()
        if (why.isEmpty() || n == 0) return
        _state.update { it.copy(adjusting = null) }
        act("adjust") { b, g -> b.adjust(g, a.member, n, why) }
    }

    fun startDecline(id: String) = _state.update { it.copy(declining = id to "") }
    fun reason(text: String) = _state.update { s -> s.copy(declining = s.declining?.let { it.first to text.take(300) }) }
    fun cancelDecline() = _state.update { it.copy(declining = null) }
    fun sendDecline() {
        val (id, why) = _state.value.declining ?: return
        if (why.isBlank()) return
        _state.update { it.copy(declining = null) }
        act(id) { b, g -> b.decline(g, id, why.trim()) }
    }

    fun useHabits(on: Boolean) {
        val cur = _state.value.book.habitSettings
        act("habits") { b, g -> b.setHabits(g, HabitSettings(on, on && cur.deductions)) }
    }
    fun allowDeductions(on: Boolean) {
        val cur = _state.value.book.habitSettings
        act("habits") { b, g -> b.setHabits(g, HabitSettings(cur.enabled, on)) }
    }
    fun retire(h: Habit) = act(h.id) { b, g -> b.retireHabit(g, h.id) }

    fun startAddHabit() = _state.update { it.copy(addingHabit = AddingHabit()) }
    fun edit(a: AddingHabit) = _state.update { it.copy(addingHabit = a.copy(points = a.points.filter { c -> c.isDigit() }.trimStart('0').take(4))) }
    fun cancelAddHabit() = _state.update { it.copy(addingHabit = null) }
    fun sendAddHabit() {
        val a = _state.value.addingHabit ?: return
        val t = a.title.trim()
        if (t.isEmpty()) return
        _state.update { it.copy(addingHabit = null) }
        act("addhabit") { b, g -> b.addHabit(g, t, a.deduct, (a.points.toIntOrNull() ?: 1).coerceIn(1, 1000)) }
    }

    fun startRecord(h: Habit) {
        val first = members().keys.firstOrNull { it != me } ?: me
        _state.update { it.copy(recording = RecordingHabit(h.id, first)) }
    }
    fun edit(r: RecordingHabit) = _state.update { it.copy(recording = r.copy(reason = r.reason.take(200))) }
    fun cancelRecord() = _state.update { it.copy(recording = null) }
    /** Taking stars off needs a reason everyone can read; earning one does not. */
    fun sendRecord() {
        val r = _state.value.recording ?: return
        val habit = _state.value.book.habits.firstOrNull { it.id == r.habitId } ?: return
        val why = r.reason.trim()
        if (habit.kind == Habit.Kind.deduct && why.isEmpty()) return
        _state.update { it.copy(recording = null) }
        act(habit.id) { b, g -> b.recordHabit(g, habit.id, r.member, why) }
    }
}

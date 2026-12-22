package org.famlogic.core.chores

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.ChoreTrade
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.PendingChoreCredit
import org.famlogic.core.session.ShellProblem

enum class ChoreView(val label: String) { Open("To do"), Done("Done") }

/** A refusal that needs a reason: a grown-up declining stars, or saying no to a trade. */
data class Declining(val credit: Boolean, val id: String, val reason: String = "")

data class Offering(val occurrence: ChoreOccurrence, val to: String, val stars: String = "")

data class ChoresState(
    val view: ChoreView = ChoreView.Open,
    val loading: Boolean = true,
    val members: List<Member> = emptyList(),
    val occurrences: List<ChoreOccurrence> = emptyList(),
    val trades: List<ChoreTrade> = emptyList(),
    val pending: List<PendingChoreCredit> = emptyList(),
    /** The id of what is being changed right now, so only that button shows busy. */
    val busy: String = "",
    val error: String = "",
    val offering: Offering? = null,
    val declining: Declining? = null,
) {
    val names: Map<String, String> get() = members.associate { it.membershipId to it.displayName }
    val live: List<ChoreTrade> get() = trades.filter { it.status == ChoreTrade.Status.offered || it.status == ChoreTrade.Status.accepted }
}

/**
 * The Chores tab: what is to do now, what was done, what waits for a grown-up and the trades between people.
 * Everything is decided on the server; a button the person may not use simply answers with a plain reason.
 */
class ChoresModel(
    private val backend: () -> ChoresBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ChoresState())
    val state: StateFlow<ChoresState> = _state
    private var groupId: String? = null
    var me: String = ""
        private set

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = ChoresState(view = _state.value.view)
        this.groupId = groupId
        me = membershipId
        scope.launch {
            val b = backend() ?: return@launch
            runCatching { b.members(groupId) }.onSuccess { m -> _state.update { it.copy(members = m) } }
            load()
        }
    }

    fun clear() { groupId = null; _state.value = ChoresState() }

    fun reload() { scope.launch { load() } }

    fun view(v: ChoreView) {
        _state.update { it.copy(view = v, loading = true, error = "") }
        reload()
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val o = b.occurrences(g, _state.value.view == ChoreView.Done)
            val t = b.trades(g)
            val p = b.pending(g)
            _state.update { it.copy(occurrences = o, trades = t, pending = p, loading = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = e.message ?: "Could not load chores.") }
        }
    }

    private fun act(key: String, block: suspend (ChoresBackend, String) -> Unit) {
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

    fun done(o: ChoreOccurrence) = act(o.id) { b, g -> b.complete(g, o.id) }
    fun undo(o: ChoreOccurrence) = act(o.id) { b, g -> b.undo(g, o.id) }
    fun claim(o: ChoreOccurrence) = act(o.id) { b, g -> b.claim(g, o.id) }
    fun release(o: ChoreOccurrence) = act(o.id) { b, g -> b.release(g, o.id) }
    fun approve(p: PendingChoreCredit) = act(p.occurrenceId) { b, g -> b.approveCredit(g, p.occurrenceId) }
    fun answer(t: ChoreTrade, a: TradeAnswer) = act(t.id) { b, g -> b.answer(g, t.id, a) }

    val others: List<Member> get() = _state.value.members.filter { it.membershipId != me && !it.suspended }

    fun startOffer(o: ChoreOccurrence) = _state.update { it.copy(offering = Offering(o, others.firstOrNull()?.membershipId.orEmpty())) }
    fun offerTo(member: String) = _state.update { s -> s.copy(offering = s.offering?.copy(to = member)) }
    fun offerStars(text: String) = _state.update { s -> s.copy(offering = s.offering?.copy(stars = text.filter { it.isDigit() }.trimStart('0').take(4))) }
    fun cancelOffer() = _state.update { it.copy(offering = null) }
    fun sendOffer() {
        val o = _state.value.offering ?: return
        if (o.to.isEmpty()) return
        _state.update { it.copy(offering = null) }
        act(o.occurrence.id) { b, g -> b.offer(g, o.occurrence.id, o.to, o.stars.toIntOrNull() ?: 0) }
    }

    fun startDecline(credit: Boolean, id: String) = _state.update { it.copy(declining = Declining(credit, id)) }
    fun reason(text: String) = _state.update { s -> s.copy(declining = s.declining?.copy(reason = text.take(300))) }
    fun cancelDecline() = _state.update { it.copy(declining = null) }
    fun sendDecline() {
        val d = _state.value.declining ?: return
        val why = d.reason.trim()
        if (why.isEmpty()) return
        _state.update { it.copy(declining = null) }
        act(d.id) { b, g -> if (d.credit) b.declineCredit(g, d.id, why) else b.rejectTrade(g, d.id, why) }
    }
}

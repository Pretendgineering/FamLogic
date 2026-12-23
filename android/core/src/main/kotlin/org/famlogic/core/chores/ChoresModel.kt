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

/** The ways a chore can be handed out, in the words the web uses. */
object ChoreModes {
    val labels = linkedMapOf(
        org.famlogic.core.api.models.ChoreSettings.Mode.shared to "Anyone", org.famlogic.core.api.models.ChoreSettings.Mode.fixed to "One person",
        org.famlogic.core.api.models.ChoreSettings.Mode.`open` to "First to claim", org.famlogic.core.api.models.ChoreSettings.Mode.rotating to "Takes turns",
        org.famlogic.core.api.models.ChoreSettings.Mode.random to "Picked at random", org.famlogic.core.api.models.ChoreSettings.Mode.individual to "Each person",
        org.famlogic.core.api.models.ChoreSettings.Mode.collaborative to "Everyone together",
    )
    fun needsPeople(m: org.famlogic.core.api.models.ChoreSettings.Mode) = m in listOf(
        org.famlogic.core.api.models.ChoreSettings.Mode.fixed, org.famlogic.core.api.models.ChoreSettings.Mode.rotating,
        org.famlogic.core.api.models.ChoreSettings.Mode.random, org.famlogic.core.api.models.ChoreSettings.Mode.individual,
    )
    val repeats = listOf(
        "Every day" to "FREQ=DAILY", "Every weekday" to "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "Every week" to "FREQ=WEEKLY", "Every month" to "FREQ=MONTHLY",
    )
}

/** A chore being made. [start] is typed like 2026-12-23 09:00; [dueHours] and [stars] are typed numbers. */
data class NewChore(
    val title: String = "",
    val mode: org.famlogic.core.api.models.ChoreSettings.Mode = org.famlogic.core.api.models.ChoreSettings.Mode.shared,
    val who: List<String> = emptyList(),
    val repeat: String = "FREQ=DAILY",
    val start: String = "",
    val dueHours: String = "24",
    val stars: String = "",
    val approval: Boolean = false,
    val onlyKinds: Set<String> = emptySet(),
    val exceptKinds: Set<String> = emptySet(),
    val essential: Boolean = false,
) {
    val valid: Boolean get() = title.isNotBlank() && start.isNotBlank() &&
        (!ChoreModes.needsPeople(mode) || who.isNotEmpty()) && (mode != org.famlogic.core.api.models.ChoreSettings.Mode.fixed || who.size == 1)
}

/** Which kinds of day a chore follows, being changed. Only these three fields change; the rest is saved as it was. */
data class DaysEdit(
    val choreId: String, val title: String,
    val settings: org.famlogic.core.api.models.ChoreSettings? = null,
    val onlyKinds: Set<String> = emptySet(), val exceptKinds: Set<String> = emptySet(), val essential: Boolean = false,
)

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
    val newChore: NewChore? = null,
    val days: DaysEdit? = null,
    /** The group's kinds of day, as id and name; empty when it has none. */
    val dayKinds: List<Pair<String, String>> = emptyList(),
    /** Chores marked done on this device that are waiting to be sent. */
    val waiting: Set<String> = emptySet(),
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
    private val queue: ChoreQueue? = null,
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
            _state.update { it.copy(occurrences = o, trades = t, pending = p, waiting = queue?.waiting(g) ?: emptySet(), loading = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            // With no connection the Offline banner already says so, and what is on screen stays.
            val quiet = e.offline && queue != null && _state.value.occurrences.isNotEmpty()
            _state.update { it.copy(loading = false, error = if (quiet) "" else e.message ?: "Could not load chores.") }
        }
    }

    private fun act(key: String, waits: Boolean = false, block: suspend (ChoresBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            val q = queue
            try {
                if (waits && q != null && q.offline) keep(q, g, key) else block(b, g)
            } catch (e: ShellProblem) {
                if (e.offline && waits && q != null) keep(q, g, key)
                else {
                    failed = true
                    if (e.signedOut) onSignedOut()
                    _state.update { it.copy(error = e.message ?: "Could not do that.") }
                }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    private fun keep(q: ChoreQueue, g: String, occurrenceId: String) {
        q.add(g, occurrenceId)
        _state.update { it.copy(waiting = it.waiting + occurrenceId) }
    }

    /** Marking a chore done may wait on this device when there is no connection. */
    fun done(o: ChoreOccurrence) = act(o.id, waits = true) { b, g -> b.complete(g, o.id) }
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

    fun startNewChore(tomorrow: String) {
        _state.update { it.copy(newChore = NewChore(start = tomorrow)) }
        loadKinds()
    }

    private fun loadKinds() {
        val g = groupId ?: return
        scope.launch { backend()?.let { b -> val k = b.dayKinds(g); _state.update { it.copy(dayKinds = k) } } }
    }

    fun toggleOnlyKind(id: String) = _state.value.newChore?.let { c -> editNewChore(c.copy(onlyKinds = c.onlyKinds.flip(id))) }
    fun toggleExceptKind(id: String) = _state.value.newChore?.let { c -> editNewChore(c.copy(exceptKinds = c.exceptKinds.flip(id))) }

    fun openDays(o: ChoreOccurrence) {
        val g = groupId ?: return
        _state.update { it.copy(days = DaysEdit(o.choreId, o.title), error = "") }
        loadKinds()
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val s = b.choreSettings(g, o.choreId)
                _state.update { st -> st.copy(days = st.days?.takeIf { it.choreId == o.choreId }?.copy(settings = s, onlyKinds = s.onlyKinds.orEmpty().toSet(), exceptKinds = s.exceptKinds.orEmpty().toSet(), essential = s.essential ?: false)) }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(days = null, error = e.message ?: "Could not open that chore.") }
            }
        }
    }
    fun toggleDaysOnly(id: String) = _state.update { s -> s.copy(days = s.days?.let { it.copy(onlyKinds = it.onlyKinds.flip(id)) }) }
    fun toggleDaysExcept(id: String) = _state.update { s -> s.copy(days = s.days?.let { it.copy(exceptKinds = it.exceptKinds.flip(id)) }) }
    fun daysEssential(on: Boolean) = _state.update { s -> s.copy(days = s.days?.copy(essential = on)) }
    fun closeDays() = _state.update { it.copy(days = null) }
    fun saveDays() {
        val d = _state.value.days ?: return
        val settings = d.settings ?: return
        _state.update { it.copy(days = null) }
        act("days${d.choreId}") { b, g -> b.saveChoreSettings(g, d.choreId, settings.copy(onlyKinds = d.onlyKinds.toList(), exceptKinds = d.exceptKinds.toList(), essential = d.essential)) }
    }

    private fun Set<String>.flip(id: String) = if (id in this) this - id else this + id
    fun editNewChore(c: NewChore) = _state.update { it.copy(newChore = c.copy(stars = c.stars.filter { ch -> ch.isDigit() }.trimStart('0').take(4), dueHours = c.dueHours.filter { ch -> ch.isDigit() }.take(4))) }
    fun cancelNewChore() = _state.update { it.copy(newChore = null) }
    fun toggleWho(member: String) {
        val c = _state.value.newChore ?: return
        val fixed = c.mode == org.famlogic.core.api.models.ChoreSettings.Mode.fixed
        editNewChore(c.copy(who = if (member in c.who) c.who - member else if (fixed) listOf(member) else c.who + member))
    }
    fun saveNewChore(zone: String = java.time.ZoneId.systemDefault().id) {
        val c = _state.value.newChore ?: return
        if (!c.valid) return
        val wall = org.famlogic.core.calendar.WallTime.fromInput(c.start, false) ?: run {
            _state.update { it.copy(error = "Choose the start as a date and time, for example 2026-12-23 09:00.") }
            return
        }
        _state.update { it.copy(newChore = null) }
        act("new") { b, g ->
            b.makeChore(
                g,
                NewChoreSpec(
                    c.title.trim(), c.mode, if (ChoreModes.needsPeople(c.mode)) c.who else emptyList(), c.repeat, wall, zone,
                    maxOf(1, (c.dueHours.toIntOrNull() ?: 24) * 60), (c.stars.toIntOrNull() ?: 0).coerceIn(0, 1000), c.approval,
                    if (ChoreModes.needsPeople(c.mode)) c.onlyKinds.toList() else emptyList(), if (ChoreModes.needsPeople(c.mode)) c.exceptKinds.toList() else emptyList(), c.essential,
                ),
            )
        }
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

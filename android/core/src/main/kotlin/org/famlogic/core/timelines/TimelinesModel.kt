package org.famlogic.core.timelines

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.TimelinesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.SaveTimelineRequest
import org.famlogic.core.api.models.SetTimelineAssignmentRequest
import org.famlogic.core.api.models.Timeline
import org.famlogic.core.api.models.TimelineBlock
import org.famlogic.core.api.models.TimelineNow
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Plain words and time maths for Timelines (the same as web/src/timelines/words.ts). */
object TimelineWords {
    val weekdayNames = listOf("Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday")

    fun hhmm(min: Int): String {
        val m = ((min % 1440) + 1440) % 1440
        return "%02d:%02d".format(m / 60, m % 60)
    }

    /** Minutes after midnight for "07:30", or -1 when it is not a time. */
    fun minutes(text: String): Int {
        val m = Regex("^(\\d{1,2}):(\\d{2})$").matchEntire(text.trim()) ?: return -1
        val h = m.groupValues[1].toInt()
        val n = m.groupValues[2].toInt()
        return if (h > 23 || n > 59) -1 else h * 60 + n
    }

    fun daysWords(days: List<Int>): String {
        val d = days.sorted()
        return when {
            d.isEmpty() -> "No days"
            d.size == 7 -> "Every day"
            d == listOf(0, 1, 2, 3, 4) -> "Weekdays"
            d == listOf(5, 6) -> "Weekends"
            else -> d.joinToString(", ") { weekdayNames[it].take(3) }
        }
    }

    fun spanWords(start: Int, end: Int) = "${hhmm(start)} to ${hhmm(end)}" + if (end <= start) " (next morning)" else ""

    fun nowLine(n: TimelineNow): String? {
        if (n.timelineId == null) return null
        var s = if (n.current != null) "Now: ${n.current.label}." else "Nothing is planned right now."
        n.next?.let { s += " Next: ${it.label} at ${hhmm(it.start)}." }
        return s
    }
}

data class TimelinePerson(val membershipId: String, val name: String)

interface TimelinesBackend {
    suspend fun list(groupId: String): List<Timeline>
    suspend fun now(groupId: String): TimelineNow?
    suspend fun people(groupId: String): List<TimelinePerson>
    suspend fun save(groupId: String, existing: Timeline?, request: SaveTimelineRequest)
    suspend fun retire(groupId: String, timelineId: String)
    suspend fun assignments(groupId: String, timelineId: String): Map<String, List<Int>>
    suspend fun assign(groupId: String, timelineId: String, subject: String, weekdays: List<Int>)
}

object NoTimelinesBackend : TimelinesBackend {
    override suspend fun list(groupId: String): List<Timeline> = emptyList()
    override suspend fun now(groupId: String): TimelineNow? = null
    override suspend fun people(groupId: String): List<TimelinePerson> = emptyList()
    override suspend fun save(groupId: String, existing: Timeline?, request: SaveTimelineRequest) = error("no server")
    override suspend fun retire(groupId: String, timelineId: String) = error("no server")
    override suspend fun assignments(groupId: String, timelineId: String): Map<String, List<Int>> = emptyMap()
    override suspend fun assign(groupId: String, timelineId: String, subject: String, weekdays: List<Int>) = error("no server")
}

class ApiTimelinesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : TimelinesBackend {
    private val api = TimelinesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listTimelines(groupId).timelines }
    override suspend fun now(groupId: String): TimelineNow? = try { guarded { api.timelineNow(groupId) } } catch (e: ShellProblem) { if (e.signedOut) throw e else null }
    override suspend fun people(groupId: String) = guarded { groups.listMembers(groupId).members.filter { !it.suspended }.map { TimelinePerson(it.membershipId, it.displayName) } }
    override suspend fun save(groupId: String, existing: Timeline?, request: SaveTimelineRequest) {
        guarded { if (existing == null) api.createTimeline(groupId, request) else api.saveTimeline(groupId, existing.id, request) }
    }
    override suspend fun retire(groupId: String, timelineId: String) = guarded { api.retireTimeline(groupId, timelineId) }
    override suspend fun assignments(groupId: String, timelineId: String) = guarded { api.listTimelineAssignments(groupId, timelineId).assignments }
    override suspend fun assign(groupId: String, timelineId: String, subject: String, weekdays: List<Int>) = guarded { api.assignTimeline(groupId, timelineId, subject, SetTimelineAssignmentRequest(weekdays)) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class BlockRow(val label: String = "", val start: String = "07:00", val end: String = "08:00")

data class TimelineDraft(
    val existing: Timeline? = null,
    val name: String = "",
    val shared: Boolean = false,
    val applyNow: Boolean = false,
    val rows: List<BlockRow> = listOf(BlockRow()),
) {
    val valid get() = name.isNotBlank() && rows.isNotEmpty() && rows.all {
        val s = TimelineWords.minutes(it.start); val e = TimelineWords.minutes(it.end)
        it.label.isNotBlank() && s >= 0 && e >= 0 && s != e
    }
}

data class Assigning(val timeline: Timeline, val follows: Map<String, List<Int>> = emptyMap(), val who: String = "", val days: List<Int> = emptyList())

data class TimelinesState(
    val loading: Boolean = true,
    val list: List<Timeline> = emptyList(),
    val now: TimelineNow? = null,
    val people: List<TimelinePerson> = emptyList(),
    val draft: TimelineDraft? = null,
    val assigning: Assigning? = null,
    val busy: String = "",
    val error: String = "",
)

/** Timelines: the day laid out in blocks. A change to a running block waits until that block ends unless applied now. */
class TimelinesModel(
    private val backend: () -> TimelinesBackend?,
    private val scope: CoroutineScope,
    private val zone: () -> String = { java.util.TimeZone.getDefault().id },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(TimelinesState())
    val state: StateFlow<TimelinesState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = TimelinesState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = TimelinesState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            val now = b.now(g)
            val people = if (_state.value.people.isEmpty()) runCatching { b.people(g) }.getOrDefault(emptyList()) else _state.value.people
            _state.update { it.copy(loading = false, list = list, now = now, people = people, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loading = false) }
            problem(e, "Could not load timelines.")
        }
    }

    fun startNew() = _state.update { it.copy(draft = TimelineDraft()) }
    fun startEdit(t: Timeline) = _state.update {
        it.copy(draft = TimelineDraft(t, t.name, t.audience == Timeline.Audience.group, false, t.blocks.map { b -> BlockRow(b.label, TimelineWords.hhmm(b.start), TimelineWords.hhmm(b.end)) }))
    }
    fun edit(change: (TimelineDraft) -> TimelineDraft) = _state.update { s -> s.copy(draft = s.draft?.let(change)) }
    fun cancel() = _state.update { it.copy(draft = null, assigning = null) }

    private fun act(key: String, block: suspend (TimelinesBackend, String) -> Unit) {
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
        val blocks = d.rows.map { TimelineBlock(TimelineWords.minutes(it.start), TimelineWords.minutes(it.end), it.label.trim()) }
        _state.update { it.copy(draft = null) }
        act("save") { b, g -> b.save(g, d.existing, SaveTimelineRequest(d.name.trim(), d.existing?.zone ?: zone(), blocks, d.shared, if (d.applyNow) true else null)) }
    }

    fun retire(t: Timeline) = act("r" + t.id) { b, g -> b.retire(g, t.id) }

    fun startAssign(t: Timeline) {
        val g = groupId ?: return
        val first = _state.value.people.firstOrNull()?.membershipId ?: ""
        _state.update { it.copy(assigning = Assigning(t, who = first)) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val follows = b.assignments(g, t.id)
                _state.update { s -> s.assigning?.let { a -> s.copy(assigning = a.copy(follows = follows, days = follows[a.who] ?: emptyList())) } ?: s }
            } catch (e: ShellProblem) { problem(e, "Could not load who follows this.") }
        }
    }

    fun pickWho(id: String) = _state.update { s -> s.assigning?.let { s.copy(assigning = it.copy(who = id, days = it.follows[id] ?: emptyList())) } ?: s }
    fun toggleDay(day: Int) = _state.update { s ->
        s.assigning?.let { a -> s.copy(assigning = a.copy(days = if (day in a.days) a.days - day else (a.days + day).sorted())) } ?: s
    }

    fun saveAssign() {
        val a = _state.value.assigning ?: return
        if (a.who.isEmpty()) return
        _state.update { it.copy(assigning = null) }
        act("assign") { b, g -> b.assign(g, a.timeline.id, a.who, a.days) }
    }
}

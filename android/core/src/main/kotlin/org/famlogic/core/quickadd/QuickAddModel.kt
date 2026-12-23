package org.famlogic.core.quickadd

import java.io.IOException
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.TasksApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.CreateTaskRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.QuickAddPreview
import org.famlogic.core.api.models.QuickAddQuestion
import org.famlogic.core.api.models.QuickAddRequest
import org.famlogic.core.api.models.SetCalendarInvitesRequest
import org.famlogic.core.api.models.SetCalendarInvitesRequestInvitesInner
import org.famlogic.core.api.models.TaskRepeat
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** A calendar the person may add events to. */
data class WritableCalendar(val id: String, val name: String)

/** Reads one line of words into a proposal, and saves through the normal create calls. The preview writes nothing. */
interface QuickAddBackend {
    suspend fun preview(groupId: String, text: String, zone: String): QuickAddPreview = error("no server")
    suspend fun members(groupId: String): List<Member> = emptyList()
    suspend fun calendars(groupId: String): List<WritableCalendar> = emptyList()
    suspend fun createTask(groupId: String, body: CreateTaskRequest): Unit = error("no server")
    /** Creates the event and, for [people], invites them as optional. */
    suspend fun createEvent(groupId: String, body: CreateCalendarEventRequest, people: List<String>): Unit = error("no server")
}

object NoQuickAddBackend : QuickAddBackend

class ApiQuickAddBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : QuickAddBackend {
    private val calendar = CalendarApi(baseUrl, client)
    private val tasks = TasksApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun preview(groupId: String, text: String, zone: String) = guarded { calendar.previewQuickAdd(groupId, QuickAddRequest(text, zone)) }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun calendars(groupId: String) = guarded { calendar.listCalendars(groupId).calendars.filter { !it.readOnly && "add_items" in it.can }.map { WritableCalendar(it.id, it.name) } }
    override suspend fun createTask(groupId: String, body: CreateTaskRequest) { guarded { tasks.createTask(groupId, body) } }
    override suspend fun createEvent(groupId: String, body: CreateCalendarEventRequest, people: List<String>) {
        guarded {
            val ev = calendar.createCalendarEvent(groupId, body)
            if (people.isNotEmpty()) calendar.setCalendarEventInvites(groupId, ev.id, SetCalendarInvitesRequest(people.map { SetCalendarInvitesRequestInvitesInner(it, false) }))
        }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** What the person has settled in the preview. The server only proposes; same rules as web/src/quickadd/plan.ts. */
data class QuickDraft(
    val destination: String = "task",
    val title: String = "",
    val date: String = "",
    val time: String = "",
    val repeat: String = "",
    val people: List<String> = emptyList(),
) {
    companion object {
        fun of(p: QuickAddPreview) = QuickDraft(p.destination.value, p.title, p.date ?: "", p.time ?: "", p.repeat ?: "", p.people ?: emptyList())
    }
}

object QuickAddPlan {
    /** What still has to be settled before Save is allowed. Empty means ready. */
    fun missing(questions: List<QuickAddQuestion>, d: QuickDraft): List<String> {
        val out = mutableListOf<String>()
        val asked = questions.map { it.field }.toSet()
        if (d.title.isBlank()) out += "a title"
        if (d.destination == "event" && d.date.isEmpty()) out += "a day"
        if (d.destination == "event" && d.time.isEmpty()) out += "a time"
        if (QuickAddQuestion.Field.date in asked && d.date.isEmpty()) out += "a day"
        if (QuickAddQuestion.Field.time in asked && d.time.isEmpty()) out += "a time"
        if (QuickAddQuestion.Field.person in asked && d.people.isEmpty()) out += "who it is for"
        return out.distinct()
    }

    private fun local(date: String, time: String) = "${date}T$time:00"

    /** An hour after the start, in the same local form (Proposed default). */
    fun eventEnd(date: String, time: String): String =
        LocalDateTime.parse(local(date, time)).plusHours(1).toString().let { if (it.length == 16) "$it:00" else it }

    /** The instant a task is due; with no time it is due at the end of the day (Proposed). */
    fun due(date: String, time: String, zone: ZoneId): String? =
        if (date.isEmpty()) null else LocalDateTime.parse(local(date, time.ifEmpty { "23:59" })).atZone(zone).toInstant().atOffset(ZoneOffset.UTC).toString().let { if (it.length == 17) it.dropLast(1) + ":00Z" else it }

    fun taskBody(d: QuickDraft, zone: ZoneId, changeId: String): CreateTaskRequest {
        val due = due(d.date, d.time, zone)
        return CreateTaskRequest(title = d.title.trim(), changeId = changeId, due = due, assignees = d.people.ifEmpty { null }, repeat = if (d.repeat.isNotEmpty() && due != null) TaskRepeat(d.repeat) else null)
    }

    fun eventBody(d: QuickDraft, calendarId: String, zone: String, changeId: String) =
        CreateCalendarEventRequest(calendarId = calendarId, title = d.title.trim(), start = local(d.date, d.time), zone = zone, changeId = changeId, end = eventEnd(d.date, d.time), rule = d.repeat.ifEmpty { null })

    /** Repeat words for the line under the preview. */
    fun repeatWords(rule: String) = "Repeats (" + rule.lowercase().replace("freq=", "").replace(";", ", ") + ")."
}

data class QuickAddState(
    val text: String = "",
    val preview: QuickAddPreview? = null,
    val draft: QuickDraft? = null,
    val members: List<Member> = emptyList(),
    val calendars: List<WritableCalendar> = emptyList(),
    val calendarId: String = "",
    val busy: Boolean = false,
    val error: String = "",
    /** Said after a save, until the next line is typed. */
    val note: String = "",
)

class QuickAddModel(
    private val backend: () -> QuickAddBackend?,
    private val scope: CoroutineScope,
    private val zoneId: () -> ZoneId = { ZoneId.systemDefault() },
    private val onSignedOut: () -> Unit = {},
    private val onSaved: () -> Unit = {},
) {
    private val _state = MutableStateFlow(QuickAddState())
    val state: StateFlow<QuickAddState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        this.groupId = groupId
        _state.value = QuickAddState()
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val m = b.members(groupId)
                val c = b.calendars(groupId)
                _state.update { it.copy(members = m, calendars = c, calendarId = c.firstOrNull()?.id ?: "") }
            } catch (e: ShellProblem) { fail(e, "That did not work.") }
        }
    }

    fun clear() { groupId = null; _state.value = QuickAddState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, error = e.message ?: fallback) }
    }

    fun text(v: String) = _state.update { it.copy(text = v.take(300)) }
    fun missing(): List<String> { val s = _state.value; return if (s.preview != null && s.draft != null) QuickAddPlan.missing(s.preview.questions ?: emptyList(), s.draft) else emptyList() }
    fun canSave(): Boolean { val s = _state.value; val d = s.draft ?: return false; return !s.busy && missing().isEmpty() && (d.destination != "event" || s.calendarId.isNotEmpty()) }

    fun read() {
        val g = groupId ?: return
        val line = _state.value.text.trim()
        if (line.isEmpty()) return
        _state.update { it.copy(busy = true, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val p = b.preview(g, line, zoneId().id)
                _state.update { it.copy(busy = false, preview = p, draft = QuickDraft.of(p)) }
            } catch (e: ShellProblem) { fail(e, "Could not read that line.") }
        }
    }

    fun edit(f: (QuickDraft) -> QuickDraft) = _state.update { s -> s.draft?.let { s.copy(draft = f(it)) } ?: s }
    fun destination(v: String) = edit { it.copy(destination = v) }
    fun title(v: String) = edit { it.copy(title = v.take(200)) }
    fun date(v: String) = edit { it.copy(date = v.trim().takeIf { d -> runCatching { LocalDate.parse(d) }.isSuccess } ?: "") }
    fun time(v: String) = edit { it.copy(time = v.take(5)) }
    fun noRepeat() = edit { it.copy(repeat = "") }
    fun person(id: String, on: Boolean) = edit { it.copy(people = if (on) (it.people + id).distinct() else it.people - id) }
    fun calendar(id: String) = _state.update { it.copy(calendarId = id) }

    private val clock = Regex("([01]\\d|2[0-3]):[0-5]\\d")

    fun save() {
        val g = groupId ?: return
        val s = _state.value
        val d = s.draft ?: return
        if (!canSave()) return
        if (d.time.isNotEmpty() && !clock.matches(d.time)) { _state.update { it.copy(error = "Enter the time as hours and minutes, such as 15:00.") }; return }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                if (d.destination == "task") {
                    b.createTask(g, QuickAddPlan.taskBody(d, zoneId(), newChangeId()))
                    _state.value = QuickAddState(members = s.members, calendars = s.calendars, calendarId = s.calendarId, note = "Added the task \"${d.title.trim()}\".")
                } else {
                    b.createEvent(g, QuickAddPlan.eventBody(d, s.calendarId, zoneId().id, newChangeId()), d.people)
                    _state.value = QuickAddState(members = s.members, calendars = s.calendars, calendarId = s.calendarId, note = "Added the event \"${d.title.trim()}\".")
                }
                onSaved()
            } catch (e: ShellProblem) { fail(e, "Could not save that.") }
        }
    }
}

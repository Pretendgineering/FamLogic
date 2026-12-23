package org.famlogic.core.vet

import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.api.apis.ProfilesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.NextVetVisit
import org.famlogic.core.api.models.RecordVetVisitRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** Somewhere to choose from: a contact (the vet) or a calendar the person can write to. */
data class VetChoice(val id: String, val name: String)

/** A vet visit being recorded; [date] is 2026-12-22, [time] is 14:30 or empty. */
data class VetVisitForm(
    val note: String = "",
    val contact: String = "",
    val putOnCalendar: Boolean = false,
    val date: String = "",
    val time: String = "",
    val calendar: String = "",
    val remindMinutes: Int = 1440,
    val zone: String = ZoneId.systemDefault().id,
)

interface VetVisitBackend {
    suspend fun contacts(groupId: String): List<VetChoice>
    /** Calendars the person can add entries to. */
    suspend fun calendars(groupId: String): List<VetChoice>
    suspend fun record(groupId: String, profileId: String, form: VetVisitForm)
}

object NoVetVisitBackend : VetVisitBackend {
    override suspend fun contacts(groupId: String): List<VetChoice> = emptyList()
    override suspend fun calendars(groupId: String): List<VetChoice> = emptyList()
    override suspend fun record(groupId: String, profileId: String, form: VetVisitForm) = error("no server")
}

class ApiVetVisitBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : VetVisitBackend {
    private val profiles = ProfilesApi(baseUrl, client)
    private val calendar = CalendarApi(baseUrl, client)
    override suspend fun contacts(groupId: String) = guarded { profiles.listContacts(groupId).contacts.map { VetChoice(it.id, it.name) } }
    override suspend fun calendars(groupId: String) = guarded { calendar.listCalendars(groupId).calendars.filter { !it.readOnly }.map { VetChoice(it.id, it.name) } }
    override suspend fun record(groupId: String, profileId: String, form: VetVisitForm) {
        val next = if (form.putOnCalendar) NextVetVisit(form.date, form.zone, form.calendar, form.time.takeIf { it.isNotBlank() }, form.remindMinutes) else null
        guarded { profiles.recordVetVisit(groupId, profileId, RecordVetVisitRequest(newChangeId(), form.note.trim().takeIf { it.isNotEmpty() }, form.contact.takeIf { it.isNotEmpty() }, next)) }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

data class VetVisitState(
    val open: Boolean = false,
    val contacts: List<VetChoice> = emptyList(),
    val calendars: List<VetChoice> = emptyList(),
    val form: VetVisitForm = VetVisitForm(),
    val busy: Boolean = false,
    val error: String = "",
)

object VetVisitWords {
    /** The line that says exactly what will be made, as on the web. */
    fun preview(f: VetVisitForm, calendars: List<VetChoice>): String =
        if (f.putOnCalendar && f.date.isNotEmpty() && f.calendar.isNotEmpty()) {
            val name = calendars.firstOrNull { it.id == f.calendar }?.name ?: "the calendar"
            "One entry will be added to $name on ${f.date}${if (f.time.isNotEmpty()) " at ${f.time}" else ""}${if (f.remindMinutes > 0) ", with a reminder" else ""}. Nothing is added to a budget."
        } else {
            "Nothing is added to a calendar or a budget."
        }

    val reminders = listOf(0 to "No reminder", 60 to "An hour before", 1440 to "A day before", 10080 to "A week before")
}

class VetVisitModel(
    private val backend: () -> VetVisitBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(VetVisitState())
    val state: StateFlow<VetVisitState> = _state
    private var groupId: String? = null
    private var profileId: String = ""

    fun clear() { groupId = null; _state.value = VetVisitState() }

    fun start(groupId: String, profileId: String) {
        this.groupId = groupId
        this.profileId = profileId
        _state.value = VetVisitState(open = true)
        scope.launch {
            val b = backend() ?: return@launch
            val contacts = runCatching { b.contacts(groupId) }.getOrDefault(emptyList())
            val calendars = runCatching { b.calendars(groupId) }.getOrDefault(emptyList())
            _state.update { it.copy(contacts = contacts, calendars = calendars, form = it.form.copy(calendar = calendars.firstOrNull()?.id ?: "")) }
        }
    }

    fun edit(f: VetVisitForm) = _state.update { it.copy(form = f) }
    fun cancel() { _state.value = VetVisitState() }

    fun canSave(s: VetVisitState = _state.value) = !s.form.putOnCalendar || (s.form.date.isNotEmpty() && s.form.calendar.isNotEmpty())

    /** [onRecorded] runs once the server has the visit, so the card can show the new entry. */
    fun save(onRecorded: () -> Unit = {}) {
        val g = groupId ?: return
        val s = _state.value
        if (!canSave(s) || s.busy) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.record(g, profileId, s.form)
                _state.value = VetVisitState()
                onRecorded()
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(busy = false, error = e.message ?: "Could not record the visit.") }
            }
        }
    }
}

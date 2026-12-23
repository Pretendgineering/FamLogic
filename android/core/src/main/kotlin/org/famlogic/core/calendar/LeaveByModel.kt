package org.famlogic.core.calendar

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.CalendarLeaveBy
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.SetCalendarLeaveByRequest
import org.famlogic.core.session.ShellProblem

object LeaveByWords {
    /** One plain line for a setting, or empty when none is set. Same words as the web. */
    fun text(s: CalendarLeaveBy): String {
        val travel = s.travelMinutes ?: return ""
        val parts = mutableListOf("$travel min to get there")
        s.prepMinutes?.takeIf { it > 0 }?.let { parts += "$it min to get ready" }
        s.bufferMinutes?.takeIf { it > 0 }?.let { parts += "$it min to spare" }
        return parts.joinToString(", ") + "."
    }
}

data class LeaveByState(
    val loading: Boolean = true,
    val current: CalendarLeaveBy = CalendarLeaveBy(),
    val travel: String = "",
    val prep: String = "",
    val buffer: String = "",
    val trip: String = "",
    val trips: List<SavedJourney> = emptyList(),
    val busy: Boolean = false,
    val error: String = "",
    val saved: String = "",
)

/** When to leave for one event (06Q): typed minutes or a saved trip, time to get ready and time to spare. The reminder goes to whoever is driving, or to the organiser. */
class LeaveByModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    private val eventId: String,
    val canEdit: Boolean,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(LeaveByState())
    val state: StateFlow<LeaveByState> = _state

    init {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                fill(b.leaveBy(groupId, eventId))
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(loading = false) } // the event cannot be read here; the rest of the form says so
                return@launch
            }
            if (canEdit) {
                val trips = try { b.savedTrips(groupId).filter { it.minutes > 0 } } catch (_: ShellProblem) { emptyList() }
                _state.update { it.copy(trips = trips) }
            }
        }
    }

    private fun fill(s: CalendarLeaveBy) = _state.update {
        val has = s.travelMinutes != null
        it.copy(
            loading = false, current = s, trip = "",
            travel = s.travelMinutes?.toString() ?: "",
            prep = if (has) s.prepMinutes?.toString() ?: "" else "",
            buffer = if (has) s.bufferMinutes?.toString() ?: "" else "",
        )
    }

    fun travel(v: String) = _state.update { it.copy(travel = v.filter(Char::isDigit), saved = "") }
    fun prep(v: String) = _state.update { it.copy(prep = v.filter(Char::isDigit), saved = "") }
    fun buffer(v: String) = _state.update { it.copy(buffer = v.filter(Char::isDigit), saved = "") }
    fun trip(id: String) = _state.update { it.copy(trip = id, saved = "") }

    private fun read(s: LeaveByState): Pair<SetCalendarLeaveByRequest?, String> {
        fun num(v: String) = v.trim().takeIf { it.isNotEmpty() }?.toIntOrNull()
        val t = num(s.travel); val p = num(s.prep); val b = num(s.buffer)
        if (s.trip.isEmpty() && (t == null || t !in 1..720)) return null to "Give the minutes it takes to get there, 1 to 720, or choose a saved trip."
        if (s.prep.isNotBlank() && (p == null || p !in 0..240)) return null to "Getting ready is 0 to 240 minutes."
        if (s.buffer.isNotBlank() && (b == null || b !in 0..120)) return null to "Time to spare is 0 to 120 minutes."
        return SetCalendarLeaveByRequest(travelMinutes = if (s.trip.isEmpty()) t else null, savedTripId = s.trip.ifEmpty { null }, prepMinutes = p, bufferMinutes = b) to ""
    }

    fun save() {
        val (body, problem) = read(_state.value)
        if (body == null) { _state.update { it.copy(error = problem) }; return }
        run("Could not save when to leave.") { b -> fill(b.setLeaveBy(groupId, eventId, body)); _state.update { it.copy(saved = "Saved.") } }
    }

    fun clear() = run("Could not remove when to leave.") { b -> b.clearLeaveBy(groupId, eventId); fill(CalendarLeaveBy()); _state.update { it.copy(saved = "Removed.") } }

    private fun run(fallback: String, block: suspend (CalendarBackend) -> Unit) {
        _state.update { it.copy(busy = true, error = "", saved = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b)
                _state.update { it.copy(busy = false) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(busy = false, error = p.message ?: fallback) }
            }
        }
    }
}

package org.famlogic.core.calendar

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.ApplyCalendarProposalRequest
import org.famlogic.core.api.models.CalendarProposal
import org.famlogic.core.api.models.CreateCalendarProposalRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.VoteCalendarProposalRequest
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** Same sentences as web/src/calendar/proposals.ts. */
object ProposalWords {
    /** "Mon 28 Dec, 5:00 PM to 6:00 PM" from wall-clock values, or the date alone for an all-day time. */
    fun timeText(start: String, end: String?): String {
        fun parse(v: String) = if (v.length == 10) LocalDate.parse(v).atStartOfDay() else LocalDateTime.parse(v.take(19))
        val s = runCatching { parse(start) }.getOrNull() ?: return start
        val day = DateTimeFormatter.ofPattern("EEE d MMM").format(s)
        if (start.length == 10) return day
        val t = DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)
        val e = end?.takeIf { it.length > 10 }?.let { runCatching { parse(it) }.getOrNull() }
        return if (e != null) "$day, ${t.format(s)} to ${t.format(e)}" else "$day, ${t.format(s)}"
    }

    /** One plain line on how a proposal stands for the person looking. */
    fun standing(p: CalendarProposal): String {
        val parts = mutableListOf("${p.yesCount} yes, ${p.noCount} no")
        p.myVote?.let { parts += "You said ${it.value}" }
        if (p.myClash) parts += "This overlaps something on your calendar"
        return parts.joinToString(". ") + "."
    }

    /** The end of a proposal when only a start is chosen: the same length as before. Empty for an all-day event or when there is no length. */
    fun sameLength(oldStart: String, oldEnd: String, newStart: String): String {
        if (oldEnd.isEmpty() || oldStart.length == 10 || newStart.length == 10) return ""
        val a = runCatching { LocalDateTime.parse(oldStart.take(19)) }.getOrNull() ?: return ""
        val b = runCatching { LocalDateTime.parse(oldEnd.take(19)) }.getOrNull() ?: return ""
        val minutes = java.time.Duration.between(a, b).toMinutes()
        if (minutes <= 0) return ""
        val n = runCatching { LocalDateTime.parse(newStart.take(19)) }.getOrNull() ?: return ""
        return DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss").format(n.plusMinutes(minutes))
    }

    fun vote(v: org.famlogic.core.api.models.CalendarProposalVote.Vote) = v.value

    /** The proposed start for "every date": the named date at a new time of day (HH:MM). */
    fun everyDateStart(occurrence: String, time: String): String {
        if (occurrence.length < 10 || !Regex("^\\d\\d:\\d\\d$").matches(time.trim())) return ""
        return "${occurrence.take(10)}T${time.trim()}:00"
    }
}

data class ProposalsState(
    val proposals: List<CalendarProposal> = emptyList(),
    val invited: Boolean = false,
    val members: List<Member> = emptyList(),
    val when_: String = "",
    val everyDate: Boolean = false,
    val newTime: String = "",
    val busy: Boolean = false,
    val error: String = "",
    /** Set once a proposal has moved the event. */
    val applied: Boolean = false,
)

/** Another time for an event (06Q): someone who may edit it proposes a time, invitees answer, the organiser moves the event. */
class ProposalsModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    private val eventId: String,
    private val me: String,
    val canEdit: Boolean,
    private val occurrence: String?,
    val allDay: Boolean,
    private val start: String,
    private val end: String,
    private val revision: Int,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ProposalsState())
    val state: StateFlow<ProposalsState> = _state

    init {
        scope.launch {
            val b = backend() ?: return@launch
            load(b)
            val invited = try { b.invites(groupId, eventId).any { it.member == me } } catch (_: ShellProblem) { false } // people who cannot see the list are not invitees
            val members = if (canEdit) try { b.members(groupId) } catch (_: ShellProblem) { emptyList() } else emptyList()
            _state.update { it.copy(invited = invited, members = members) }
        }
    }

    fun nameOf(id: String) = _state.value.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    val visible: Boolean get() = canEdit || _state.value.proposals.isNotEmpty()
    fun mine(p: CalendarProposal) = p.proposedBy == me
    fun `when`(v: String) = _state.update { it.copy(when_ = v, error = "") }
    fun everyDate(on: Boolean) = _state.update { it.copy(everyDate = on, error = "") }
    fun newTime(v: String) = _state.update { it.copy(newTime = v.take(5), error = "") }
    /** "Change the time of every date" is offered for one date of a repeating, timed event. */
    val canChangeEvery: Boolean get() = !allDay && !occurrence.isNullOrEmpty()

    private suspend fun load(b: CalendarBackend) {
        val list = try { b.proposals(groupId, eventId) } catch (_: ShellProblem) { emptyList() }
        _state.update { it.copy(proposals = list) }
    }

    private fun run(fallback: String, block: suspend (CalendarBackend) -> Unit) {
        _state.update { it.copy(busy = true, error = "") }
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

    fun propose() {
        if (_state.value.everyDate && canChangeEvery) {
            val st = ProposalWords.everyDateStart(occurrence.orEmpty(), _state.value.newTime)
            if (st.isEmpty()) { _state.update { it.copy(error = "Choose the new time first.") }; return }
            val e = ProposalWords.sameLength(start, end, st)
            run("Could not propose that time.") { b ->
                b.propose(groupId, eventId, CreateCalendarProposalRequest(start = st, end = e.ifEmpty { null }, occurrenceKey = occurrence, allDates = true))
                _state.update { it.copy(newTime = "") }
                load(b)
            }
            return
        }
        val typed = _state.value.when_.trim()
        if (typed.isEmpty()) { _state.update { it.copy(error = "Choose the new date and time first.") }; return }
        val s = WallTime.fromInput(typed, allDay)
        if (s.isNullOrEmpty()) { _state.update { it.copy(error = "Enter the time as a date and hours and minutes, such as 2026-12-28 09:00.") }; return }
        val e = if (allDay) "" else ProposalWords.sameLength(start, end, s)
        run("Could not propose that time.") { b ->
            b.propose(groupId, eventId, CreateCalendarProposalRequest(start = s, end = e.ifEmpty { null }, occurrenceKey = occurrence?.ifEmpty { null }))
            _state.update { it.copy(when_ = "") }
            load(b)
        }
    }

    fun vote(id: String, yes: Boolean) = run("Could not save your answer.") { b ->
        b.voteProposal(groupId, id, if (yes) VoteCalendarProposalRequest.Vote.yes else VoteCalendarProposalRequest.Vote.no)
        load(b)
    }

    fun withdraw(id: String) = run("Could not withdraw that time.") { b -> b.withdrawProposal(groupId, id); load(b) }

    fun apply(id: String) = run("Could not move the event.") { b ->
        b.applyProposal(groupId, id, ApplyCalendarProposalRequest(revision, newChangeId()))
        _state.update { it.copy(applied = true) }
    }
}

package org.famlogic.core.calendar

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.CalendarInvite
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ShellProblem

/** RSVP wording and small rules, the same as the web (web/src/calendar/rsvp.ts). */
enum class Rsvp(val id: String, val label: String) {
    Attending("attending", "Attending"), Maybe("maybe", "Maybe"), NotAttending("not_attending", "Not attending"), Awaiting("awaiting", "Awaiting response");

    val wire: CalendarRsvpRequest.Response? get() = CalendarRsvpRequest.Response.entries.firstOrNull { it.value == id }.takeIf { this != Awaiting }

    companion object {
        fun of(id: String) = entries.firstOrNull { it.id == id } ?: Awaiting
        val answers = listOf(Attending, Maybe, NotAttending)
    }
}

/** "Answer by Mon 28 Dec, 9:00 AM", or empty without a deadline. Same words as web/src/calendar/rsvp.ts. */
fun answerByText(due: java.time.OffsetDateTime?, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String {
    if (due == null) return ""
    val t = due.atZoneSameInstant(zone)
    val day = java.time.format.DateTimeFormatter.ofPattern("EEE d MMM", java.util.Locale.getDefault()).format(t)
    val time = java.time.format.DateTimeFormatter.ofLocalizedTime(java.time.format.FormatStyle.SHORT).withLocale(java.util.Locale.getDefault()).format(t)
    return "Answer by $day, $time"
}

data class Answer(val response: Rsvp, val guests: Int)

object RsvpRules {
    /** The answer that applies to one date: its own, else the one for the whole event. */
    fun answerFor(inv: CalendarInvite, occurrence: String?): Answer {
        val d = occurrence?.let { inv.dates[it] }
        return if (d != null) Answer(Rsvp.of(d.response.value), d.guests) else Answer(Rsvp.of(inv.response.value), inv.guests)
    }

    /** "3 attending (5 with guests), 1 maybe, 2 awaiting" for the organiser. */
    fun summary(list: List<CalendarInvite>, occurrence: String? = null): String {
        val n = mutableMapOf(Rsvp.Attending to 0, Rsvp.Maybe to 0, Rsvp.NotAttending to 0, Rsvp.Awaiting to 0)
        var heads = 0
        for (i in list) {
            val a = answerFor(i, occurrence)
            n[a.response] = n.getValue(a.response) + 1
            if (a.response == Rsvp.Attending) heads += 1 + a.guests
        }
        return buildList {
            if (n.getValue(Rsvp.Attending) > 0) add("${n.getValue(Rsvp.Attending)} attending" + if (heads != n.getValue(Rsvp.Attending)) " ($heads with guests)" else "")
            if (n.getValue(Rsvp.Maybe) > 0) add("${n.getValue(Rsvp.Maybe)} maybe")
            if (n.getValue(Rsvp.NotAttending) > 0) add("${n.getValue(Rsvp.NotAttending)} not attending")
            if (n.getValue(Rsvp.Awaiting) > 0) add("${n.getValue(Rsvp.Awaiting)} awaiting")
        }.joinToString(", ")
    }
}

data class Picked(val on: Boolean, val required: Boolean)

data class InvitesState(
    val loading: Boolean = true,
    /** False when this person can neither see nor change invitations: the section is not shown. */
    val visible: Boolean = false,
    val members: List<Member> = emptyList(),
    val list: List<CalendarInvite> = emptyList(),
    val picked: Map<String, Picked> = emptyMap(),
    val guests: Int = 0,
    val thisDateOnly: Boolean = false,
    val busy: Boolean = false,
    val error: String = "",
    val saved: String = "",
    val dueAt: java.time.OffsetDateTime? = null,
    /** The deadline as typed ("2026-12-28 09:00", in this phone's time); empty for none. */
    val dueInput: String = "",
)

/**
 * The invitation part of the event editor: the organiser (or a calendar editor) chooses who is invited and whether
 * each is needed, and sees how they answered; an invited person answers for themselves. [occurrence] is the date
 * being looked at, for a repeating event.
 */
class InvitesModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    private val eventId: String,
    private val me: String,
    private val owner: String,
    val canEdit: Boolean,
    private val occurrence: String?,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(InvitesState())
    val state: StateFlow<InvitesState> = _state

    val candidates: List<Member> get() = _state.value.members.filter { it.membershipId != owner }
    fun inviteOf(member: String) = _state.value.list.firstOrNull { it.member == member }
    val mine: CalendarInvite? get() = inviteOf(me)
    fun current(): Rsvp = mine?.let { RsvpRules.answerFor(it, occurrence.takeIf { _ -> _state.value.thisDateOnly }).response } ?: Rsvp.Awaiting

    init {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(groupId)
                fill(b.invites(groupId, eventId), members)
                val due = b.rsvpBy(groupId, eventId)
                _state.update { it.copy(dueAt = due, dueInput = dueInput(due)) }
            } catch (p: ShellProblem) {
                // People who cannot see the list simply get no invitation section.
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(loading = false, error = if (p.message?.contains("permission", true) == true || p.message?.contains("not found", true) == true) "" else p.message.orEmpty()) }
            }
        }
    }

    private fun fill(list: List<CalendarInvite>, members: List<Member> = _state.value.members) {
        val picked = list.associate { it.member to Picked(true, it.required) }
        val mine = list.firstOrNull { it.member == me }
        _state.update {
            it.copy(
                loading = false, members = members, list = list, picked = picked, visible = canEdit || mine != null,
                guests = mine?.let { m -> RsvpRules.answerFor(m, occurrence).guests } ?: 0,
            )
        }
    }

    private fun dueInput(due: java.time.OffsetDateTime?) = due?.atZoneSameInstant(zone())?.toLocalDateTime()?.let { WallTime.format(it, false) } ?: ""
    private fun zone() = java.time.ZoneId.systemDefault()
    fun dueInput(v: String) = _state.update { it.copy(dueInput = v, saved = "") }

    fun saveDue() {
        val typed = _state.value.dueInput.trim()
        val due = if (typed.isEmpty()) null else WallTime.parse(typed, false)?.atZone(zone())?.toOffsetDateTime()
        if (typed.isNotEmpty() && due == null) { _state.update { it.copy(error = "Enter the time as a date and hours and minutes, such as 2026-12-28 09:00.") }; return }
        run("Could not save the deadline.") { b ->
            val next = b.setRsvpBy(groupId, eventId, due)
            _state.update { it.copy(dueAt = next, dueInput = dueInput(next), saved = if (next != null) "Deadline saved." else "Deadline removed.") }
        }
    }

    fun pick(member: String, on: Boolean) = _state.update { it.copy(picked = it.picked + (member to Picked(on, it.picked[member]?.required ?: false)), saved = "") }
    fun needed(member: String, on: Boolean) = _state.update { it.copy(picked = it.picked + (member to Picked(true, on)), saved = "") }
    fun guests(n: Int) = _state.update { it.copy(guests = n.coerceIn(0, 20)) }
    fun thisDateOnly(on: Boolean) = _state.update { it.copy(thisDateOnly = on) }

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

    fun save() = run("Could not save the invitations.") { b ->
        val invites = _state.value.picked.filter { it.value.on }.map { (m, v) -> m to v.required }
        fill(b.setInvites(groupId, eventId, invites))
        _state.update { it.copy(saved = "Invitations saved.") }
    }

    fun answer(r: Rsvp) = run("Could not save your answer.") { b ->
        val wire = r.wire ?: return@run
        val s = _state.value
        b.rsvp(groupId, eventId, wire, s.guests, occurrence.takeIf { s.thisDateOnly })
        fill(b.invites(groupId, eventId))
    }

    fun summary(): String = if (_state.value.list.isEmpty()) "Nobody is invited yet." else RsvpRules.summary(_state.value.list, occurrence)
    fun answerLabel(member: String): String? = inviteOf(member)?.let { RsvpRules.answerFor(it, occurrence).response.label }
}

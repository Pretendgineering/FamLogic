package org.famlogic.core.calendar

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarAudience
import org.famlogic.core.api.models.CalendarEvent
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.EditCalendarEventRequest
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

enum class ShareWith(val label: String) {
    Follow("Whoever sees the calendar"), Me("Just me"), Everyone("Everyone in the group")
}

enum class ChangeScope(val label: String, val wire: EditCalendarEventRequest.Scope) {
    Occurrence("This date only", EditCalendarEventRequest.Scope.occurrence),
    Following("This and the ones after it", EditCalendarEventRequest.Scope.following),
    Series("All of them", EditCalendarEventRequest.Scope.series),
}

/** What the event form holds. Times are typed text (see [WallTime]); for an all-day event the end is the last day. */
data class EventForm(
    val loading: Boolean = false,
    val loadError: String = "",
    val event: CalendarEvent? = null,
    val title: String = "",
    val notes: String = "",
    /** An optional short label (40 characters at most) other modules can match on. */
    val category: String = "",
    val location: String = "",
    val calendarId: String = "",
    val allDay: Boolean = false,
    val start: String = "",
    val end: String = "",
    val repeat: RepeatChoice = RepeatChoice.of(""),
    val reminders: List<Int> = emptyList(),
    /** Kinds of day (id and name) reminders can be limited to; empty when this person may not read them, and then the choices are not offered. */
    val dayKinds: List<Pair<String, String>> = emptyList(),
    /** Remind only people on these kinds of day; none ticked means every day. */
    val onlyKinds: Set<String> = emptySet(),
    /** Hold reminders back from people on these kinds of day. */
    val exceptKinds: Set<String> = emptySet(),
    /** Days this person's own reminders were held for their kind of day. Never names the kind. */
    val held: List<String> = emptyList(),
    val share: ShareWith = ShareWith.Follow,
    val scope: ChangeScope = ChangeScope.Occurrence,
    val busy: Boolean = false,
    val error: String = "",
    val warn: String = "",
    val confirmDelete: Boolean = false,
    val done: Boolean = false,
    /** Checklists the family linked to this kind of event, offered once after a new event is saved. */
    val offers: ChecklistOffers? = null,
) {
    val recurring: Boolean get() = event?.let { it.rule.isNotEmpty() || it.rDates.isNotEmpty() } ?: false
}

/** Checklists offered for a new event. Nothing is added until the person says yes. */
data class ChecklistOffers(
    val title: String,
    val templates: List<org.famlogic.core.api.models.ChecklistTemplate>,
    val added: Set<String> = emptySet(),
    val skipped: Set<String> = emptySet(),
    val busy: Boolean = false,
    val error: String = "",
) {
    val open: List<org.famlogic.core.api.models.ChecklistTemplate> get() = templates.filter { it.id !in added && it.id !in skipped }
}

object OfferWords {
    /** What an event is, as the offers ask for it: its series, its calendar and its category. */
    fun matches(e: CalendarEvent): List<org.famlogic.core.api.models.ChecklistTemplateLink> = buildList {
        val kind = org.famlogic.core.api.models.ChecklistTemplateLink.Kind.values()
        if (e.uid.isNotEmpty()) add(org.famlogic.core.api.models.ChecklistTemplateLink(kind.first { it.value == "event_series" }, e.uid))
        if (e.calendarId.isNotEmpty()) add(org.famlogic.core.api.models.ChecklistTemplateLink(kind.first { it.value == "event_calendar" }, e.calendarId))
        e.category?.trim()?.takeIf { it.isNotEmpty() }?.let { add(org.famlogic.core.api.models.ChecklistTemplateLink(kind.first { it.value == "event_category" }, it)) }
    }
    fun things(n: Int) = "$n ${if (n == 1) "thing" else "things"}"
}

/**
 * Add an event, or change one. For a repeating event the person first says how much to change: this date, this and
 * the ones after it, or all of them. Behaviour only; the screen shows [state]. Matches the web editor.
 */
class EventEditorModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    val groupId: String,
    private val calendars: List<Calendar>,
    private val occurrence: CalendarOccurrence?,
    day: LocalDate,
    private val viewer: ZoneId,
    now: () -> LocalDateTime = { LocalDateTime.now() },
    private val me: String = "",
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(EventForm())

    /** Invitations for the event being changed; null for a new event, which is invited after it is saved. */
    /** The id of the event being changed; null while adding one. Polls hang under a saved event. */
    var eventId: String? = null
        private set
    var invites: InvitesModel? = null
        private set

    /** When to leave for the event being changed; null for a new event. */
    var leaveBy: LeaveByModel? = null
        private set

    /** Other times proposed for the event being changed; null for a new event. */
    var proposals: ProposalsModel? = null
        private set

    /** Who is driving the event being changed; null for a new event. */
    var rides: RidesModel? = null
        private set
    val state: StateFlow<EventForm> = _state

    private val key = occurrence?.occurrenceKey.orEmpty()
    val writable: List<Calendar> = calendars.filter { !it.readOnly && (it.can.contains("add_items") || it.id == occurrence?.calendarId) }
    val isNew: Boolean get() = occurrence == null
    /** Whether a single date is open (a repeating event opened from one of its dates). */
    val hasDate: Boolean get() = key.isNotEmpty()
    val zone: String get() = _state.value.event?.zone ?: viewer.id

    init {
        if (occurrence == null) {
            val start = now().plusHours(1).withMinute(0).withSecond(0).withNano(0).with(day).let { WallTime.format(it, false) }
            _state.value = EventForm(
                start = start, end = WallTime.plusHour(start, false),
                calendarId = writable.singleOrNull()?.id.orEmpty(),
            )
        } else {
            _state.value = EventForm(
                loading = true, title = occurrence.title, notes = occurrence.notes, location = occurrence.location,
                calendarId = occurrence.calendarId, allDay = occurrence.allDay,
            )
            scope.launch { open(occurrence) }
        }
        scope.launch { val k = backend()?.dayKinds(groupId).orEmpty(); _state.update { it.copy(dayKinds = k) } }
    }

    private fun LocalDateTime.with(day: LocalDate) = LocalDateTime.of(day, toLocalTime())

    private suspend fun open(o: CalendarOccurrence) {
        val b = backend() ?: return
        try {
            val e = b.event(groupId, o.eventId)
            val recurring = e.rule.isNotEmpty() || e.rDates.isNotEmpty()
            val sc = if (recurring) ChangeScope.Occurrence else ChangeScope.Series
            val canEdit = e.owner == me || (calendars.firstOrNull { c -> c.id == e.calendarId }?.can?.contains("edit_items") ?: false)
            eventId = e.id
            invites = InvitesModel(backend, scope, groupId, e.id, me, e.owner, canEdit, key.ifEmpty { null }, onSignedOut)
            leaveBy = LeaveByModel(backend, scope, groupId, e.id, canEdit, onSignedOut)
            proposals = ProposalsModel(backend, scope, groupId, e.id, me, canEdit, key.ifEmpty { null }, e.allDay, e.start, e.end, e.revision, onSignedOut)
            rides = RidesModel(backend, scope, groupId, e.id, me, canEdit, key.ifEmpty { null }, onSignedOut)
            _state.update {
                it.copy(
                    loading = false, event = e, allDay = e.allDay, repeat = RepeatChoice.of(e.rule),
                    reminders = e.reminders.sorted(), onlyKinds = e.onlyKinds.orEmpty().toSet(), exceptKinds = e.exceptKinds.orEmpty().toSet(), scope = sc, calendarId = e.calendarId, category = e.category.orEmpty(),
                ).withTimes(e)
            }
            if (e.reminders.isNotEmpty()) { val held = b.heldReminders(groupId, e.id); _state.update { it.copy(held = held) } }
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, loadError = p.message ?: "Could not open that event.") }
        }
    }

    // The form shows the chosen date's own times: the occurrence's wall time for a single date, or the series'
    // first time for the whole series.
    private fun EventForm.withTimes(e: CalendarEvent): EventForm {
        val ad = e.allDay
        val wallStart = if (scope == ChangeScope.Series || key.isEmpty()) e.start else key
        val first = WallTime.parse(wallStart.take(if (ad) 10 else 16).replace('T', ' '), ad) ?: return this
        var start = first
        var last: LocalDateTime
        val dur = WallTime.parse(e.end.take(if (ad) 10 else 16).replace('T', ' '), ad)?.let { endT ->
            WallTime.parse(e.start.take(if (ad) 10 else 16).replace('T', ' '), ad)?.let { s ->
                if (ad) java.time.temporal.ChronoUnit.DAYS.between(s, endT) else java.time.temporal.ChronoUnit.MINUTES.between(s, endT)
            }
        } ?: if (ad) 1L else 0L
        last = if (ad) start.plusDays(maxOf(1L, dur) - 1) else start.plusMinutes(dur)
        val o = occurrence
        if (o != null && scope == ChangeScope.Occurrence && o.moved) {
            val z = runCatching { ZoneId.of(e.zone) }.getOrDefault(viewer)
            start = o.start.atZoneSameInstant(z).toLocalDateTime()
            last = o.end.atZoneSameInstant(z).toLocalDateTime().let { if (ad) it.minusDays(1) else it }
        }
        return copy(start = WallTime.format(start, ad), end = WallTime.format(last, ad))
    }

    fun title(v: String) = _state.update { it.copy(title = v, error = "") }
    fun notes(v: String) = _state.update { it.copy(notes = v) }
    fun category(v: String) = _state.update { it.copy(category = v.take(40)) }
    fun location(v: String) = _state.update { it.copy(location = v) }
    fun calendar(id: String) = _state.update { it.copy(calendarId = id) }
    fun start(v: String) = _state.update { it.copy(start = v, error = "", warn = "") }
    fun end(v: String) = _state.update { it.copy(end = v, error = "", warn = "") }
    fun repeat(r: RepeatChoice) = _state.update { it.copy(repeat = r, warn = "") }
    fun share(s: ShareWith) = _state.update { it.copy(share = s) }
    fun onlyKind(id: String, on: Boolean) = _state.update { it.copy(onlyKinds = if (on) it.onlyKinds + id else it.onlyKinds - id, warn = "") }
    fun exceptKind(id: String, on: Boolean) = _state.update { it.copy(exceptKinds = if (on) it.exceptKinds + id else it.exceptKinds - id, warn = "") }
    fun remind(minutes: Int, on: Boolean) = _state.update { it.copy(reminders = toggleReminder(it.reminders, minutes, on), warn = "") }
    fun scope(s: ChangeScope) = _state.update { st -> st.copy(scope = s, warn = "").let { n -> st.event?.let { n.withTimes(it) } ?: n } }

    /** Switching to all day changes what the start and end mean, so they are rewritten. */
    fun allDay(on: Boolean) = _state.update {
        if (it.event != null || it.allDay == on) it else {
            val s = WallTime.parse(it.start, it.allDay)
            it.copy(
                allDay = on,
                start = s?.let { t -> WallTime.format(t, on) } ?: it.start,
                end = if (on) (s?.let { t -> WallTime.format(t, true) } ?: it.end) else (s?.plusHours(1)?.let { t -> WallTime.format(t, false) } ?: ""),
            )
        }
    }

    private fun endOut(s: EventForm): String? {
        if (s.end.isBlank()) return ""
        if (!s.allDay) return WallTime.fromInput(s.end, false)
        return WallTime.parse(s.end, true)?.plusDays(1)?.let { WallTime.format(it, true) }
    }

    private fun fail(p: ShellProblem, fallback: String) {
        if (p.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, error = p.message ?: fallback) }
    }

    fun addOffer(t: org.famlogic.core.api.models.ChecklistTemplate) {
        val o = _state.value.offers ?: return
        _state.update { it.copy(offers = o.copy(busy = true, error = "")) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.acceptOffer(groupId, t.id, "${t.name}: ${o.title}")
                _state.update { it.copy(offers = it.offers?.let { c -> c.copy(busy = false, added = c.added + t.id) }) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(offers = it.offers?.copy(busy = false, error = p.message ?: "Could not add that checklist.")) }
            }
        }
    }
    fun skipOffer(t: org.famlogic.core.api.models.ChecklistTemplate) = _state.update { it.copy(offers = it.offers?.let { c -> c.copy(skipped = c.skipped + t.id) }) }
    fun finishOffers() = _state.update { it.copy(done = true) }

    fun save(confirmedDrop: Boolean = false) {
        val s = _state.value
        if (s.busy || s.loading) return
        if (s.title.isBlank()) return problem("Give it a title.")
        if (s.event == null && s.calendarId.isEmpty()) return problem("Choose a calendar for it.")
        if (s.start.isBlank()) return problem("Choose when it starts.")
        val start = WallTime.fromInput(s.start, s.allDay) ?: return problem("Write the start like ${example(s.allDay)}.")
        val end = endOut(s) ?: return problem("Write the end like ${example(s.allDay)}, or leave it empty.")
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val e = s.event
                val made: CalendarEvent? = if (e == null) {
                    b.create(
                        groupId,
                        CreateCalendarEventRequest(
                            calendarId = s.calendarId, title = s.title.trim(), start = start, zone = viewer.id, changeId = newChangeId(),
                            notes = s.notes, location = s.location, category = s.category.trim().ifEmpty { null }, end = end, rule = s.repeat.rule.ifEmpty { null },
                            reminders = s.reminders.ifEmpty { null }, onlyKinds = s.onlyKinds.toList().ifEmpty { null }, exceptKinds = s.exceptKinds.toList().ifEmpty { null },
                            audience = when (s.share) {
                                ShareWith.Follow -> null
                                ShareWith.Me -> CalendarAudience(CalendarAudience.Kind.`private`)
                                ShareWith.Everyone -> CalendarAudience(CalendarAudience.Kind.everyone)
                            },
                        ),
                    )
                } else {
                    val sc = if (s.recurring) s.scope else ChangeScope.Series
                    val req = EditCalendarEventRequest(
                        scope = sc.wire, baseRevision = e.revision, changeId = newChangeId(), title = s.title.trim(),
                        notes = s.notes, location = s.location, category = s.category.trim(), start = start, end = end,
                        occurrenceKey = if (sc != ChangeScope.Series) key else null,
                        reminders = if (sc != ChangeScope.Occurrence) s.reminders else null,
                        onlyKinds = if (sc != ChangeScope.Occurrence) s.onlyKinds.toList() else null,
                        exceptKinds = if (sc != ChangeScope.Occurrence) s.exceptKinds.toList() else null,
                        rule = if (sc != ChangeScope.Occurrence) s.repeat.rule else null,
                        calendarId = if (sc != ChangeScope.Occurrence) s.calendarId else null,
                    )
                    if (s.recurring && sc == ChangeScope.Series && !confirmedDrop) {
                        val dropped = b.dropped(groupId, e.id, req)
                        if (dropped.isNotEmpty()) {
                            _state.update {
                                it.copy(
                                    busy = false,
                                    warn = "${dropped.size} date${if (dropped.size == 1) "" else "s"} you changed or cancelled one by one will go back to the series. Save again to go ahead.",
                                )
                            }
                            return@launch
                        }
                    }
                    b.edit(groupId, e.id, req)
                    null
                }
                if (made != null) {
                    // Checklists the family linked to this kind of event are offered once, before closing. No offers is the same as none to offer.
                    val found = try { b.offers(groupId, OfferWords.matches(made)) } catch (_: ShellProblem) { emptyList() }
                    if (found.isNotEmpty()) {
                        _state.update { it.copy(busy = false, offers = ChecklistOffers(made.title, found)) }
                        return@launch
                    }
                }
                _state.update { it.copy(busy = false, done = true) }
            } catch (p: ShellProblem) {
                fail(p, "Could not save that.")
            }
        }
    }

    private fun problem(message: String) { _state.update { it.copy(error = message) } }
    private fun example(allDay: Boolean) = if (allDay) "2026-12-24" else "2026-12-24 18:00"

    /** Cancel one date of a repeating event. */
    fun cancelDate() {
        val e = _state.value.event ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.edit(
                    groupId, e.id,
                    EditCalendarEventRequest(scope = EditCalendarEventRequest.Scope.occurrence, baseRevision = e.revision, changeId = newChangeId(), occurrenceKey = key, cancel = true),
                )
                _state.update { it.copy(busy = false, done = true) }
            } catch (p: ShellProblem) {
                fail(p, "Could not cancel that date.")
            }
        }
    }

    /** The first press asks, the second deletes. */
    fun delete() {
        val e = _state.value.event ?: return
        if (!_state.value.confirmDelete) { _state.update { it.copy(confirmDelete = true) }; return }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.delete(groupId, e.id)
                _state.update { it.copy(busy = false, done = true) }
            } catch (p: ShellProblem) {
                fail(p, "Could not delete that.")
            }
        }
    }
}

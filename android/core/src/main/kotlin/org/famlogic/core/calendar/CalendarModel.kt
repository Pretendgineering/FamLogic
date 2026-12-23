package org.famlogic.core.calendar

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarInvitation
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.CreateCalendarRequest
import org.famlogic.core.session.ShellProblem

/** What the editor is opened on: a date, or an existing event. */
data class EventTarget(val occurrence: CalendarOccurrence?, val day: LocalDate)

const val BIRTHDAYS = "layer:birthdays"

data class CalendarState(
    val view: CalView = CalView.Month,
    val anchor: LocalDate = LocalDate.now(),
    val calendars: List<Calendar> = emptyList(),
    val hidden: List<String> = emptyList(),
    val occurrences: List<CalendarOccurrence> = emptyList(),
    val invitations: List<CalendarInvitation> = emptyList(),
    val loading: Boolean = true,
    val error: String = "",
    val editing: EventTarget? = null,
    val addingCalendar: Boolean = false,
    val sharing: Calendar? = null,
    val connecting: Boolean = false,
    val source: Calendar? = null,
    val busy: Boolean = false,
    /** Heads-ups about clashes, and routines due on the day shown. Both are advice and a view only. */
    val hints: List<org.famlogic.core.api.models.CalendarHint> = emptyList(),
    val routines: List<org.famlogic.core.api.models.RoutineScheduleEntry> = emptyList(),
    val people: List<org.famlogic.core.api.models.Member> = emptyList(),
    val showHints: Boolean = true,
    val showRoutines: Boolean = false,
) {
    val colorOf: Map<String, String> get() = calendars.associate { it.id to it.color.value } + (BIRTHDAYS to "pink")
    /** Birthdays are a derived layer, not a stored calendar: it has its own colour and on/off switch, shown once there are birthdays to show. */
    val hasBirthdays: Boolean get() = occurrences.any { it.derived == true } || BIRTHDAYS in hidden
    val visible: List<CalendarOccurrence> get() = occurrences.filter { it.calendarId !in hidden }
    val addable: Boolean get() = calendars.any { !it.readOnly && it.can.contains("add_items") }
}

/**
 * The calendar: month, week, day and agenda views over the same occurrences, with a switch for each calendar layer.
 * Hiding a layer is remembered for this member on every device and never changes who may see an event.
 */
class CalendarModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    val viewer: ZoneId = ZoneId.systemDefault(),
    val firstDay: DayOfWeek = DayOfWeek.MONDAY,
    private val today: () -> LocalDate = { LocalDate.now() },
    initialView: CalView = CalView.Month,
    private val onViewChosen: (CalView) -> Unit = {},
    initialHints: Boolean = true,
    initialRoutines: Boolean = false,
    private val onSwitches: (hints: Boolean, routines: Boolean) -> Unit = { _, _ -> },
    private val onSignedOut: () -> Unit = {},
    /** The polls under an event, when the app gives them. */
    val polls: org.famlogic.core.polls.PollsModel? = null,
) {
    private val _state = MutableStateFlow(CalendarState(view = initialView, anchor = today(), showHints = initialHints, showRoutines = initialRoutines))
    val state: StateFlow<CalendarState> = _state

    private var groupId: String? = null
    private var me: String = ""

    /** Show this group's calendar. Calling again for the same group just reloads. */
    fun open(groupId: String, membershipId: String = "") {
        me = membershipId
        if (this.groupId != groupId) _state.value = CalendarState(view = _state.value.view, anchor = today(), showHints = _state.value.showHints, showRoutines = _state.value.showRoutines)
        this.groupId = groupId
        reload()
    }

    fun clear() { polls?.clear(); groupId = null; _state.value = CalendarState(view = _state.value.view, anchor = today(), showHints = _state.value.showHints, showRoutines = _state.value.showRoutines) }

    fun reload() { scope.launch { load() } }

    private var wantedEvent: String? = null

    /** An event asked for by id (a search result): shows its day, then opens it once that day is loaded. Nothing opens when it is not there. */
    fun reveal(eventId: String, day: LocalDate?) {
        wantedEvent = eventId
        if (day != null) { _state.update { it.copy(anchor = day, view = CalView.Day) }; onViewChosen(CalView.Day); reload() } else showWantedEvent()
    }

    private fun showWantedEvent() {
        val id = wantedEvent ?: return
        val o = _state.value.occurrences.firstOrNull { it.eventId == id } ?: return
        wantedEvent = null
        _state.update { it.copy(editing = EventTarget(o, _state.value.anchor)) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        val s = _state.value
        val (first, after) = CalDates.range(s.view, s.anchor, firstDay)
        try {
            val cals = b.calendars(g)
            val hidden = b.hidden(g)
            val occ = b.occurrences(g, CalDates.midnight(first, viewer), CalDates.midnight(after, viewer))
            val inv = runCatching { b.invitations(g) }.getOrDefault(emptyList()).filter { it.response == CalendarInvitation.Response.awaiting }
            val from = CalDates.midnight(first, viewer); val to = CalDates.midnight(after, viewer)
            // Heads-ups and routines are extras: a group that does not show them simply has none.
            val hints = if (s.showHints && s.view != CalView.Month) runCatching { b.hints(g, from, to) }.getOrDefault(emptyList()) else emptyList()
            val routines = if (s.showRoutines && s.view == CalView.Day) runCatching { b.routineSchedule(g, from, to) }.getOrDefault(emptyList()) else emptyList()
            val people = if ((hints.isNotEmpty() || routines.isNotEmpty()) && _state.value.people.isEmpty()) runCatching { b.members(g) }.getOrDefault(emptyList()) else _state.value.people
            // A move made while this was loading wins: show only what matches the window now asked for.
            if (_state.value.view == s.view && _state.value.anchor == s.anchor) {
                _state.update { it.copy(calendars = cals, hidden = hidden, occurrences = occ, invitations = inv, hints = hints, routines = routines, people = people, loading = false, error = "") }
                showWantedEvent()
            }
        } catch (p: ShellProblem) {
            fail(p, "Could not load the calendar.")
            _state.update { it.copy(loading = false) }
        }
    }

    private fun fail(p: ShellProblem, fallback: String) {
        if (p.signedOut) onSignedOut()
        _state.update { it.copy(error = p.message ?: fallback) }
    }

    fun toggleHints() { _state.update { it.copy(showHints = !it.showHints) }; _state.value.let { onSwitches(it.showHints, it.showRoutines) }; reload() }
    fun toggleRoutines() { _state.update { it.copy(showRoutines = !it.showRoutines) }; _state.value.let { onSwitches(it.showHints, it.showRoutines) }; reload() }

    /** A person's name for the heads-ups and routines; "Someone" when it cannot be told. */
    fun nameOf(id: String) = _state.value.people.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    val mine: String get() = me

    fun chooseView(v: CalView) {
        _state.update { it.copy(view = v, error = "") }
        onViewChosen(v)
        reload()
    }

    fun move(dir: Int) { _state.update { it.copy(anchor = CalDates.move(it.view, it.anchor, dir)) }; reload() }
    fun goToday() { _state.update { it.copy(anchor = today()) }; reload() }
    fun openDay(day: LocalDate) { _state.update { it.copy(anchor = day, view = CalView.Day) }; onViewChosen(CalView.Day); reload() }

    /** Who a calendar is shared with; null when none is being changed. */
    var sharingModel: SharingModel? = null
        private set

    fun openSharing(c: Calendar) {
        val g = groupId ?: return
        sharingModel = SharingModel(backend, scope, g, c, { closeSharing(); reload() }, onSignedOut)
        _state.update { it.copy(sharing = c) }
    }

    var connectModel: ConnectModel? = null
        private set
    var sourceModel: SourceModel? = null
        private set

    fun openConnect() {
        val g = groupId ?: return
        connectModel = ConnectModel(backend, scope, g, _state.value.calendars, { reload() }, onSignedOut)
        _state.update { it.copy(connecting = true) }
    }

    fun closeConnect() {
        connectModel = null
        _state.update { it.copy(connecting = false) }
        reload()
    }

    fun openSource(c: Calendar) {
        val g = groupId ?: return
        sourceModel = SourceModel(backend, scope, g, c, { reload() }, onSignedOut)
        _state.update { it.copy(source = c) }
    }

    fun closeSource() {
        sourceModel = null
        _state.update { it.copy(source = null) }
    }

    fun closeSharing() {
        sharingModel = null
        _state.update { it.copy(sharing = null) }
    }

    fun toggleLayer(id: String) {
        val g = groupId ?: return
        val before = _state.value.hidden
        val next = if (id in before) before - id else before + id
        _state.update { it.copy(hidden = next) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val saved = b.setHidden(g, next)
                _state.update { it.copy(hidden = saved) }
            } catch (p: ShellProblem) {
                _state.update { it.copy(hidden = before) }
                fail(p, "Could not save that.")
            }
        }
    }

    fun answer(eventId: String, response: CalendarRsvpRequest.Response) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.answer(g, eventId, response)
                load()
            } catch (p: ShellProblem) {
                fail(p, "Could not save your answer.")
            }
        }
    }

    fun addCalendar(name: String, color: CreateCalendarRequest.Color, shared: Boolean) {
        val g = groupId ?: return
        if (name.isBlank()) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.createCalendar(g, name, color, shared)
                _state.update { it.copy(busy = false, addingCalendar = false) }
                load()
            } catch (p: ShellProblem) {
                _state.update { it.copy(busy = false) }
                fail(p, "Could not add that calendar.")
            }
        }
    }

    fun showNewCalendar(on: Boolean) = _state.update { it.copy(addingCalendar = on) }

    /** Open the editor on a new event for a day, or on an existing one. */
    fun edit(target: EventTarget?) = _state.update { it.copy(editing = target) }

    /** A new editor model for the target, wired to this calendar's group and backend. */
    fun editorFor(target: EventTarget, scope: CoroutineScope = this.scope): EventEditorModel? {
        val g = groupId ?: return null
        return EventEditorModel(backend, scope, g, _state.value.calendars, target.occurrence, target.day, viewer, me = me, onSignedOut = onSignedOut)
    }

    /** The editor finished (saved, cancelled a date or deleted): close it and show the change. */
    fun editorDone() { _state.update { it.copy(editing = null) }; reload() }
}

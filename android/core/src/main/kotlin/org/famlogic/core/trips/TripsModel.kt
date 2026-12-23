package org.famlogic.core.trips

import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.TasksApi
import org.famlogic.core.api.apis.TripsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.ChecklistTemplate
import org.famlogic.core.api.models.CreateTripBookingRequest
import org.famlogic.core.api.models.CreateTripRequest
import org.famlogic.core.api.models.CreateTripStopRequest
import org.famlogic.core.api.models.EditTripBookingRequest
import org.famlogic.core.api.models.EditTripRequest
import org.famlogic.core.api.models.EditTripStopRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.ReorderTripStopsRequest
import org.famlogic.core.api.models.ReorderTripStopsRequestStopsInner
import org.famlogic.core.api.models.StartTripPackingRequest
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.Trip
import org.famlogic.core.api.models.TripAudienceRequest
import org.famlogic.core.api.models.TripBooking
import org.famlogic.core.api.models.TripBookingReadersRequest
import org.famlogic.core.api.models.TripCalendarRequest
import org.famlogic.core.api.models.TripPacking
import org.famlogic.core.api.models.TripStop
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What Trips needs from the server. The server decides who may see a trip, a stop or a booking; a screen hiding something is never the control. */
interface TripsBackend {
    suspend fun trips(groupId: String): List<Trip>
    suspend fun members(groupId: String): List<Member>
    suspend fun templates(groupId: String): List<ChecklistTemplate>
    suspend fun calendars(groupId: String): List<Calendar>
    suspend fun create(groupId: String, f: TripForm): Trip
    suspend fun edit(groupId: String, t: Trip, f: TripForm)
    suspend fun remove(groupId: String, tripId: String)
    suspend fun setAudience(groupId: String, t: Trip, everyone: Boolean)
    suspend fun stops(groupId: String, tripId: String): List<TripStop>
    suspend fun addStop(groupId: String, tripId: String, f: StopForm)
    suspend fun editStop(groupId: String, tripId: String, s: TripStop, f: StopForm)
    suspend fun removeStop(groupId: String, tripId: String, stopId: String)
    suspend fun reorder(groupId: String, tripId: String, order: List<Itinerary.Placed>): List<TripStop>
    suspend fun bookings(groupId: String, tripId: String): List<TripBooking>
    suspend fun addBooking(groupId: String, tripId: String, f: BookingForm)
    suspend fun editBooking(groupId: String, tripId: String, b: TripBooking, f: BookingForm)
    suspend fun removeBooking(groupId: String, tripId: String, bookingId: String)
    suspend fun setReaders(groupId: String, tripId: String, readers: List<String>)
    suspend fun packing(groupId: String, tripId: String): List<TripPacking>
    suspend fun startPacking(groupId: String, tripId: String, templateId: String, forIds: List<String>)
    suspend fun addToCalendar(groupId: String, tripId: String, calendarId: String, zone: String)
    suspend fun removeFromCalendar(groupId: String, tripId: String)
}

object NoTripsBackend : TripsBackend {
    override suspend fun trips(groupId: String): List<Trip> = emptyList()
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun templates(groupId: String): List<ChecklistTemplate> = emptyList()
    override suspend fun calendars(groupId: String): List<Calendar> = emptyList()
    override suspend fun create(groupId: String, f: TripForm): Trip = error("no server")
    override suspend fun edit(groupId: String, t: Trip, f: TripForm) = error("no server")
    override suspend fun remove(groupId: String, tripId: String) = error("no server")
    override suspend fun setAudience(groupId: String, t: Trip, everyone: Boolean) = error("no server")
    override suspend fun stops(groupId: String, tripId: String): List<TripStop> = emptyList()
    override suspend fun addStop(groupId: String, tripId: String, f: StopForm) = error("no server")
    override suspend fun editStop(groupId: String, tripId: String, s: TripStop, f: StopForm) = error("no server")
    override suspend fun removeStop(groupId: String, tripId: String, stopId: String) = error("no server")
    override suspend fun reorder(groupId: String, tripId: String, order: List<Itinerary.Placed>): List<TripStop> = error("no server")
    override suspend fun bookings(groupId: String, tripId: String): List<TripBooking> = emptyList()
    override suspend fun addBooking(groupId: String, tripId: String, f: BookingForm) = error("no server")
    override suspend fun editBooking(groupId: String, tripId: String, b: TripBooking, f: BookingForm) = error("no server")
    override suspend fun removeBooking(groupId: String, tripId: String, bookingId: String) = error("no server")
    override suspend fun setReaders(groupId: String, tripId: String, readers: List<String>) = error("no server")
    override suspend fun packing(groupId: String, tripId: String): List<TripPacking> = emptyList()
    override suspend fun startPacking(groupId: String, tripId: String, templateId: String, forIds: List<String>) = error("no server")
    override suspend fun addToCalendar(groupId: String, tripId: String, calendarId: String, zone: String) = error("no server")
    override suspend fun removeFromCalendar(groupId: String, tripId: String) = error("no server")
}

class ApiTripsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : TripsBackend {
    private val api = TripsApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    private val tasks = TasksApi(baseUrl, client)
    private val calendar = CalendarApi(baseUrl, client)

    override suspend fun trips(groupId: String) = guarded { api.listTrips(groupId).trips }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    /** Templates and calendars are optional extras: a failure just leaves their choices out. */
    override suspend fun templates(groupId: String) = runCatching { tasks.listChecklistTemplates(groupId).templates }.getOrDefault(emptyList())
    override suspend fun calendars(groupId: String) = runCatching { calendar.listCalendars(groupId).calendars }.getOrDefault(emptyList())
    override suspend fun create(groupId: String, f: TripForm) = guarded {
        api.createTrip(groupId, CreateTripRequest(name = f.name.trim(), changeId = newChangeId(), destination = f.destination, start = f.start, end = f.end, notes = f.notes, travelers = f.travelers.toList(), guests = TripWords.guests(f.guests)))
    }
    override suspend fun edit(groupId: String, t: Trip, f: TripForm) {
        guarded { api.editTrip(groupId, t.id, EditTripRequest(baseRevision = t.revision, changeId = newChangeId(), name = f.name.trim(), destination = f.destination, start = f.start, end = f.end, notes = f.notes, travelers = f.travelers.toList(), guests = TripWords.guests(f.guests))) }
    }
    override suspend fun remove(groupId: String, tripId: String) { guarded { api.removeTrip(groupId, tripId) } }
    override suspend fun setAudience(groupId: String, t: Trip, everyone: Boolean) {
        val audience = if (everyone) TaskAudience(TaskAudience.Kind.everyone) else TaskAudience(TaskAudience.Kind.selected, (listOf(t.owner) + t.travelers.filter { it != t.owner }))
        guarded { api.setTripAudience(groupId, t.id, TripAudienceRequest(audience)) }
    }
    override suspend fun stops(groupId: String, tripId: String) = guarded { api.listTripStops(groupId, tripId).stops }
    override suspend fun addStop(groupId: String, tripId: String, f: StopForm) {
        guarded { api.addTripStop(groupId, tripId, CreateTripStopRequest(kind = CreateTripStopRequest.Kind.valueOf(f.kind.name), title = f.title.trim(), changeId = newChangeId(), day = f.day, place = f.place, start = if (f.day.isEmpty()) "" else f.start, end = if (f.day.isEmpty()) "" else f.end, notes = f.notes)) }
    }
    override suspend fun editStop(groupId: String, tripId: String, s: TripStop, f: StopForm) {
        guarded { api.editTripStop(groupId, tripId, s.id, EditTripStopRequest(baseRevision = s.revision, changeId = newChangeId(), kind = EditTripStopRequest.Kind.valueOf(f.kind.name), title = f.title.trim(), day = f.day, place = f.place, start = if (f.day.isEmpty()) "" else f.start, end = if (f.day.isEmpty()) "" else f.end, notes = f.notes)) }
    }
    override suspend fun removeStop(groupId: String, tripId: String, stopId: String) { guarded { api.removeTripStop(groupId, tripId, stopId) } }
    override suspend fun reorder(groupId: String, tripId: String, order: List<Itinerary.Placed>) =
        guarded { api.reorderTripStops(groupId, tripId, ReorderTripStopsRequest(order.map { ReorderTripStopsRequestStopsInner(it.id, it.day) })).stops }
    override suspend fun bookings(groupId: String, tripId: String) = guarded { api.listTripBookings(groupId, tripId).bookings }
    override suspend fun addBooking(groupId: String, tripId: String, f: BookingForm) {
        guarded { api.addTripBooking(groupId, tripId, CreateTripBookingRequest(kind = CreateTripBookingRequest.Kind.valueOf(f.kind.name), title = f.title.trim(), changeId = newChangeId(), stop = f.stop, provider = f.provider, reference = f.reference, notes = f.notes)) }
    }
    override suspend fun editBooking(groupId: String, tripId: String, b: TripBooking, f: BookingForm) {
        guarded { api.editTripBooking(groupId, tripId, b.id, EditTripBookingRequest(baseRevision = b.revision, changeId = newChangeId(), kind = EditTripBookingRequest.Kind.valueOf(f.kind.name), title = f.title.trim(), stop = f.stop, provider = f.provider, reference = f.reference, notes = f.notes)) }
    }
    override suspend fun removeBooking(groupId: String, tripId: String, bookingId: String) { guarded { api.removeTripBooking(groupId, tripId, bookingId) } }
    override suspend fun setReaders(groupId: String, tripId: String, readers: List<String>) { guarded { api.setTripBookingReaders(groupId, tripId, TripBookingReadersRequest(readers)) } }
    override suspend fun packing(groupId: String, tripId: String) = guarded { api.listTripPacking(groupId, tripId).lists }
    override suspend fun startPacking(groupId: String, tripId: String, templateId: String, forIds: List<String>) {
        guarded { api.startTripPacking(groupId, tripId, StartTripPackingRequest(templateId = templateId, changeId = newChangeId(), `for` = forIds)) }
    }
    override suspend fun addToCalendar(groupId: String, tripId: String, calendarId: String, zone: String) { guarded { api.addTripToCalendar(groupId, tripId, TripCalendarRequest(calendarId, zone)) } }
    override suspend fun removeFromCalendar(groupId: String, tripId: String) { guarded { api.removeTripFromCalendar(groupId, tripId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The kinds of stop, as the web words them. */
enum class StopKind(val label: String) { transport("Getting there"), lodging("Place to stay"), activity("Activity"), meal("Meal"), note("Note") }
enum class BookingKind(val label: String) { transport("Getting there"), lodging("Place to stay"), activity("Activity"), other("Other") }

data class TripForm(val name: String = "", val destination: String = "", val start: String = "", val end: String = "", val notes: String = "", val guests: String = "", val travelers: Set<String> = emptySet())
data class StopForm(val kind: StopKind = StopKind.activity, val title: String = "", val day: String = "", val place: String = "", val start: String = "", val end: String = "", val notes: String = "")
data class BookingForm(val kind: BookingKind = BookingKind.lodging, val title: String = "", val provider: String = "", val reference: String = "", val stop: String = "", val notes: String = "")

/** [existing] is null for a new one. */
class TripEditing(val existing: Trip?, val form: TripForm)
class StopEditing(val existing: TripStop?, val form: StopForm)
class BookingEditing(val existing: TripBooking?, val form: BookingForm)

data class TripsState(
    val loaded: Boolean = false,
    val trips: List<Trip> = emptyList(),
    val members: List<Member> = emptyList(),
    val templates: List<ChecklistTemplate> = emptyList(),
    val calendars: List<Calendar> = emptyList(),
    val open: Trip? = null,
    val stops: List<TripStop> = emptyList(),
    val bookings: List<TripBooking> = emptyList(),
    val packing: List<TripPacking> = emptyList(),
    val editing: TripEditing? = null,
    val stopEditing: StopEditing? = null,
    val bookingEditing: BookingEditing? = null,
    val confirmShare: Boolean = false,
    val confirmRemove: Boolean = false,
    val packTemplate: String = "",
    val packFor: Set<String> = emptySet(),
    val calChoice: String = "",
    val busy: Boolean = false,
    val error: String = "",
)

/** The same words as the web's Trips (web/src/trips/Trips.svelte). */
object TripWords {
    const val EMPTY = "No trips yet. Plan one and add the stops along the way."
    /** For a person whose rules do not let them plan one. */
    const val EMPTY_PLAIN = "No trips yet."
    const val NO_DAY = "Not planned for a day yet"
    const val SHARE_ABOUT = "Everyone in this group will be able to see this trip and every stop on it. You can limit it to the travelers again later."
    const val REMOVE_ABOUT = "The trip and all its stops go to the recycle bin."
    const val TRAVELERS_ABOUT = "Only you and the people you tick can see a new trip."
    const val CALENDAR_ABOUT = "The entry shows only the name and the dates, never the places or bookings."
    const val CALENDAR_ON = "On the calendar as one entry from the first day to the last. It shows only the name and the dates."
    const val NO_PACKING = "No packing lists yet."
    const val NO_TEMPLATES = "Save a packing template under Tasks to start lists from it."
    fun guests(text: String) = text.split(',').map { it.trim() }.filter { it.isNotEmpty() }
    fun day(d: String, locale: Locale = Locale.getDefault()): String =
        if (d.isEmpty()) NO_DAY else runCatching { LocalDate.parse(d).format(DateTimeFormatter.ofPattern("EEE d MMM", locale)) }.getOrDefault(d)
    fun span(t: Trip, locale: Locale = Locale.getDefault()) = if (t.start.isNotEmpty()) "${day(t.start, locale)} to ${day(t.end, locale)}" else "No dates yet"
    fun times(s: TripStop) = if (s.start.isEmpty()) "" else if (s.end.isNotEmpty()) "${s.start} to ${s.end}" else s.start
    fun stopLine(s: TripStop) = listOf(s.kind.name.let { StopKind.valueOf(it).label }, s.title, times(s), s.place).filter { it.isNotEmpty() }.joinToString(" \u00B7 ")
    fun bookingBlurb(mine: Boolean, owner: String) = "Confirmation numbers are sealed. Only ${if (mine) "you" else owner}, the person who added each one and the people picked below can see them, even when the trip is shared with everyone."
}

class TripsModel(
    private val backend: () -> TripsBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val zone: () -> String = { java.time.ZoneId.systemDefault().id },
) {
    private val _state = MutableStateFlow(TripsState())
    val state: StateFlow<TripsState> = _state
    var groupId: String? = null
        private set
    private var me = ""

    fun named(id: String) = _state.value.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    fun mine(t: Trip) = t.owner == me
    /** Who is on a trip: its maker first, then the other travelers. */
    fun people(t: Trip) = listOf(t.owner) + t.travelers.filter { it != t.owner }
    fun who(t: Trip): String =
        (if (t.audience.kind == TaskAudience.Kind.everyone) "Everyone in the group can see this trip" else "Only ${people(t).joinToString(", ") { named(it) }} can see this trip") +
            (if (t.guests.isNotEmpty()) ". Also going: ${t.guests.joinToString(", ")}" else "")

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = TripsState()
        this.groupId = groupId
        me = membershipId
        scope.launch {
            val b = backend() ?: return@launch
            val members = runCatching { b.members(groupId) }.getOrDefault(emptyList())
            val templates = b.templates(groupId)
            val calendars = b.calendars(groupId)
            _state.update { it.copy(members = members, templates = templates, calendars = calendars) }
        }
        reload()
    }

    fun clear() { groupId = null; me = ""; _state.value = TripsState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, loaded = true, error = e.message ?: fallback) }
    }

    /** Reloads the list, and the open trip with its stops, bookings and packing lists. */
    fun reload() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.trips(g)
                val cur = _state.value.open?.let { o -> list.firstOrNull { it.id == o.id } }
                if (cur != null) {
                    val stops = b.stops(g, cur.id); val bookings = b.bookings(g, cur.id); val packing = b.packing(g, cur.id)
                    _state.update { it.copy(loaded = true, trips = list, open = cur, stops = stops, bookings = bookings, packing = packing, busy = false, error = "") }
                } else {
                    _state.update { it.copy(loaded = true, trips = list, open = null, busy = false, error = "") }
                }
            } catch (e: ShellProblem) {
                fail(e, "Could not load trips.")
            }
        }
    }

    fun show(t: Trip) {
        val g = groupId ?: return
        _state.update { it.copy(open = t, stops = emptyList(), bookings = emptyList(), packing = emptyList(), error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val stops = b.stops(g, t.id); val bookings = b.bookings(g, t.id); val packing = b.packing(g, t.id)
                _state.update { if (it.open?.id == t.id) it.copy(stops = stops, bookings = bookings, packing = packing) else it }
            } catch (e: ShellProblem) {
                fail(e, "Could not load this itinerary.")
            }
        }
    }

    fun back() = _state.update { it.copy(open = null, stops = emptyList(), bookings = emptyList(), packing = emptyList()) }

    private fun act(fail: String, after: (suspend (TripsBackend, String) -> Unit)? = null, call: suspend (TripsBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                call(b, g)
                after?.invoke(b, g)
                reload()
            } catch (e: ShellProblem) {
                fail(e, fail)
            }
        }
    }

    // New and changed trips
    fun startTrip(t: Trip?) = _state.update { it.copy(editing = TripEditing(t, if (t == null) TripForm() else TripForm(t.name, t.destination, t.start, t.end, t.notes, t.guests.joinToString(", "), t.travelers.toSet()))) }
    fun editTrip(f: TripForm) = _state.update { s -> s.copy(editing = s.editing?.let { TripEditing(it.existing, f) }) }
    fun toggleTraveler(id: String, on: Boolean) = _state.value.editing?.let { editTrip(it.form.copy(travelers = if (on) it.form.travelers + id else it.form.travelers - id)) }
    fun cancelTrip() = _state.update { it.copy(editing = null) }
    fun canSaveTrip(f: TripForm?) = f != null && f.name.isNotBlank()

    fun saveTrip() {
        val e = _state.value.editing ?: return
        if (!canSaveTrip(e.form)) return
        _state.update { it.copy(editing = null) }
        val ex = e.existing
        if (ex == null) {
            val g = groupId ?: return
            _state.update { it.copy(busy = true, error = "") }
            scope.launch {
                val b = backend() ?: return@launch
                try {
                    val t = b.create(g, e.form)
                    _state.update { it.copy(open = t, stops = emptyList(), bookings = emptyList(), packing = emptyList()) }
                    reload()
                } catch (p: ShellProblem) {
                    fail(p, "Could not save this trip.")
                }
            }
        } else act("Could not save this trip.") { b, g -> b.edit(g, ex, e.form) }
    }

    fun askShare() = _state.update { it.copy(confirmShare = true) }
    fun askRemove() = _state.update { it.copy(confirmRemove = true) }
    fun cancelConfirm() = _state.update { it.copy(confirmShare = false, confirmRemove = false) }

    fun share(everyone: Boolean) {
        val t = _state.value.open ?: return
        _state.update { it.copy(confirmShare = false) }
        act("Could not change who can see this trip.") { b, g -> b.setAudience(g, t, everyone) }
    }

    fun removeTrip() {
        val t = _state.value.open ?: return
        _state.update { it.copy(confirmRemove = false, open = null) }
        act("Could not remove this trip.") { b, g -> b.remove(g, t.id) }
    }

    // Stops
    fun startStop(s: TripStop?, day: String = "") = _state.update {
        it.copy(stopEditing = StopEditing(s, if (s == null) StopForm(day = day) else StopForm(StopKind.valueOf(s.kind.name), s.title, s.day, s.place, s.start, s.end, s.notes)))
    }
    fun editStop(f: StopForm) = _state.update { s -> s.copy(stopEditing = s.stopEditing?.let { StopEditing(it.existing, f) }) }
    fun cancelStop() = _state.update { it.copy(stopEditing = null) }
    fun canSaveStop(f: StopForm?) = f != null && f.title.isNotBlank()

    fun saveStop() {
        val e = _state.value.stopEditing ?: return
        val t = _state.value.open ?: return
        if (!canSaveStop(e.form)) return
        _state.update { it.copy(stopEditing = null) }
        val ex = e.existing
        act("Could not save this stop.") { b, g -> if (ex != null) b.editStop(g, t.id, ex, e.form) else b.addStop(g, t.id, e.form) }
    }

    fun removeStop(s: TripStop) {
        val t = _state.value.open ?: return
        _state.update { it.copy(stopEditing = null) }
        act("Could not remove this stop.") { b, g -> b.removeStop(g, t.id, s.id) }
    }

    private fun place(order: List<Itinerary.Placed>) {
        val t = _state.value.open ?: return
        act("Could not move this stop.") { b, g -> val stops = b.reorder(g, t.id, order); _state.update { it.copy(stops = stops) } }
    }

    /** Drop [id] on a day (before [before] when given). */
    fun moveTo(id: String, day: String, before: String = "") = place(Itinerary.moveStop(_state.value.stops, id, day, before))
    /** One place earlier or later, for a keyboard or a screen reader. */
    fun nudge(id: String, up: Boolean) { Itinerary.nudgeStop(_state.value.stops, id, up)?.let(::place) }

    // Bookings
    fun startBooking(b: TripBooking?) = _state.update {
        it.copy(bookingEditing = BookingEditing(b, if (b == null) BookingForm() else BookingForm(BookingKind.valueOf(b.kind.name), b.title, b.provider, b.reference, b.stop, b.notes)))
    }
    fun editBooking(f: BookingForm) = _state.update { s -> s.copy(bookingEditing = s.bookingEditing?.let { BookingEditing(it.existing, f) }) }
    fun cancelBooking() = _state.update { it.copy(bookingEditing = null) }
    fun canSaveBooking(f: BookingForm?) = f != null && f.title.isNotBlank()

    fun saveBooking() {
        val e = _state.value.bookingEditing ?: return
        val t = _state.value.open ?: return
        if (!canSaveBooking(e.form)) return
        _state.update { it.copy(bookingEditing = null) }
        val ex = e.existing
        act("Could not save this booking.") { b, g -> if (ex != null) b.editBooking(g, t.id, ex, e.form) else b.addBooking(g, t.id, e.form) }
    }

    fun removeBooking(x: TripBooking) {
        val t = _state.value.open ?: return
        _state.update { it.copy(bookingEditing = null) }
        act("Could not remove this booking.") { b, g -> b.removeBooking(g, t.id, x.id) }
    }

    fun toggleReader(id: String) {
        val t = _state.value.open ?: return
        val now = t.bookingReaders.orEmpty()
        val next = if (id in now) now - id else now + id
        act("Could not change who can read the bookings.") { b, g -> b.setReaders(g, t.id, next) }
    }

    // Packing lists are ordinary checklists in Tasks, copied from a template; the trip only links them.
    fun pickTemplate(id: String) = _state.update { it.copy(packTemplate = id) }
    fun togglePackFor(id: String, on: Boolean) = _state.update { it.copy(packFor = if (on) it.packFor + id else it.packFor - id) }

    fun startPacking() {
        val s = _state.value
        val t = s.open ?: return
        if (s.packTemplate.isEmpty()) return
        val template = s.packTemplate; val forIds = s.packFor.toList()
        _state.update { it.copy(packTemplate = "", packFor = emptySet()) }
        act("Could not make this packing list.") { b, g -> b.startPacking(g, t.id, template, forIds) }
    }

    // The calendar shows the trip's name and dates only, never the places or bookings.
    fun pickCalendar(id: String) = _state.update { it.copy(calChoice = id) }

    fun putOnCalendar() {
        val s = _state.value
        val t = s.open ?: return
        if (s.calChoice.isEmpty()) return
        act("Could not put this trip on the calendar.") { b, g -> b.addToCalendar(g, t.id, s.calChoice, zone()) }
    }

    fun takeOffCalendar() {
        val t = _state.value.open ?: return
        act("Could not take this trip off the calendar.") { b, g -> b.removeFromCalendar(g, t.id) }
    }
}

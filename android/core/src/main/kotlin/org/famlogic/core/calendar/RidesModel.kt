package org.famlogic.core.calendar

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.CalendarRide
import org.famlogic.core.api.models.CalendarRideLogEntry
import org.famlogic.core.api.models.CalendarRideRequest
import org.famlogic.core.api.models.CalendarRides
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ShellProblem

/** The same words and rules as web/src/calendar/rides.ts. The server still checks every action. */
object RideWords {
    val legs = listOf(CalendarRideRequest.Leg.dropoff to "Drop-off", CalendarRideRequest.Leg.pickup to "Pickup")

    /** The ride that applies to a date: that date's own ride when there is one, otherwise the one for every date. */
    fun rideFor(rides: List<CalendarRide>, leg: CalendarRideRequest.Leg, occurrence: String?): CalendarRide? =
        (occurrence?.takeIf { it.isNotEmpty() }?.let { o -> rides.firstOrNull { it.leg.value == leg.value && it.occurrence == o } })
            ?: rides.firstOrNull { it.leg.value == leg.value && it.occurrence.isEmpty() }

    fun text(r: CalendarRide?, nameOf: (String) -> String, me: String): String {
        fun who(id: String) = if (id == me) "You" else nameOf(id)
        val driver = r?.driver.orEmpty()
        val asked = r?.asked.orEmpty()
        return when {
            driver.isEmpty() && asked.isEmpty() -> "Nobody is driving yet"
            driver.isNotEmpty() && asked.isNotEmpty() -> "${who(driver)} ${if (driver == me) "are" else "is"} driving; ${nameOf(asked)} has been asked to take over"
            asked.isNotEmpty() -> if (asked == me) "You have been asked to drive" else "${nameOf(asked)} has been asked to drive"
            else -> "${who(driver)} ${if (driver == me) "are" else "is"} driving"
        }
    }

    data class Prompts(val offer: Boolean, val ask: Boolean, val swap: Boolean, val answer: Boolean, val stepDown: Boolean)

    fun prompts(r: CalendarRide?, me: String, canEdit: Boolean): Prompts {
        val driver = r?.driver.orEmpty()
        val asked = r?.asked.orEmpty()
        return Prompts(offer = driver.isEmpty() && asked.isEmpty(), ask = canEdit && asked.isEmpty(), swap = driver == me && asked.isEmpty(), answer = asked == me, stepDown = driver == me)
    }

    private val kindWords = mapOf("offer" to "offered to drive", "ask" to "asked", "accept" to "accepted", "decline" to "declined", "swap" to "asked to hand over to", "step_down" to "stepped down")

    fun logLine(e: CalendarRideLogEntry, nameOf: (String) -> String): String {
        val leg = legs.firstOrNull { it.first.value == e.leg.value }?.second?.lowercase() ?: e.leg.value
        val kind = e.kind.value
        return "${nameOf(e.actor)} ${kindWords[kind] ?: kind}${if (kind == "ask" || kind == "swap") " " + nameOf(e.to) else ""} ($leg)"
    }

    const val PRIVACY = "Seeing who is driving does not show anyone where they are."
}

data class RidesState(
    val loading: Boolean = true,
    val visible: Boolean = false,
    val members: List<Member> = emptyList(),
    val data: CalendarRides = CalendarRides(emptyList(), emptyList()),
    val thisDateOnly: Boolean = false,
    /** The person chosen to ask or hand over to, per leg. */
    val chosen: Map<CalendarRideRequest.Leg, String> = emptyMap(),
    val busy: Boolean = false,
    val error: String = "",
)

/** Who is driving an event: a drop-off and a pickup, each with a driver, a request waiting on someone, and a record. */
class RidesModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    private val eventId: String,
    val me: String,
    val canEdit: Boolean,
    private val occurrence: String?,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(RidesState())
    val state: StateFlow<RidesState> = _state

    init {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(groupId)
                val data = b.rides(groupId, eventId)
                _state.update { it.copy(loading = false, visible = true, members = members, data = data) }
            } catch (p: ShellProblem) {
                // People who may not see the event's rides simply get no section.
                if (p.signedOut) onSignedOut()
                val quiet = p.message?.contains("permission", true) == true || p.message?.contains("not found", true) == true
                _state.update { it.copy(loading = false, error = if (quiet) "" else p.message ?: "Could not load who is driving.", visible = !quiet) }
            }
        }
    }

    fun nameOf(id: String) = _state.value.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    val others: List<Member> get() = _state.value.members.filter { it.membershipId != me }
    private val date: String? get() = occurrence?.takeIf { _state.value.thisDateOnly }

    fun thisDateOnly(on: Boolean) = _state.update { it.copy(thisDateOnly = on) }
    fun choose(leg: CalendarRideRequest.Leg, member: String) = _state.update { it.copy(chosen = it.chosen + (leg to member), error = "") }
    fun ride(leg: CalendarRideRequest.Leg) = RideWords.rideFor(_state.value.data.rides, leg, date ?: occurrence)
    fun prompts(leg: CalendarRideRequest.Leg) = RideWords.prompts(ride(leg), me, canEdit)

    fun act(leg: CalendarRideRequest.Leg, action: CalendarRideRequest.Action) {
        val needsPerson = action == CalendarRideRequest.Action.ask || action == CalendarRideRequest.Action.swap
        val member = if (needsPerson) _state.value.chosen[leg] else null
        if (needsPerson && member.isNullOrEmpty()) { _state.update { it.copy(error = "Choose who first.") }; return }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.changeRide(groupId, eventId, CalendarRideRequest(leg, action, date, member))
                val data = b.rides(groupId, eventId)
                _state.update { it.copy(busy = false, data = data) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(busy = false, error = p.message ?: "Could not save that.") }
            }
        }
    }
}

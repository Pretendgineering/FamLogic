package org.famlogic.core.carmode

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Journey
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.StartJourneyRequest
import org.famlogic.core.map.JourneyWords
import org.famlogic.core.map.JourneysBackend
import org.famlogic.core.session.ShellProblem

/** A saved trip as the car screen shows it. [told] is who would be told if the person chooses to tell them, or empty. */
data class CarTrip(val id: String, val name: String, val destination: String, val told: String)

/** A trip under way. [told] says who was told, in the words Journeys uses. */
data class CarJourney(val id: String, val destination: String, val told: String)

data class CarTripState(
    val loaded: Boolean = false,
    val saved: List<CarTrip> = emptyList(),
    val going: List<CarJourney> = emptyList(),
    val busy: Boolean = false,
    val note: String = "",
    val error: String = "",
)

/**
 * Departure and ETA sharing from the car screen (spec "Car mode"; the same Journeys as the phone). A trip tells the
 * people it names that the driver has left and when they will arrive, and never a position, so no private zone is
 * involved and there is no second way to share one. Sharing is chosen for each trip and off by default: [startQuietly]
 * tells nobody, and only [startAndTell] tells the people saved with the trip.
 */
class CarTripModel(
    private val backend: () -> JourneysBackend?,
    private val scope: CoroutineScope,
    /** Names of the group's members by membership id, read when the trips load. */
    private val names: suspend (String) -> Map<String, String> = { emptyMap() },
) {
    private val _state = MutableStateFlow(CarTripState())
    val state: StateFlow<CarTripState> = _state
    private var groupId = ""
    private var named: Map<String, String> = emptyMap()
    private var savedRaw: List<SavedJourney> = emptyList()

    fun load(groupId: String) {
        this.groupId = groupId
        val b = backend() ?: return
        scope.launch {
            try {
                named = runCatching { names(groupId) }.getOrDefault(emptyMap())
                savedRaw = b.saved(groupId)
                val mine = b.mine(groupId).filter { it.status == Journey.Status.active }
                _state.update { it.copy(loaded = true, saved = savedRaw.map(::trip), going = mine.map(::going), error = "") }
            } catch (e: ShellProblem) {
                _state.update { it.copy(loaded = true, error = e.message ?: "Cannot reach the server. Check the connection and try again.") }
            }
        }
    }

    private fun name(id: String) = named[id] ?: "Someone"

    private fun trip(s: SavedJourney) = CarTrip(
        s.id, s.name, s.destination.ifBlank { s.name },
        s.recipients.filter { it.departure || it.eta }.joinToString(", ") { r -> name(r.member) + " (" + (if (r.departure && r.eta) "left and ETA" else if (r.departure) "left" else "ETA") + ")" },
    )

    private fun going(j: Journey) = CarJourney(j.id, j.destination.ifBlank { "your destination" }, JourneyWords.told(j, ::name))

    /** Goes without telling anyone. This is the first and default choice for every trip. */
    fun startQuietly(tripId: String) {
        val s = savedRaw.firstOrNull { it.id == tripId } ?: return
        act("You are on your way. Nobody was told.") { b, g ->
            b.start(g, StartJourneyRequest(destination = s.destination.takeIf { s.placeId.isEmpty() && it.isNotBlank() }, placeId = s.placeId.takeIf { it.isNotEmpty() }, recipients = emptyList(), minutes = s.minutes.takeIf { it > 0 } ?: 0))
        }
    }

    /** Goes and tells the people saved with this trip, only because the person chose it this time. */
    fun startAndTell(tripId: String) {
        if (savedRaw.none { it.id == tripId }) return
        act("You are on your way. The people on this trip were told.") { b, g -> b.startSaved(g, tripId) }
    }

    fun arrived(journeyId: String) = act("You have arrived.") { b, g -> b.arrive(g, journeyId) }
    fun cancel(journeyId: String) = act("The trip was cancelled.") { b, g -> b.cancel(g, journeyId) }

    private fun act(said: String, call: suspend (JourneysBackend, String) -> Unit) {
        val b = backend() ?: return
        val g = groupId.ifEmpty { return }
        _state.update { it.copy(busy = true, note = "", error = "") }
        scope.launch {
            try {
                call(b, g)
                _state.update { it.copy(busy = false, note = said) }
                load(g)
            } catch (e: ShellProblem) {
                _state.update { it.copy(busy = false, error = e.message ?: "That did not work.") }
            }
        }
    }

    fun clear() { groupId = ""; savedRaw = emptyList(); _state.value = CarTripState() }
}

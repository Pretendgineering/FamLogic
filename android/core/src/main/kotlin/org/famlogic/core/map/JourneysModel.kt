package org.famlogic.core.map

import java.time.Instant
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.MapApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.IncomingJourney
import org.famlogic.core.api.models.Journey
import org.famlogic.core.api.models.JourneyEtaRequest
import org.famlogic.core.api.models.JourneyRecipientInput
import org.famlogic.core.api.models.SaveJourneyRequest
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.StartJourneyRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What Journeys needs from the server. A recipient is told that I left, my ETA, or both, and never sees where I am. */
interface JourneysBackend {
    suspend fun mine(groupId: String): List<Journey>
    suspend fun incoming(groupId: String): List<IncomingJourney>
    suspend fun saved(groupId: String): List<SavedJourney>
    suspend fun start(groupId: String, request: StartJourneyRequest)
    suspend fun save(groupId: String, request: SaveJourneyRequest)
    suspend fun eta(groupId: String, journeyId: String, minutes: Int)
    suspend fun arrive(groupId: String, journeyId: String)
    suspend fun cancel(groupId: String, journeyId: String)
    suspend fun startSaved(groupId: String, savedId: String)
    suspend fun removeSaved(groupId: String, savedId: String)
}

object NoJourneysBackend : JourneysBackend {
    override suspend fun mine(groupId: String): List<Journey> = emptyList()
    override suspend fun incoming(groupId: String): List<IncomingJourney> = emptyList()
    override suspend fun saved(groupId: String): List<SavedJourney> = emptyList()
    override suspend fun start(groupId: String, request: StartJourneyRequest) = error("no server")
    override suspend fun save(groupId: String, request: SaveJourneyRequest) = error("no server")
    override suspend fun eta(groupId: String, journeyId: String, minutes: Int) = error("no server")
    override suspend fun arrive(groupId: String, journeyId: String) = error("no server")
    override suspend fun cancel(groupId: String, journeyId: String) = error("no server")
    override suspend fun startSaved(groupId: String, savedId: String) = error("no server")
    override suspend fun removeSaved(groupId: String, savedId: String) = error("no server")
}

class ApiJourneysBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : JourneysBackend {
    private val api = MapApi(baseUrl, client)
    override suspend fun mine(groupId: String) = guarded { api.listMyJourneys(groupId).journeys }
    override suspend fun incoming(groupId: String) = guarded { api.listIncomingJourneys(groupId).journeys }
    override suspend fun saved(groupId: String) = guarded { api.listSavedJourneys(groupId).journeys }
    override suspend fun start(groupId: String, request: StartJourneyRequest) { guarded { api.startJourney(groupId, request) } }
    override suspend fun save(groupId: String, request: SaveJourneyRequest) { guarded { api.saveJourney(groupId, request) } }
    override suspend fun eta(groupId: String, journeyId: String, minutes: Int) { guarded { api.setJourneyEta(groupId, journeyId, JourneyEtaRequest(minutes)) } }
    override suspend fun arrive(groupId: String, journeyId: String) { guarded { api.arriveJourney(groupId, journeyId) } }
    override suspend fun cancel(groupId: String, journeyId: String) { guarded { api.cancelJourney(groupId, journeyId) } }
    override suspend fun startSaved(groupId: String, savedId: String) { guarded { api.startSavedJourney(groupId, savedId) } }
    override suspend fun removeSaved(groupId: String, savedId: String) { guarded { api.removeSavedJourney(groupId, savedId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The same words as web/src/map/journeyWords.ts. No position ever appears: only a destination and an estimate. */
object JourneyWords {
    val choices = listOf("none" to "Not told", "both" to "Told I left, and my ETA", "departure" to "Told I left only", "eta" to "My ETA only")

    fun departure(choice: String) = choice == "both" || choice == "departure"
    fun eta(choice: String) = choice == "both" || choice == "eta"
    fun choiceOf(departure: Boolean, eta: Boolean) = if (departure && eta) "both" else if (departure) "departure" else if (eta) "eta" else "none"

    fun etaWords(etaAt: String, state: String, now: Instant = Instant.now()): String {
        if (state.isEmpty()) return "ETA not shared with you"
        if (state == "unavailable" || etaAt.isEmpty()) return "No estimate yet"
        val at = runCatching { OffsetDateTime.parse(etaAt).toInstant() }.getOrNull() ?: return "No estimate yet"
        val mins = Math.round((at.epochSecond - now.epochSecond) / 60.0)
        val base = if (mins <= 0) "Due now" else if (mins == 1L) "About 1 minute" else "About $mins minutes"
        return if (state == "stale") "$base, not updated for a while" else base
    }

    fun told(j: Journey, name: (String) -> String) =
        if (j.recipients.isEmpty()) "Nobody is told." else "Told: " + j.recipients.joinToString(", ") { r -> "${name(r.member)} (${when (choiceOf(r.departure, r.eta)) { "both" -> "left and ETA"; "departure" -> "left"; else -> "ETA" }})" } + "."
}

data class JourneysState(
    val loaded: Boolean = false,
    val mine: List<Journey> = emptyList(),
    val incoming: List<IncomingJourney> = emptyList(),
    val saved: List<SavedJourney> = emptyList(),
    /** Where to: a saved place id, or empty to type a name. */
    val placeId: String = "",
    val destination: String = "",
    val minutes: String = "",
    val tripName: String = "",
    /** Per person (membership id): none, both, departure or eta. */
    val choices: Map<String, String> = emptyMap(),
    val newEta: Map<String, String> = emptyMap(),
    val busy: String = "",
    val error: String = "",
    val note: String = "",
)

class JourneysModel(
    private val backend: () -> JourneysBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(JourneysState())
    val state: StateFlow<JourneysState> = _state
    private var groupId: String? = null
    private var me: String = ""
    private var members: List<org.famlogic.core.api.models.Member> = emptyList()

    fun name(id: String) = members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    val others get() = members.filter { it.membershipId != me }

    /** [members] come from the Map model so both read one list. */
    fun open(groupId: String, membershipId: String, members: List<org.famlogic.core.api.models.Member>) {
        if (this.groupId != groupId) _state.value = JourneysState()
        this.groupId = groupId
        me = membershipId
        this.members = members
        reload()
    }

    fun clear() { groupId = null; members = emptyList(); _state.value = JourneysState() }

    fun reload() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val mine = b.mine(g)
                val incoming = b.incoming(g)
                val saved = b.saved(g)
                _state.update { it.copy(loaded = true, mine = mine, incoming = incoming, saved = saved, error = "") }
            } catch (e: ShellProblem) { fail(e, "Could not load journeys.") }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    fun placeId(id: String) = _state.update { it.copy(placeId = id) }
    fun destination(v: String) = _state.update { it.copy(destination = v.take(120)) }
    fun minutes(v: String) = _state.update { it.copy(minutes = v.filter(Char::isDigit).take(4)) }
    fun tripName(v: String) = _state.update { it.copy(tripName = v.take(120)) }
    fun choose(member: String, choice: String) = _state.update { it.copy(choices = it.choices + (member to choice)) }
    fun newEta(id: String, v: String) = _state.update { it.copy(newEta = it.newEta + (id to v.filter(Char::isDigit).take(4))) }

    fun ready(s: JourneysState = _state.value) = s.placeId.isNotEmpty() || s.destination.isNotBlank()

    private fun recipients(s: JourneysState) = others.mapNotNull { m ->
        val c = s.choices[m.membershipId] ?: "none"
        if (JourneyWords.departure(c) || JourneyWords.eta(c)) JourneyRecipientInput(m.membershipId, JourneyWords.departure(c), JourneyWords.eta(c)) else null
    }

    private fun act(key: String, said: String, fallback: String, then: (JourneysState) -> JourneysState = { it }, call: suspend (JourneysBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                call(b, g)
                _state.update { then(it).copy(busy = "", note = said) }
                reload()
            } catch (e: ShellProblem) { fail(e, fallback) }
        }
    }

    fun start() {
        val s = _state.value
        if (!ready(s)) return
        act("start", "You are on your way.", "Could not start the journey.", { it.copy(destination = "", placeId = "", minutes = "") }) { b, g ->
            b.start(g, StartJourneyRequest(destination = s.destination.trim().takeIf { s.placeId.isEmpty() }, placeId = s.placeId.takeIf { it.isNotEmpty() }, recipients = recipients(s), minutes = s.minutes.toIntOrNull()?.takeIf { it > 0 } ?: 0))
        }
    }

    fun saveTrip() {
        val s = _state.value
        if (!ready(s) || s.tripName.isBlank()) return
        act("save", "Trip saved.", "Could not save the trip.", { it.copy(tripName = "") }) { b, g ->
            b.save(g, SaveJourneyRequest(s.tripName.trim(), destination = s.destination.trim().takeIf { s.placeId.isEmpty() }, placeId = s.placeId.takeIf { it.isNotEmpty() }, recipients = recipients(s), minutes = s.minutes.toIntOrNull()?.takeIf { it > 0 } ?: 0))
        }
    }

    fun updateEta(j: Journey) {
        val m = _state.value.newEta[j.id]?.toIntOrNull() ?: return
        if (m <= 0) return
        act("eta${j.id}", "Estimate updated.", "Could not update the estimate.", { it.copy(newEta = it.newEta - j.id) }) { b, g -> b.eta(g, j.id, m) }
    }
    fun arrive(j: Journey) = act("arr${j.id}", "Arrived.", "Could not do that.") { b, g -> b.arrive(g, j.id) }
    fun cancel(j: Journey) = act("can${j.id}", "Journey cancelled.", "Could not cancel the journey.") { b, g -> b.cancel(g, j.id) }
    fun startSaved(t: SavedJourney) = act("go${t.id}", "You are on your way.", "Could not start the trip.") { b, g -> b.startSaved(g, t.id) }
    fun removeSaved(t: SavedJourney) = act("rm${t.id}", "Trip removed.", "Could not remove the trip.") { b, g -> b.removeSaved(g, t.id) }
}

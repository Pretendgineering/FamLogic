package org.famlogic.core.safety

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.SafetyApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.SafeJourney
import org.famlogic.core.api.models.SafeJourneyExtend
import org.famlogic.core.api.models.SafeJourneyInput
import org.famlogic.core.api.models.SafetyPositionReport
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What Safe Journey needs from the server. No position is shared, and emergency services are never contacted. */
interface SafeJourneyBackend {
    suspend fun list(groupId: String): List<SafeJourney>
    suspend fun start(groupId: String, input: SafeJourneyInput)
    /** One of watch, checkin, arrived, end. */
    suspend fun act(groupId: String, journeyId: String, action: String)
    suspend fun extend(groupId: String, journeyId: String, minutes: Int)
    suspend fun sharePosition(groupId: String, journeyId: String, report: SafetyPositionReport): SafeJourney = error("no server")
}

object NoSafeJourneyBackend : SafeJourneyBackend {
    override suspend fun list(groupId: String): List<SafeJourney> = emptyList()
    override suspend fun start(groupId: String, input: SafeJourneyInput) = error("no server")
    override suspend fun act(groupId: String, journeyId: String, action: String) = error("no server")
    override suspend fun extend(groupId: String, journeyId: String, minutes: Int) = error("no server")
}

class ApiSafeJourneyBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : SafeJourneyBackend {
    private val api = SafetyApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listSafeJourneys(groupId).journeys }
    override suspend fun start(groupId: String, input: SafeJourneyInput) { guarded { api.startSafeJourney(groupId, input) } }
    override suspend fun act(groupId: String, journeyId: String, action: String) {
        guarded {
            when (action) {
                "watch" -> api.watchSafeJourney(groupId, journeyId)
                "checkin" -> api.checkInSafeJourney(groupId, journeyId)
                "arrived" -> api.arriveSafeJourney(groupId, journeyId)
                else -> api.endSafeJourney(groupId, journeyId)
            }
        }
    }
    override suspend fun extend(groupId: String, journeyId: String, minutes: Int) { guarded { api.extendSafeJourney(groupId, journeyId, SafeJourneyExtend(minutes)) } }
    override suspend fun sharePosition(groupId: String, journeyId: String, report: SafetyPositionReport) = guarded { api.shareSafeJourneyPosition(groupId, journeyId, report) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The Start a Safe Journey form; minutes are typed. */
data class SafeJourneyForm(
    val destination: String = "",
    val minutes: String = "30",
    val every: String = "0",
    val watchers: Set<String> = emptySet(),
    val practice: Boolean = false,
    /** Share where I am with the people watching until this ends; off unless chosen, and never in practice. */
    val share: Boolean = false,
)

data class SafeJourneyState(
    val loaded: Boolean = false,
    val journeys: List<SafeJourney> = emptyList(),
    val form: SafeJourneyForm = SafeJourneyForm(),
    /** Minutes typed to add, by journey id. */
    val more: Map<String, String> = emptyMap(),
    val busy: String = "",
    val note: String = "",
    val error: String = "",
)

/** The same words as the web's Safe Journey (web/src/safety/SafeJourney.svelte and words.ts). */
object SafeJourneyWords {
    const val ABOUT = "Ask people to watch while you get somewhere. It ends by itself, and if you have not arrived in time the people watching are warned. Where you are is shared only if you choose it below, and only with people who are watching. It never contacts emergency services."
    fun stateLine(state: String) = when (state) { "active" -> "On now"; "arrived" -> "Arrived safely"; "ended" -> "Ended"; "missed" -> "Not arrived in time"; else -> state }
    /** Nobody is shown as watching until they acknowledge. */
    fun watching(j: SafeJourney): String {
        if (j.watching == "nobody") return "Nobody was asked to watch."
        val names = j.watchers.filter { it.state == "acknowledged" }.map { it.name }
        return if (names.isEmpty()) "Waiting for someone to watch." else "Watched by ${names.joinToString(", ")}."
    }
    fun waiting(j: SafeJourney) = j.watchers.filter { it.state == "requested" }.map { it.name }
    fun headline(j: SafeJourney) = (if (j.mine) "Your journey" else "${j.subject}'s journey") + (if (j.destination.isNotEmpty()) " to ${j.destination}" else "") + (if (j.practice) " (practice)" else "") + ": ${stateLine(j.state)}."
}

class SafeJourneyModel(
    private val backend: () -> SafeJourneyBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val zone: () -> ZoneId = { ZoneId.systemDefault() },
    private val positions: PositionBody = PositionBody(),
    /** The wait between position updates while a journey that shares is active; tests pass their own. */
    private val minute: suspend () -> Unit = { kotlinx.coroutines.delay(60_000) },
) {
    private val _state = MutableStateFlow(SafeJourneyState())
    val state: StateFlow<SafeJourneyState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = SafeJourneyState()
        this.groupId = groupId
        reload(keepNote = false)
    }

    fun clear() { positions.clear(); sharing?.cancel(); sharing = null; groupId = null; _state.value = SafeJourneyState() }

    private var sharing: kotlinx.coroutines.Job? = null

    private fun sharingNow() = _state.value.journeys.firstOrNull { it.mine && it.state == "active" && it.shareLocation == true && !it.practice }

    /** A journey that shares sends the phone's newest reading every minute while it is active. */
    private fun keepSharing() {
        if (sharing?.isActive == true || sharingNow() == null) return
        sharing = scope.launch {
            while (true) {
                val j = sharingNow() ?: break
                val g = groupId ?: break
                val report = positions.next()
                if (report != null) runCatching { backend()?.sharePosition(g, j.id, report) }.onSuccess { upd -> if (upd != null) _state.update { st -> st.copy(journeys = st.journeys.map { if (it.id == upd.id) upd else it }) } }
                minute()
            }
        }
    }

    fun zoneId(): ZoneId = zone()

    fun hasActive(s: SafeJourneyState = _state.value) = s.journeys.any { it.mine && it.state == "active" }

    /** Clock time of an instant, in this phone's zone; empty when not a time. */
    fun clock(iso: String): String = runCatching { OffsetDateTime.parse(iso).atZoneSameInstant(zone()).format(DateTimeFormatter.ofPattern("HH:mm")) }.getOrDefault("")

    private fun reload(keepNote: Boolean) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.list(g)
                _state.update { it.copy(loaded = true, journeys = list, busy = "", error = "", note = if (keepNote) it.note else "") }
                keepSharing()
            } catch (e: ShellProblem) {
                fail(e, "That did not load.")
            }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    fun edit(f: SafeJourneyForm) = _state.update { it.copy(form = f) }
    fun toggleWatcher(id: String, on: Boolean) = _state.update { it.copy(form = it.form.copy(watchers = if (on) it.form.watchers + id else it.form.watchers - id)) }
    fun typeMore(id: String, text: String) = _state.update { it.copy(more = it.more + (id to text.filter(Char::isDigit).take(4))) }

    private fun run(key: String, done: String, call: suspend (SafeJourneyBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                call(b, g)
                _state.update { it.copy(note = done) }
                reload(keepNote = true)
            } catch (e: ShellProblem) {
                fail(e, "That did not work.")
            }
        }
    }

    fun canStart(f: SafeJourneyForm = _state.value.form) = (f.minutes.toIntOrNull() ?: 0) > 0

    fun start() {
        val f = _state.value.form
        if (!canStart(f)) return
        run("start", if (f.practice) "Practice started. Nobody was asked." else "Started. Nobody is watching until they say so.") { b, g ->
            b.start(g, SafeJourneyInput(durationMin = f.minutes.toInt(), destination = f.destination.trim(), checkInEveryMin = f.every.toIntOrNull() ?: 0, watchers = f.watchers.toList(), practice = f.practice, shareLocation = f.share && !f.practice))
        }
    }
    fun watch(j: SafeJourney) = run("w${j.id}", "You are watching. They were told.") { b, g -> b.act(g, j.id, "watch") }
    fun checkIn(j: SafeJourney) = run("c${j.id}", "Checked in.") { b, g -> b.act(g, j.id, "checkin") }
    fun arrived(j: SafeJourney) = run("a${j.id}", "Marked as arrived. Anyone watching was told.") { b, g -> b.act(g, j.id, "arrived") }
    fun end(j: SafeJourney) = run("e${j.id}", "Ended.") { b, g -> b.act(g, j.id, "end") }
    fun addTime(j: SafeJourney) {
        val m = _state.value.more[j.id]?.toIntOrNull() ?: 15
        if (m <= 0) return
        run("x${j.id}", "Time added.") { b, g -> b.extend(g, j.id, m) }
    }
}

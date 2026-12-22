package org.famlogic.core.timers

import java.io.IOException
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.TimersApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateTimerRequest
import org.famlogic.core.api.models.ShareTimerRequest
import org.famlogic.core.api.models.Timer
import org.famlogic.core.api.models.TimerPreset
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Time words for timers. The server holds instants; the screen only counts down to an end instant it was given (same as web/src/timers/clock.ts). */
object TimerClock {
    fun clock(totalSecs: Double): String {
        val s = Math.max(0.0, Math.round(totalSecs).toDouble()).toLong()
        val h = s / 3600
        val m = (s % 3600) / 60
        val sec = s % 60
        fun p(n: Long) = n.toString().padStart(2, '0')
        return if (h > 0) "$h:${p(m)}:${p(sec)}" else "$m:${p(sec)}"
    }

    fun stopwatch(ms: Long): String {
        val v = Math.max(0L, ms)
        return clock((v / 1000).toDouble()) + "." + ((v / 10) % 100).toString().padStart(2, '0')
    }

    fun secsLeft(t: Timer, now: Instant): Double = when {
        t.state == Timer.State.running && t.endsAt != null -> Math.max(0.0, (Instant.parse(t.endsAt).toEpochMilli() - now.toEpochMilli()) / 1000.0)
        t.state == Timer.State.done -> 0.0
        else -> t.remainingSecs.toDouble()
    }

    fun elapsed(t: Timer, now: Instant): Long =
        if (t.state == Timer.State.running && t.startedAt != null) t.elapsedMs + Math.max(0L, now.toEpochMilli() - Instant.parse(t.startedAt).toEpochMilli()) else t.elapsedMs

    /** Fraction of a timer used, 0 to 1, for a bar. */
    fun used(t: Timer, now: Instant): Float = if (t.durationSecs <= 0) 0f else (1.0 - secsLeft(t, now) / t.durationSecs).coerceIn(0.0, 1.0).toFloat()

    val stateWords = mapOf(Timer.State.idle to "Ready", Timer.State.running to "Running", Timer.State.paused to "Paused", Timer.State.done to "Time is up", Timer.State.cancelled to "Cancelled")

    /** Which buttons fit a state. */
    fun actionsFor(t: Timer): List<String> = when (t.state) {
        Timer.State.idle -> listOf("start", "cancel")
        Timer.State.running -> listOf("pause", "reset", "cancel")
        Timer.State.paused -> listOf("resume", "reset", "cancel")
        Timer.State.done -> listOf("start", "reset", "cancel")
        else -> emptyList()
    }

    fun word(a: String) = mapOf("start" to "Start", "pause" to "Pause", "resume" to "Resume", "reset" to "Reset", "cancel" to "Cancel")[a] ?: a
}

interface TimersBackend {
    suspend fun list(groupId: String): List<Timer>
    suspend fun presets(groupId: String): List<TimerPreset>
    suspend fun members(groupId: String): Map<String, String>
    suspend fun create(groupId: String, name: String, stopwatch: Boolean, secs: Int, shared: Boolean)
    suspend fun act(groupId: String, timerId: String, action: String)
    suspend fun lap(groupId: String, timerId: String)
    suspend fun saveResult(groupId: String, timerId: String)
    suspend fun share(groupId: String, timerId: String, member: String, level: ShareTimerRequest.Level)
}

object NoTimersBackend : TimersBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun list(groupId: String): List<Timer> = emptyList()
    override suspend fun presets(groupId: String): List<TimerPreset> = emptyList()
    override suspend fun members(groupId: String): Map<String, String> = emptyMap()
    override suspend fun create(groupId: String, name: String, stopwatch: Boolean, secs: Int, shared: Boolean) = none()
    override suspend fun act(groupId: String, timerId: String, action: String) = none()
    override suspend fun lap(groupId: String, timerId: String) = none()
    override suspend fun saveResult(groupId: String, timerId: String) = none()
    override suspend fun share(groupId: String, timerId: String, member: String, level: ShareTimerRequest.Level) = none()
}

class ApiTimersBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : TimersBackend {
    private val api = TimersApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listTimers(groupId).timers }
    override suspend fun presets(groupId: String) = runCatching { api.listTimerPresets(groupId).presets }.getOrDefault(emptyList())
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.filter { !it.suspended }.associate { it.membershipId to it.displayName } }
    override suspend fun create(groupId: String, name: String, stopwatch: Boolean, secs: Int, shared: Boolean) {
        guarded { api.createTimer(groupId, CreateTimerRequest(name, if (stopwatch) CreateTimerRequest.Kind.stopwatch else CreateTimerRequest.Kind.timer, if (stopwatch) null else secs, shared)) }
    }
    override suspend fun act(groupId: String, timerId: String, action: String) {
        guarded { api.actOnTimer(groupId, timerId, action) }
    }
    override suspend fun lap(groupId: String, timerId: String) {
        guarded { api.lapStopwatch(groupId, timerId) }
    }
    override suspend fun saveResult(groupId: String, timerId: String) {
        guarded { api.saveTimerResult(groupId, timerId, org.famlogic.core.api.models.SaveTimerResultRequest()) }
    }
    override suspend fun share(groupId: String, timerId: String, member: String, level: ShareTimerRequest.Level) {
        guarded { api.shareTimer(groupId, timerId, member, ShareTimerRequest(level)) }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class NewTimer(val name: String = "", val stopwatch: Boolean = false, val minutes: String = "10", val shared: Boolean = false) {
    val secs get() = Math.round((minutes.toDoubleOrNull() ?: 0.0) * 60).toInt()
    val valid get() = name.isNotBlank() && (stopwatch || secs > 0)
}

data class SharingTimer(val timer: Timer, val who: String, val level: ShareTimerRequest.Level = ShareTimerRequest.Level.view)

data class TimersState(
    val list: List<Timer> = emptyList(),
    val presets: List<TimerPreset> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val making: NewTimer? = null,
    val sharing: SharingTimer? = null,
    val busy: String = "",
    val error: String = "",
)

/** Timers and stopwatches. The screen counts down to the instants the server holds, so a second device, a restart or time offline all agree. */
class TimersModel(
    private val backend: () -> TimersBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(TimersState())
    val state: StateFlow<TimersState> = _state
    private var groupId: String? = null
    var me: String = ""
        private set

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = TimersState()
        this.groupId = groupId
        me = membershipId
        reload()
    }

    fun clear() { groupId = null; _state.value = TimersState() }
    fun reload() { scope.launch { load() } }

    /** Called about every quarter second: a timer that reached its end needs the server's word on what follows (a next timer). */
    fun tick(now: Instant) {
        val ended = _state.value.list.any { it.state == Timer.State.running && it.endsAt != null && Instant.parse(it.endsAt).toEpochMilli() <= now.toEpochMilli() - 500 }
        if (ended && _state.value.busy.isEmpty()) reload()
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            val presets = b.presets(g)
            val names = if (_state.value.names.isEmpty()) runCatching { b.members(g) }.getOrDefault(emptyMap()) else _state.value.names
            _state.update { it.copy(list = list, presets = presets, names = names, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(error = e.message ?: "Could not load timers.") }
        }
    }

    private fun act(key: String, block: suspend (TimersBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                block(b, g)
            } catch (e: ShellProblem) {
                failed = true
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not do that.") }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun doAction(t: Timer, action: String) = act(t.id + action) { b, g -> b.act(g, t.id, action) }
    fun lap(t: Timer) = act(t.id + "lap") { b, g -> b.lap(g, t.id) }
    fun saveResult(t: Timer) = act(t.id + "save") { b, g -> b.saveResult(g, t.id) }
    fun preset(p: TimerPreset) = act("make") { b, g -> b.create(g, p.name, false, p.durationSecs, false) }

    fun startMaking() = _state.update { it.copy(making = NewTimer()) }
    fun edit(n: NewTimer) = _state.update { it.copy(making = n.copy(name = n.name.take(80), minutes = n.minutes.filter { c -> c.isDigit() || c == '.' }.take(6))) }
    fun cancelMaking() = _state.update { it.copy(making = null) }
    fun make() {
        val n = _state.value.making ?: return
        if (!n.valid) return
        _state.update { it.copy(making = null) }
        act("make") { b, g -> b.create(g, n.name.trim(), n.stopwatch, n.secs, n.shared) }
    }

    fun startSharing(t: Timer) {
        val first = _state.value.names.keys.firstOrNull { it != me } ?: return
        _state.update { it.copy(sharing = SharingTimer(t, first)) }
    }
    fun edit(s: SharingTimer) = _state.update { it.copy(sharing = s) }
    fun cancelSharing() = _state.update { it.copy(sharing = null) }
    fun saveSharing() {
        val s = _state.value.sharing ?: return
        _state.update { it.copy(sharing = null) }
        act("share") { b, g -> b.share(g, s.timer.id, s.who, s.level) }
    }
}

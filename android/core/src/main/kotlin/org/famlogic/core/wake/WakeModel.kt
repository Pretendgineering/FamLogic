package org.famlogic.core.wake

import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.WakeclockApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.SaveWakeScheduleRequest
import org.famlogic.core.api.models.WakeDay
import org.famlogic.core.api.models.WakeSchedule
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.timelines.TimelineWords

/** What the clock says right now. The same rule as the server's `wakeclock.Compute`, so a clock holding its last schedule keeps working offline. */
data class WakeNow(
    val state: State,
    val words: String,
    val minute: Int,
    /** Minutes after midnight when the state next changes, 1440 for midnight. */
    val changeAt: Int,
    val zone: String,
) {
    enum class State { stay, nearly, up }
}

object WakeClock {
    val colours = listOf("#3366aa" to "Blue", "#2e7d32" to "Green", "#b45309" to "Orange", "#6a4c9c" to "Purple", "#b83280" to "Pink")

    fun zoneOf(s: WakeSchedule) = s.travelZone?.takeIf { it.isNotEmpty() } ?: s.homeZone

    /** The day's times for a local date: a one-day exception first, else the weekday's (0 Monday to 6 Sunday). Null when neither is set. */
    fun dayFor(s: WakeSchedule, local: ZonedDateTime): WakeDay? =
        s.exceptions?.get(local.toLocalDate().toString()) ?: s.days[((local.dayOfWeek.value - 1)).toString()]

    fun now(s: WakeSchedule, at: Instant): WakeNow? {
        val zone = zoneOf(s)
        val local = runCatching { at.atZone(ZoneId.of(zone)) }.getOrNull() ?: return null
        val d = dayFor(s, local) ?: return null
        val min = local.hour * 60 + local.minute
        return when {
            min < d.nearly -> WakeNow(WakeNow.State.stay, "Stay in bed", min, d.nearly, zone)
            min < d.wake -> WakeNow(WakeNow.State.nearly, "Nearly time", min, d.wake, zone)
            min < d.bedtime -> WakeNow(WakeNow.State.up, "Time to get up", min, d.bedtime, zone)
            else -> WakeNow(WakeNow.State.stay, "Stay in bed", min, 1440, zone)
        }
    }

    /** "Time to get up at 07:00." style line for the next change. */
    fun nextLine(n: WakeNow): String = when {
        n.changeAt >= 1440 -> "Stay in bed until the morning."
        n.state == WakeNow.State.stay -> "Nearly time at ${TimelineWords.hhmm(n.changeAt)}."
        n.state == WakeNow.State.nearly -> "Time to get up at ${TimelineWords.hhmm(n.changeAt)}."
        else -> "Bedtime at ${TimelineWords.hhmm(n.changeAt)}."
    }
}

data class WakePerson(val membershipId: String, val name: String)

interface WakeBackend {
    /** What the clock says right now for each schedule this person can see (at most three), for the Wake Up Clock tile. */
    suspend fun states(groupId: String): List<org.famlogic.core.api.models.WakeState> = emptyList()
    suspend fun list(groupId: String): List<WakeSchedule>
    suspend fun people(groupId: String): List<WakePerson>
    suspend fun save(groupId: String, existingId: String?, request: SaveWakeScheduleRequest)
    suspend fun override(groupId: String, scheduleId: String, day: String, times: WakeDay)
    suspend fun retire(groupId: String, scheduleId: String)
}

object NoWakeBackend : WakeBackend {
    override suspend fun list(groupId: String): List<WakeSchedule> = emptyList()
    override suspend fun people(groupId: String): List<WakePerson> = emptyList()
    override suspend fun save(groupId: String, existingId: String?, request: SaveWakeScheduleRequest) = error("no server")
    override suspend fun override(groupId: String, scheduleId: String, day: String, times: WakeDay) = error("no server")
    override suspend fun retire(groupId: String, scheduleId: String) = error("no server")
}

class ApiWakeBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : WakeBackend {
    private val api = WakeclockApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listWakeSchedules(groupId).schedules }
    override suspend fun states(groupId: String) = guarded { api.listWakeSchedules(groupId).schedules.take(3).map { api.wakeClockNow(groupId, it.id) } }
    override suspend fun people(groupId: String) = guarded { groups.listMembers(groupId).members.filter { !it.suspended }.map { WakePerson(it.membershipId, it.displayName) } }
    override suspend fun save(groupId: String, existingId: String?, request: SaveWakeScheduleRequest) {
        guarded { if (existingId == null) api.createWakeSchedule(groupId, request) else api.saveWakeSchedule(groupId, existingId, request) }
    }
    override suspend fun override(groupId: String, scheduleId: String, day: String, times: WakeDay) { guarded { api.overrideWakeDay(groupId, scheduleId, day, times) } }
    override suspend fun retire(groupId: String, scheduleId: String) = guarded { api.retireWakeSchedule(groupId, scheduleId) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** One weekday's three times as typed ("07:00"), or switched off. */
data class DayRow(val on: Boolean = true, val nearly: String = "06:30", val wake: String = "07:00", val bedtime: String = "19:30") {
    fun toDay(): WakeDay? {
        val n = TimelineWords.minutes(nearly); val w = TimelineWords.minutes(wake); val b = TimelineWords.minutes(bedtime)
        return if (n in 0 until w && w < b && b <= 1439) WakeDay(n, w, b) else null
    }
}

data class WakeDraft(
    val existing: WakeSchedule? = null,
    val subject: String = "",
    val label: String = "",
    val icon: String = "\u2B50",
    val color: String = WakeClock.colours.first().first,
    val homeZone: String = "",
    val travelZone: String = "",
    val days: List<DayRow> = List(7) { DayRow() },
) {
    val valid get() = subject.isNotEmpty() && label.isNotBlank() && icon.isNotBlank() && homeZone.isNotBlank() &&
        days.any { it.on } && days.all { !it.on || it.toDay() != null }
}

data class Tonight(val schedule: WakeSchedule, val date: String, val row: DayRow = DayRow())

data class WakeState(
    val loading: Boolean = true,
    val schedules: List<WakeSchedule> = emptyList(),
    val people: List<WakePerson> = emptyList(),
    val draft: WakeDraft? = null,
    val tonight: Tonight? = null,
    val busy: String = "",
    val error: String = "",
    /** Set once a load has failed after a good one: the clock is running from the last schedule saved here. */
    val stale: Boolean = false,
)

/** The Wake Up Clock: a child sees their own clock; adults set each child's three times and a one-day exception. */
class WakeModel(
    private val backend: () -> WakeBackend?,
    private val scope: CoroutineScope,
    private val zone: () -> String = { java.util.TimeZone.getDefault().id },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(WakeState())
    val state: StateFlow<WakeState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = WakeState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = WakeState() }

    fun reload() { scope.launch { load() } }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            val people = if (_state.value.people.isEmpty()) runCatching { b.people(g) }.getOrDefault(emptyList()) else _state.value.people
            _state.update { it.copy(loading = false, schedules = list, people = people, stale = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            // Keep running from the last schedule rather than showing a false cue or nothing.
            _state.update { it.copy(loading = false, stale = it.schedules.isNotEmpty()) }
            problem(e, "Could not load the clock.")
        }
    }

    fun startNew() = _state.update { it.copy(draft = WakeDraft(subject = it.people.firstOrNull()?.membershipId ?: "", homeZone = zone())) }
    fun startEdit(s: WakeSchedule) = _state.update {
        it.copy(draft = WakeDraft(
            s, s.subjectId, s.label, s.icon, s.color, s.homeZone, s.travelZone ?: "",
            List(7) { d -> s.days[d.toString()]?.let { x -> DayRow(true, TimelineWords.hhmm(x.nearly), TimelineWords.hhmm(x.wake), TimelineWords.hhmm(x.bedtime)) } ?: DayRow(on = false) },
        ))
    }
    fun edit(change: (WakeDraft) -> WakeDraft) = _state.update { s -> s.copy(draft = s.draft?.let(change)) }
    fun startTonight(s: WakeSchedule, today: String) = _state.update { it.copy(tonight = Tonight(s, today)) }
    fun editTonight(change: (Tonight) -> Tonight) = _state.update { s -> s.copy(tonight = s.tonight?.let(change)) }
    fun cancel() = _state.update { it.copy(draft = null, tonight = null) }

    private fun act(key: String, block: suspend (WakeBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try { block(b, g) } catch (e: ShellProblem) { failed = true; problem(e, "That did not work.") }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun save() {
        val d = _state.value.draft ?: return
        if (!d.valid) return
        val days = d.days.withIndex().filter { it.value.on }.associate { it.index.toString() to it.value.toDay()!! }
        _state.update { it.copy(draft = null) }
        act("save") { b, g ->
            b.save(g, d.existing?.id, SaveWakeScheduleRequest(d.subject, d.label.trim(), d.icon.trim(), d.color, d.homeZone.trim(), days, d.travelZone.trim().takeIf { it.isNotEmpty() }))
        }
    }

    fun saveTonight() {
        val t = _state.value.tonight ?: return
        val day = t.row.toDay() ?: return
        _state.update { it.copy(tonight = null) }
        act("tonight") { b, g -> b.override(g, t.schedule.id, t.date, day) }
    }

    fun retire(s: WakeSchedule) = act("r" + s.id) { b, g -> b.retire(g, s.id) }
}

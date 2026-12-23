package org.famlogic.core.dayprofiles

import java.io.IOException
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.ChoresApi
import org.famlogic.core.api.apis.DayprofilesApi
import org.famlogic.core.api.apis.TimelinesApi
import org.famlogic.core.api.apis.WakeclockApi
import org.famlogic.core.api.models.AddChoreAbsenceRequest
import org.famlogic.core.api.models.ChoreAbsence
import org.famlogic.core.api.models.SaveWakeScheduleRequest
import org.famlogic.core.api.models.SetTimelineKindAssignmentRequest
import org.famlogic.core.api.models.Timeline
import org.famlogic.core.api.models.WakeDay
import org.famlogic.core.api.models.WakeSchedule
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.RoutinesApi
import org.famlogic.core.api.apis.SettingsApi
import org.famlogic.core.api.models.HouseholdAwayRequest
import org.famlogic.core.api.models.SchoolImportRequest
import org.famlogic.core.api.models.SchoolImportResult
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineInput
import org.famlogic.core.api.models.SetMySettingRequest
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.DayAssignments
import org.famlogic.core.api.models.DayOverrideRequest
import org.famlogic.core.api.models.DayPreview
import org.famlogic.core.api.models.DayPreviewRequest
import org.famlogic.core.api.models.DayProfileList
import org.famlogic.core.api.models.DayProfileRequest
import org.famlogic.core.api.models.DayResolution
import org.famlogic.core.api.models.DayRuleRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What Day profiles needs from the server: kinds of day, and the rules and dates that set them for a person or the group. */
interface DayProfilesBackend {
    suspend fun kinds(groupId: String): DayProfileList = error("no server")
    suspend fun members(groupId: String): List<Member> = emptyList()
    suspend fun assignments(groupId: String, subject: String): DayAssignments = DayAssignments(emptyList(), emptyList())
    suspend fun days(groupId: String, subject: String, from: String, days: Int): List<DayResolution> = emptyList()
    suspend fun preview(groupId: String, request: DayPreviewRequest): DayPreview = DayPreview(emptyList())
    suspend fun addRule(groupId: String, request: DayRuleRequest): Unit = error("no server")
    suspend fun addOverride(groupId: String, request: DayOverrideRequest): Unit = error("no server")
    suspend fun remove(groupId: String, assignmentId: String): Unit = error("no server")
    suspend fun makeKind(groupId: String, name: String, color: String, handover: Boolean = false): Unit = error("no server")
    /** Saves a kind of day with a change of home on or off, or its packing note; what is not given stays as it was. */
    suspend fun saveKind(groupId: String, kind: org.famlogic.core.api.models.DayProfile, handover: Boolean? = null, packing: String? = null): Unit = error("no server")
    suspend fun retireKind(groupId: String, kindId: String): Unit = error("no server")
    /** Time away from chore rotations. */
    suspend fun absences(groupId: String): List<ChoreAbsence> = emptyList()
    suspend fun addAbsence(groupId: String, request: AddChoreAbsenceRequest): Unit = error("no server")
    suspend fun removeAbsence(groupId: String, id: String): Unit = error("no server")
    /** Reads a school calendar file and marks its all-day events as the chosen kind of day for one person; saves only when [apply]. */
    suspend fun importSchool(groupId: String, request: SchoolImportRequest): SchoolImportResult = error("no server")
    /** Several people away for the same days at once. Needs the assign grant. */
    suspend fun householdAway(groupId: String, from: String, until: String, reason: String?, except: List<String>): Unit = error("no server")
    /** Whether away shows on my profile (the away.share setting). */
    suspend fun shareAway(groupId: String): Boolean = false
    suspend fun setShareAway(groupId: String, on: Boolean): Unit = error("no server")
    /** Routines that start on a schedule, and keeping one running while people are away. */
    suspend fun routines(groupId: String): List<Routine> = emptyList()
    suspend fun keepRunning(groupId: String, routine: Routine): Routine = error("no server")
    /** Comes back early: ends the time away from today. The person who is away may do this for themselves; otherwise it needs the assign grant. */
    suspend fun returnAbsence(groupId: String, id: String): Unit = error("no server")
    /** What a kind of day changes in a clock or a timeline. */
    suspend fun wakeSchedules(groupId: String): List<WakeSchedule> = emptyList()
    suspend fun saveWake(groupId: String, scheduleId: String, request: SaveWakeScheduleRequest): WakeSchedule = error("no server")
    suspend fun timelines(groupId: String): List<Timeline> = emptyList()
    suspend fun timelineKinds(groupId: String, timelineId: String): Map<String, List<String>> = emptyMap()
    suspend fun assignKinds(groupId: String, timelineId: String, subject: String, kinds: List<String>): Unit = error("no server")
}

object NoDayProfilesBackend : DayProfilesBackend

class ApiDayProfilesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : DayProfilesBackend {
    private val api = DayprofilesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    private val settings = SettingsApi(baseUrl, client)
    private val routinesApi = RoutinesApi(baseUrl, client)
    private val chores = ChoresApi(baseUrl, client)
    private val wake = WakeclockApi(baseUrl, client)
    private val lines = TimelinesApi(baseUrl, client)
    override suspend fun kinds(groupId: String) = guarded { api.listDayProfiles(groupId) }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun assignments(groupId: String, subject: String) = guarded { api.listDayAssignments(groupId, subject) }
    override suspend fun days(groupId: String, subject: String, from: String, days: Int) = guarded { api.dayProfileDays(groupId, from, subject, days).days }
    override suspend fun preview(groupId: String, request: DayPreviewRequest) = guarded { api.previewDayChange(groupId, request) }
    override suspend fun addRule(groupId: String, request: DayRuleRequest) { guarded { api.addDayRule(groupId, request) } }
    override suspend fun addOverride(groupId: String, request: DayOverrideRequest) { guarded { api.addDayOverride(groupId, request) } }
    override suspend fun remove(groupId: String, assignmentId: String) { guarded { api.removeDayAssignment(groupId, assignmentId) } }
    override suspend fun makeKind(groupId: String, name: String, color: String, handover: Boolean) { guarded { api.createDayProfile(groupId, DayProfileRequest(name, color, handover = handover.takeIf { it })) } }
    override suspend fun saveKind(groupId: String, kind: org.famlogic.core.api.models.DayProfile, handover: Boolean?, packing: String?) {
        guarded { api.changeDayProfile(groupId, kind.id, DayProfileRequest(kind.name, kind.color, icon = kind.icon, handover = handover, packing = packing)) }
    }
    override suspend fun retireKind(groupId: String, kindId: String) { guarded { api.retireDayProfile(groupId, kindId) } }
    override suspend fun absences(groupId: String) = guarded { chores.listChoreAbsences(groupId).absences }
    override suspend fun addAbsence(groupId: String, request: AddChoreAbsenceRequest) { guarded { chores.addChoreAbsence(groupId, request) } }
    override suspend fun removeAbsence(groupId: String, id: String) { guarded { chores.removeChoreAbsence(groupId, id) } }
    override suspend fun importSchool(groupId: String, request: SchoolImportRequest) = guarded { api.importSchoolCalendar(groupId, request) }
    override suspend fun householdAway(groupId: String, from: String, until: String, reason: String?, except: List<String>) { guarded { chores.setHouseholdAway(groupId, HouseholdAwayRequest(from, until, reason, except.ifEmpty { null })) } }
    override suspend fun shareAway(groupId: String) = guarded { settings.listMySettings(groupId).settings.firstOrNull { it.key == "away.share" }?.value == true }
    override suspend fun setShareAway(groupId: String, on: Boolean) { guarded { settings.setMySetting(groupId, "away.share", SetMySettingRequest(on)) } }
    override suspend fun routines(groupId: String) = guarded { routinesApi.listRoutines(groupId).routines }
    override suspend fun keepRunning(groupId: String, routine: Routine) = guarded {
        routinesApi.updateRoutine(groupId, routine.id, RoutineInput(
            title = routine.title, kind = RoutineInput.Kind.valueOf(routine.kind.name), steps = routine.steps, id = routine.id, emoji = routine.emoji, members = routine.members,
            start = routine.start, zone = routine.zone, rule = routine.rule, endsAfterMin = routine.endsAfterMin, endWhenDone = routine.endWhenDone, carryover = routine.carryover,
            guided = routine.guided, essential = true,
        ))
    }
    override suspend fun returnAbsence(groupId: String, id: String) { guarded { chores.returnFromChoreAbsence(groupId, id) } }
    override suspend fun wakeSchedules(groupId: String) = try { guarded { wake.listWakeSchedules(groupId).schedules } } catch (e: ShellProblem) { if (e.signedOut || e.offline) throw e else emptyList() }
    override suspend fun saveWake(groupId: String, scheduleId: String, request: SaveWakeScheduleRequest) = guarded { wake.saveWakeSchedule(groupId, scheduleId, request) }
    override suspend fun timelines(groupId: String) = try { guarded { lines.listTimelines(groupId).timelines } } catch (e: ShellProblem) { if (e.signedOut || e.offline) throw e else emptyList() }
    override suspend fun timelineKinds(groupId: String, timelineId: String) = try { guarded { lines.listTimelineKindAssignments(groupId, timelineId).assignments } } catch (e: ShellProblem) { if (e.signedOut || e.offline) throw e else emptyMap() }
    override suspend fun assignKinds(groupId: String, timelineId: String, subject: String, kinds: List<String>) { guarded { lines.assignTimelineKinds(groupId, timelineId, subject, SetTimelineKindAssignmentRequest(kinds)) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The same words as web/src/dayprofiles/DayProfiles.svelte. */
object DayWords {
    val dayNames = listOf("Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday")
    const val GROUP = "group"
    const val AWAY = "Someone who is away is passed over in a chore rotation for those days, and the days are not counted against them. Everyone sees the dates. The reason is seen only by the person and by people who may set days for others."
    const val CHANGES = "On a day of that kind, a clock or timeline uses these times instead of the usual ones. The screen and the child's device see only the times, never the name of the day."
    val USUAL = WakeDay(390, 420, 1200)
    fun clock(m: Int) = "%02d:%02d".format(m / 60, m % 60)
    fun minutes(v: String): Int? = Regex("([01]\\d|2[0-3]):([0-5]\\d)").matchEntire(v.trim())?.let { it.groupValues[1].toInt() * 60 + it.groupValues[2].toInt() }
    const val INTRO = "A kind of day, such as School day or Sick day, set for a person. Only the person and people allowed to set days for others can see what is set for someone. Shared screens never show it."

    fun when_(weekdays: List<Int>, from: String?, to: String?): String {
        val wd = if (weekdays.isNotEmpty()) weekdays.joinToString(", ") { dayNames.getOrElse(it) { "?" } } else "Every day"
        return wd + (if (!from.isNullOrEmpty()) " from $from" else "") + (if (!to.isNullOrEmpty()) " to $to" else "")
    }
}

data class DayState(
    val loaded: Boolean = false,
    val kinds: DayProfileList? = null,
    val members: List<Member> = emptyList(),
    /** A member id, or [DayWords.GROUP] for everyone in the group. */
    val who: String = "",
    val kindId: String = "",
    val weekdays: Set<Int> = emptySet(),
    val from: String = "",
    val to: String = "",
    val aboveRules: Boolean = false,
    val assignments: DayAssignments = DayAssignments(emptyList(), emptyList()),
    val days: List<DayResolution> = emptyList(),
    val preview: DayPreview? = null,
    val newName: String = "",
    val newColor: String = "#3366aa",
    val newHandover: Boolean = false,
    /** Packing notes being typed, by kind of day id. */
    val packing: Map<String, String> = emptyMap(),
    val busy: Boolean = false,
    val error: String = "",
    val absences: List<ChoreAbsence> = emptyList(),
    val awayWho: String = "",
    val awayFrom: String = "",
    val awayUntil: String = "",
    val awayReason: String = "",
    val schoolWho: String = "",
    val schoolKind: String = "",
    val schoolFile: String = "",
    val schoolIcs: String = "",
    val schoolResult: SchoolImportResult? = null,
    val awayShare: Boolean = false,
    val awayHousehold: Boolean = false,
    val awayLeftOut: Set<String> = emptySet(),
    val routines: List<Routine> = emptyList(),
    val schedules: List<WakeSchedule> = emptyList(),
    val timelines: List<Timeline> = emptyList(),
    /** Person to kind of day to the timeline they follow on such a day. */
    val followed: Map<String, Map<String, String>> = emptyMap(),
    /** Times being typed for a clock on a kind of day, keyed "scheduleId|kindId": nearly, wake and bedtime as clock text. */
    val draft: Map<String, List<String>> = emptyMap(),
    val note: String = "",
)

class DayProfilesModel(
    private val backend: () -> DayProfilesBackend?,
    private val scope: CoroutineScope,
    private val today: () -> LocalDate = { LocalDate.now() },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(DayState())
    val state: StateFlow<DayState> = _state
    private var groupId: String? = null

    fun nameOf(id: String?) = id?.let { i -> _state.value.kinds?.profiles?.firstOrNull { it.id == i }?.name ?: "A removed kind of day" } ?: "Nothing set"
    fun label(r: DayResolution?) = r?.profileId?.let { nameOf(it) } ?: "Nothing set"
    fun personName(id: String?): String {
        val s = _state.value
        return when { id.isNullOrEmpty() -> "Everyone in the group"; id == s.kinds?.me -> "You"; else -> s.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone" }
    }
    private fun forGroup(s: DayState = _state.value) = s.who == DayWords.GROUP
    private fun subject(s: DayState = _state.value) = if (forGroup(s)) s.kinds?.me ?: "" else s.who
    fun canSetHere(s: DayState = _state.value) = s.kinds?.let { it.canAssign || (s.who == it.me && it.canSetMine == true) } ?: false
    fun ready(s: DayState = _state.value) = s.kindId.isNotEmpty() && (!s.aboveRules || s.from.isNotEmpty())

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = DayState()
        this.groupId = groupId
        load()
    }
    fun clear() { groupId = null; _state.value = DayState() }

    private fun fail(e: ShellProblem) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, loaded = true, error = e.message ?: "Something went wrong.") }
    }

    private fun run(block: suspend (DayProfilesBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try { block(b, g); _state.update { it.copy(busy = false) } } catch (e: ShellProblem) { fail(e) }
        }
    }

    private suspend fun reloadPerson(b: DayProfilesBackend, g: String) {
        val s = _state.value
        if (s.kinds == null || s.who.isEmpty()) return
        val a = b.assignments(g, subject(s))
        val d = b.days(g, subject(s), today().toString(), 14)
        _state.update { it.copy(assignments = a, days = d) }
    }

    fun load() = run { b, g ->
        val kinds = b.kinds(g)
        val members = b.members(g)
        _state.update { it.copy(kinds = kinds, members = members, who = kinds.me, kindId = kinds.profiles.firstOrNull()?.id ?: "", preview = null) }
        reloadPerson(b, g)
        val away = b.absences(g).filter { it.until >= today().toString() }
        val share = runCatching { b.shareAway(g) }.getOrDefault(false)
        val routines = runCatching { b.routines(g) }.getOrDefault(emptyList())
        _state.update { it.copy(loaded = true, absences = away, awayWho = it.awayWho.ifEmpty { kinds.me }, awayShare = share, routines = routines) }
        if (kinds.canAssign && kinds.profiles.isNotEmpty()) loadChanges(b, g)
    }

    private suspend fun loadChanges(b: DayProfilesBackend, g: String) {
        val schedules = b.wakeSchedules(g)
        val lines = b.timelines(g)
        val followed = mutableMapOf<String, MutableMap<String, String>>()
        for (t in lines) for ((sub, ks) in b.timelineKinds(g, t.id)) for (k in ks) followed.getOrPut(sub) { mutableMapOf() }[k] = t.id
        _state.update { it.copy(schedules = schedules, timelines = lines, followed = followed) }
    }

    // Away: time off from chore rotations.
    fun awayWho(v: String) = _state.update { it.copy(awayWho = v) }
    fun awayFrom(v: String) = _state.update { it.copy(awayFrom = v) }
    fun awayUntil(v: String) = _state.update { it.copy(awayUntil = v) }
    fun awayReason(v: String) = _state.update { it.copy(awayReason = v.take(120)) }
    // School calendar: a file's all-day events set a kind of day for one child.
    fun schoolWho(v: String) = _state.update { it.copy(schoolWho = v, schoolResult = null) }
    fun schoolKind(v: String) = _state.update { it.copy(schoolKind = v, schoolResult = null) }
    fun schoolFile(name: String, text: String) = _state.update { it.copy(schoolFile = name, schoolIcs = text, schoolResult = null, error = "") }
    fun schoolFileProblem() = _state.update { it.copy(error = "Could not read that file.") }
    fun importSchool(apply: Boolean) {
        val s = _state.value
        val who = s.schoolWho.ifEmpty { s.members.firstOrNull { !it.suspended }?.membershipId.orEmpty() }
        val kind = s.schoolKind.ifEmpty { s.kinds?.profiles?.firstOrNull()?.id.orEmpty() }
        if (s.schoolIcs.isEmpty() || who.isEmpty() || kind.isEmpty()) return
        run { b, g ->
            val r = b.importSchool(g, SchoolImportRequest(who, kind, s.schoolIcs, java.time.ZoneId.systemDefault().id, apply))
            _state.update { it.copy(schoolResult = r) }
            if (apply) reloadPerson(b, g)
        }
    }
    fun toggleShare() = run { b, g -> val on = !_state.value.awayShare; b.setShareAway(g, on); _state.update { it.copy(awayShare = on) } }
    fun awayHousehold(on: Boolean) = _state.update { it.copy(awayHousehold = on) }
    fun toggleLeftOut(id: String) = _state.update { it.copy(awayLeftOut = if (id in it.awayLeftOut) it.awayLeftOut - id else it.awayLeftOut + id) }
    /** Routines that start on a schedule and would pause for the people about to be away. */
    fun pausing(s: DayState = _state.value): List<Routine> = s.routines.filter { r ->
        r.kind == Routine.Kind.routine && !r.retired && r.essential != true && !r.start.isNullOrEmpty() &&
            r.members.any { m -> if (s.awayHousehold) m !in s.awayLeftOut else m == s.awayWho }
    }
    fun keepRunning(r: Routine) = run { b, g -> val saved = b.keepRunning(g, r); _state.update { it.copy(routines = it.routines.map { x -> if (x.id == saved.id) saved else x }) } }
    fun addAway() {
        val s = _state.value
        if (s.awayFrom.isEmpty()) return
        run { b, g ->
            if (s.awayHousehold) b.householdAway(g, s.awayFrom, s.awayUntil.ifEmpty { s.awayFrom }, s.awayReason.trim().ifEmpty { null }, s.awayLeftOut.toList())
            else b.addAbsence(g, AddChoreAbsenceRequest(s.awayWho, s.awayFrom, s.awayUntil.ifEmpty { s.awayFrom }, s.awayReason.trim().ifEmpty { null }))
            _state.update { it.copy(awayFrom = "", awayUntil = "", awayReason = "", awayHousehold = false, awayLeftOut = emptySet(), absences = emptyList()) }
            val away = b.absences(g).filter { it.until >= today().toString() }
            _state.update { it.copy(absences = away) }
        }
    }
    /** "I am back" or "Back now": the days from today are no longer away. */
    fun todayText() = today().toString()
    fun backAway(id: String) = run { b, g ->
        b.returnAbsence(g, id)
        _state.update { it.copy(absences = b.absences(g).filter { a -> a.until >= today().toString() }) }
    }
    fun removeAway(id: String) = run { b, g -> b.removeAbsence(g, id); _state.update { it.copy(absences = it.absences.filter { a -> a.id != id }) } }

    // What a kind of day changes.
    fun times(s: WakeSchedule, kind: String): WakeDay = s.kindDays?.get(kind) ?: s.days["0"] ?: DayWords.USUAL
    fun shown(s: WakeSchedule, kind: String): List<String> = _state.value.draft["${s.id}|$kind"] ?: times(s, kind).let { listOf(DayWords.clock(it.nearly), DayWords.clock(it.wake), DayWords.clock(it.bedtime)) }
    fun editTimes(s: WakeSchedule, kind: String, part: Int, v: String) = _state.update {
        val now = (it.draft["${s.id}|$kind"] ?: shown(s, kind)).toMutableList().also { l -> l[part] = v.take(5) }
        it.copy(draft = it.draft + ("${s.id}|$kind" to now), note = "")
    }
    private fun request(s: WakeSchedule, kindDays: Map<String, WakeDay>) =
        SaveWakeScheduleRequest(s.subjectId, s.label, s.icon, s.color, s.homeZone, s.days, travelZone = s.travelZone, kindDays = kindDays)
    fun saveTimes(s: WakeSchedule, kind: String) {
        val d = _state.value.draft["${s.id}|$kind"] ?: return
        val t = d.map { DayWords.minutes(it) }
        if (t.any { it == null }) { _state.update { it.copy(error = "Enter the times as hours and minutes, such as 07:30.") }; return }
        run { b, g ->
            val updated = b.saveWake(g, s.id, request(s, (s.kindDays ?: emptyMap()) + (kind to WakeDay(t[0]!!, t[1]!!, t[2]!!))))
            _state.update { it.copy(schedules = it.schedules.map { x -> if (x.id == s.id) updated else x }, draft = it.draft - "${s.id}|$kind", note = "Saved.") }
        }
    }
    fun clearTimes(s: WakeSchedule, kind: String) = run { b, g ->
        val updated = b.saveWake(g, s.id, request(s, (s.kindDays ?: emptyMap()) - kind))
        _state.update { it.copy(schedules = it.schedules.map { x -> if (x.id == s.id) updated else x }, draft = it.draft - "${s.id}|$kind", note = "Saved.") }
    }
    fun pickTimeline(subject: String, kind: String, timelineId: String) = run { b, g ->
        val mine = _state.value.followed[subject] ?: emptyMap()
        val was = mine[kind]
        if (was != null && was != timelineId) b.assignKinds(g, was, subject, mine.filter { (k, t) -> t == was && k != kind }.keys.toList())
        if (timelineId.isNotEmpty()) b.assignKinds(g, timelineId, subject, mine.filter { (k, t) -> t == timelineId && k != kind }.keys.toList() + kind)
        val next = if (timelineId.isNotEmpty()) mine + (kind to timelineId) else mine - kind
        _state.update { it.copy(followed = it.followed + (subject to next), note = "Saved.") }
    }

    fun choosePerson(who: String) { _state.update { it.copy(who = who, preview = null) }; run { b, g -> reloadPerson(b, g) } }
    fun chooseKind(id: String) = _state.update { it.copy(kindId = id, preview = null) }
    fun toggleDay(i: Int) = _state.update { it.copy(weekdays = if (i in it.weekdays) it.weekdays - i else it.weekdays + i, preview = null) }
    fun from(v: String) = _state.update { it.copy(from = v, preview = null) }
    fun to(v: String) = _state.update { it.copy(to = v, preview = null) }
    fun above(on: Boolean) = _state.update { it.copy(aboveRules = on, preview = null) }
    fun newName(v: String) = _state.update { it.copy(newName = v.take(60)) }
    fun newColor(v: String) = _state.update { it.copy(newColor = v.take(7)) }
    fun newHandover(on: Boolean) = _state.update { it.copy(newHandover = on) }
    fun typePacking(id: String, v: String) = _state.update { it.copy(packing = it.packing + (id to v.take(500))) }
    fun toggleHandover(p: org.famlogic.core.api.models.DayProfile) = run { b, g ->
        b.saveKind(g, p, handover = p.handover != true)
        val kinds = b.kinds(g)
        _state.update { it.copy(kinds = kinds) }
    }
    fun savePacking(p: org.famlogic.core.api.models.DayProfile) = run { b, g ->
        b.saveKind(g, p, packing = (_state.value.packing[p.id] ?: p.packing.orEmpty()).trim())
        val kinds = b.kinds(g)
        _state.update { it.copy(kinds = kinds, packing = it.packing - p.id) }
    }

    private fun ruleBody(s: DayState) = DayRuleRequest(s.kindId, subject = s.who.takeIf { !forGroup(s) }, group = true.takeIf { forGroup(s) }, weekdays = s.weekdays.sorted(), from = s.from.ifEmpty { null }, to = s.to.ifEmpty { null })
    private fun overrideBody(s: DayState) = DayOverrideRequest(s.kindId, s.from, s.to.ifEmpty { s.from }, subject = s.who.takeIf { !forGroup(s) }, group = true.takeIf { forGroup(s) })

    fun look() {
        val s = _state.value
        if (!ready(s)) return
        run { b, g ->
            val p = b.preview(g, DayPreviewRequest(subject = subject(s), from = today().toString(), days = 14, group = forGroup(s), rule = if (s.aboveRules) null else ruleBody(s), `override` = if (s.aboveRules) overrideBody(s) else null))
            _state.update { it.copy(preview = p) }
        }
    }

    fun save() {
        val s = _state.value
        if (!ready(s)) return
        run { b, g -> if (s.aboveRules) b.addOverride(g, overrideBody(s)) else b.addRule(g, ruleBody(s)); _state.update { it.copy(preview = null) }; reloadPerson(b, g) }
    }

    fun remove(id: String) = run { b, g -> b.remove(g, id); reloadPerson(b, g) }

    fun addKind() {
        val s = _state.value
        if (s.newName.isBlank()) return
        run { b, g ->
            b.makeKind(g, s.newName.trim(), s.newColor, s.newHandover)
            val kinds = b.kinds(g)
            _state.update { it.copy(newName = "", newHandover = false, kinds = kinds, kindId = it.kindId.ifEmpty { kinds.profiles.firstOrNull()?.id ?: "" }) }
        }
    }

    fun retire(id: String) = run { b, g ->
        b.retireKind(g, id)
        val kinds = b.kinds(g)
        _state.update { it.copy(kinds = kinds, kindId = if (it.kindId == id) kinds.profiles.firstOrNull()?.id ?: "" else it.kindId) }
        reloadPerson(b, g)
    }
}

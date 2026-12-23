package org.famlogic.core.dayprofiles

import java.io.IOException
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.DayprofilesApi
import org.famlogic.core.api.apis.GroupsApi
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
    suspend fun makeKind(groupId: String, name: String, color: String): Unit = error("no server")
    suspend fun retireKind(groupId: String, kindId: String): Unit = error("no server")
}

object NoDayProfilesBackend : DayProfilesBackend

class ApiDayProfilesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : DayProfilesBackend {
    private val api = DayprofilesApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun kinds(groupId: String) = guarded { api.listDayProfiles(groupId) }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun assignments(groupId: String, subject: String) = guarded { api.listDayAssignments(groupId, subject) }
    override suspend fun days(groupId: String, subject: String, from: String, days: Int) = guarded { api.dayProfileDays(groupId, from, subject, days).days }
    override suspend fun preview(groupId: String, request: DayPreviewRequest) = guarded { api.previewDayChange(groupId, request) }
    override suspend fun addRule(groupId: String, request: DayRuleRequest) { guarded { api.addDayRule(groupId, request) } }
    override suspend fun addOverride(groupId: String, request: DayOverrideRequest) { guarded { api.addDayOverride(groupId, request) } }
    override suspend fun remove(groupId: String, assignmentId: String) { guarded { api.removeDayAssignment(groupId, assignmentId) } }
    override suspend fun makeKind(groupId: String, name: String, color: String) { guarded { api.createDayProfile(groupId, DayProfileRequest(name, color)) } }
    override suspend fun retireKind(groupId: String, kindId: String) { guarded { api.retireDayProfile(groupId, kindId) } }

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
    val busy: Boolean = false,
    val error: String = "",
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
        _state.update { it.copy(loaded = true) }
    }

    fun choosePerson(who: String) { _state.update { it.copy(who = who, preview = null) }; run { b, g -> reloadPerson(b, g) } }
    fun chooseKind(id: String) = _state.update { it.copy(kindId = id, preview = null) }
    fun toggleDay(i: Int) = _state.update { it.copy(weekdays = if (i in it.weekdays) it.weekdays - i else it.weekdays + i, preview = null) }
    fun from(v: String) = _state.update { it.copy(from = v, preview = null) }
    fun to(v: String) = _state.update { it.copy(to = v, preview = null) }
    fun above(on: Boolean) = _state.update { it.copy(aboveRules = on, preview = null) }
    fun newName(v: String) = _state.update { it.copy(newName = v.take(60)) }
    fun newColor(v: String) = _state.update { it.copy(newColor = v.take(7)) }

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
            b.makeKind(g, s.newName.trim(), s.newColor)
            val kinds = b.kinds(g)
            _state.update { it.copy(newName = "", kinds = kinds, kindId = it.kindId.ifEmpty { kinds.profiles.firstOrNull()?.id ?: "" }) }
        }
    }

    fun retire(id: String) = run { b, g ->
        b.retireKind(g, id)
        val kinds = b.kinds(g)
        _state.update { it.copy(kinds = kinds, kindId = if (it.kindId == id) kinds.profiles.firstOrNull()?.id ?: "" else it.kindId) }
        reloadPerson(b, g)
    }
}

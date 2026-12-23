package org.famlogic.core.screentime

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.LauncherApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AnswerLauncherRequest
import org.famlogic.core.api.models.LauncherAppRule
import org.famlogic.core.api.models.LauncherBedtime
import org.famlogic.core.api.models.LauncherCondition
import org.famlogic.core.api.models.LauncherConditions
import org.famlogic.core.api.models.LauncherDevice
import org.famlogic.core.api.models.LauncherGrantRequest
import org.famlogic.core.api.models.LauncherPolicy
import org.famlogic.core.api.models.LauncherPolicyView
import org.famlogic.core.api.models.LauncherRequest
import org.famlogic.core.api.models.LauncherSchool
import org.famlogic.core.api.models.SaveLauncherDeviceRequest
import org.famlogic.core.api.models.SaveLauncherPolicyRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What Screen time needs from the server. The server checks every save and decides every answer. */
interface ScreenTimeBackend {
    suspend fun devices(groupId: String): List<LauncherDevice>
    suspend fun requests(groupId: String): List<LauncherRequest>
    suspend fun members(groupId: String): Map<String, String>
    suspend fun saveDevice(groupId: String, id: String?, d: DeviceDraft): LauncherDevice
    suspend fun policy(groupId: String, deviceId: String): LauncherPolicyView
    suspend fun savePolicy(groupId: String, deviceId: String, version: Long, policy: LauncherPolicy)
    suspend fun grant(groupId: String, deviceId: String, g: GrantDraft)
    suspend fun revoke(groupId: String, deviceId: String)
    suspend fun retire(groupId: String, deviceId: String)
    suspend fun answer(groupId: String, requestId: String, approve: Boolean)
}

object NoScreenTimeBackend : ScreenTimeBackend {
    private fun none(): Nothing = error("no server")
    override suspend fun devices(groupId: String): List<LauncherDevice> = emptyList()
    override suspend fun requests(groupId: String): List<LauncherRequest> = emptyList()
    override suspend fun members(groupId: String): Map<String, String> = emptyMap()
    override suspend fun saveDevice(groupId: String, id: String?, d: DeviceDraft) = none()
    override suspend fun policy(groupId: String, deviceId: String) = none()
    override suspend fun savePolicy(groupId: String, deviceId: String, version: Long, policy: LauncherPolicy) = none()
    override suspend fun grant(groupId: String, deviceId: String, g: GrantDraft) = none()
    override suspend fun revoke(groupId: String, deviceId: String) = none()
    override suspend fun retire(groupId: String, deviceId: String) = none()
    override suspend fun answer(groupId: String, requestId: String, approve: Boolean) = none()
}

class ApiScreenTimeBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ScreenTimeBackend {
    private val api = LauncherApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)

    override suspend fun devices(groupId: String) = guarded { api.listLauncherDevices(groupId).devices }
    override suspend fun requests(groupId: String) = guarded { api.listLauncherRequests(groupId).requests.filter { it.decided.isNullOrEmpty() } }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun saveDevice(groupId: String, id: String?, d: DeviceDraft) = guarded {
        val body = SaveLauncherDeviceRequest(d.name.trim(), d.mode, d.managed, d.zone, d.level, d.subjectId.ifEmpty { null })
        if (id == null) api.createLauncherDevice(groupId, body) else api.updateLauncherDevice(groupId, id, body)
    }
    override suspend fun policy(groupId: String, deviceId: String) = guarded { api.getLauncherPolicy(groupId, deviceId) }
    override suspend fun savePolicy(groupId: String, deviceId: String, version: Long, policy: LauncherPolicy) { guarded { api.saveLauncherPolicy(groupId, deviceId, SaveLauncherPolicyRequest(version, policy)) } }
    override suspend fun grant(groupId: String, deviceId: String, g: GrantDraft) {
        guarded {
            api.grantLauncherAccess(
                groupId, deviceId,
                if (g.kind == "extra_time") LauncherGrantRequest(g.kind, minutes = g.minutes)
                else LauncherGrantRequest(g.kind, app = g.app.trim(), forMinutes = if (g.kind == "temporary") g.forMinutes else null),
            )
        }
    }
    override suspend fun revoke(groupId: String, deviceId: String) { guarded { api.revokeLauncherAccess(groupId, deviceId) } }
    override suspend fun retire(groupId: String, deviceId: String) { guarded { api.retireLauncherDevice(groupId, deviceId) } }
    override suspend fun answer(groupId: String, requestId: String, approve: Boolean) { guarded { api.answerLauncherRequest(groupId, requestId, AnswerLauncherRequest(approve)) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class DeviceDraft(val name: String = "", val subjectId: String = "", val mode: String = "standard", val managed: Boolean = true, val zone: String = "UTC", val level: String = "launch")
data class GrantDraft(val kind: String = "temporary", val app: String = "", val minutes: Int = 15, val forMinutes: Int = 60)

/**
 * One app rule while it is being edited. Set-time windows are kept as they are (the web does not edit them either);
 * the conditions that must hold for the app to open are edited here, as on the web.
 */
data class AppDraft(
    val app: String = "",
    val label: String = "",
    val access: String = "allowed",
    val dailyMinutes: String = "",
    val original: LauncherAppRule? = null,
    val mode: String = "all",
    val conditions: List<LauncherCondition> = emptyList(),
)

/** The rules of one device while they are being edited; times are typed as 21:00. */
data class RulesDraft(
    val deviceId: String,
    val name: String,
    val version: Long,
    val default: String,
    val dailyMinutes: String,
    val essentials: String,
    val bedEnabled: Boolean,
    val bedStart: String,
    val bedEnd: String,
    val windDown: String,
    val schoolEnabled: Boolean,
    val schoolDays: Set<Int>,
    val schoolStart: String,
    val schoolEnd: String,
    val schoolAllow: String,
    val apps: List<AppDraft>,
    val error: String = "",
)

/** The same plain words as the web (web/src/launcher/words.ts). */
object ScreenTimeWords {
    val levels = listOf(
        Triple("hide", "Hide shortcuts", "FamLogic hides closed apps. A child can still open one another way."),
        Triple("launch", "Block launches through FamLogic", "Closed apps will not open from FamLogic. They can still open from elsewhere on the phone."),
        Triple("device", "Held by the phone", "The phone itself stops closed apps. This needs the device set up for it."),
    )
    fun levelLabel(id: String) = levels.firstOrNull { it.first == id }?.second.orEmpty()
    fun levelSays(id: String) = levels.firstOrNull { it.first == id }?.third.orEmpty()

    val modes = listOf("standard" to "Standard", "easy" to "Easy Viewing", "car" to "Car")
    fun modeLabel(id: String) = modes.firstOrNull { it.first == id }?.second.orEmpty()

    val access = listOf("allowed" to "Allowed", "blocked" to "Blocked", "approval" to "Needs a guardian to approve")
    fun accessWord(id: String) = access.firstOrNull { it.first == id }?.second ?: id
    val weekdays = listOf("Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday")

    fun conditionWords(r: LauncherAppRule): String {
        val items = r.conditions?.items.orEmpty()
        if (items.isEmpty()) return ""
        val parts = items.map { c ->
            when (c.kind) {
                "timeline_block" -> if (!c.label.isNullOrEmpty()) "it is the ${c.label} part of the day" else "it is inside a block of the day"
                "wake" -> "the Wake Up Clock says " + when (c.state) { "up" -> "time to get up"; "nearly" -> "nearly time"; else -> "stay in bed" }
                else -> (if (!c.respId.isNullOrEmpty()) "that " else "every ") + (c.respKind ?: "job") + " due today is done"
            }
        }
        return "Opens when " + parts.joinToString(if (r.conditions?.mode == "any") ", or when " else ", and when ")
    }

    fun ruleWords(r: LauncherAppRule): String {
        val bits = mutableListOf(accessWord(r.access))
        r.dailyMinutes?.takeIf { it > 0 }?.let { bits += "$it minutes a day" }
        if (!r.windows.isNullOrEmpty()) bits += "only in set times"
        conditionWords(r).takeIf { it.isNotEmpty() }?.let { bits += it }
        return bits.joinToString(", ")
    }

    fun requestWords(r: LauncherRequest) =
        if (r.kind == "time") "more time" + (r.minutes?.takeIf { it > 0 }?.let { ": $it minutes" } ?: "") else "to open " + (r.label?.takeIf { it.isNotEmpty() } ?: r.app?.takeIf { it.isNotEmpty() } ?: "an app")

    /** 21:00 from minutes since midnight. */
    fun hhmm(m: Int) = "%02d:%02d".format(m / 60, m % 60)

    /** Minutes since midnight from 21:00, or -1 when it is not a time. */
    fun minutes(t: String): Int {
        val m = Regex("^([01]?\\d|2[0-3]):([0-5]\\d)$").matchEntire(t.trim()) ?: return -1
        return m.groupValues[1].toInt() * 60 + m.groupValues[2].toInt()
    }

    /** The three kinds of condition, in the web's words. */
    val conditionKinds = kotlin.collections.listOf("responsibility" to "Jobs are done", "timeline_block" to "It is a part of the day", "wake" to "The Wake Up Clock says")
    val jobKinds = kotlin.collections.listOf("routine" to "Routines", "chore" to "Chores", "task" to "Tasks", "checklist" to "Checklists")
    val wakeStates = kotlin.collections.listOf("up" to "Time to get up", "nearly" to "Nearly time", "stay" to "Stay in bed")

    /** A new condition of a kind, with only the fields that kind uses. */
    fun conditionOf(kind: String) = when (kind) {
        "timeline_block" -> LauncherCondition("timeline_block", label = "")
        "wake" -> LauncherCondition("wake", state = "up")
        else -> LauncherCondition("responsibility", respKind = "routine")
    }

    fun listOf(text: String) = text.split('\n', ',').map { it.trim() }.filter { it.isNotEmpty() }

    fun draftOf(name: String, v: LauncherPolicyView): RulesDraft {
        val p = v.policy
        return RulesDraft(
            deviceId = v.deviceId, name = name, version = v.version, default = p.default,
            dailyMinutes = p.dailyMinutes?.takeIf { it > 0 }?.toString().orEmpty(), essentials = p.essentials.orEmpty().joinToString(", "),
            bedEnabled = p.bedtime.enabled, bedStart = hhmm(p.bedtime.start), bedEnd = hhmm(p.bedtime.end), windDown = p.bedtime.windDownMinutes.toString(),
            schoolEnabled = p.school.enabled, schoolDays = p.school.days.toSet(), schoolStart = hhmm(p.school.start), schoolEnd = hhmm(p.school.end),
            schoolAllow = p.school.allowApps.orEmpty().joinToString(", "),
            apps = p.apps.map { AppDraft(it.app, it.label.orEmpty(), it.access, it.dailyMinutes?.takeIf { m -> m > 0 }?.toString().orEmpty(), it, it.conditions?.mode ?: "all", it.conditions?.items.orEmpty()) },
        )
    }

    /** The policy to save, or null with an error on the draft when a time is not a time. Blank rows and zero limits are dropped. */
    fun policyOf(d: RulesDraft): Pair<LauncherPolicy?, String> {
        val bs = minutes(d.bedStart); val be = minutes(d.bedEnd); val ss = minutes(d.schoolStart); val se = minutes(d.schoolEnd)
        if (listOf(bs, be, ss, se).any { it < 0 }) return null to "Enter times like 21:00."
        val apps = d.apps.filter { it.app.isNotBlank() }.map { a ->
            (a.original ?: LauncherAppRule(a.app.trim(), a.access)).copy(
                app = a.app.trim(), label = a.label.trim().ifEmpty { null }, access = a.access, dailyMinutes = a.dailyMinutes.toIntOrNull()?.takeIf { it > 0 },
                conditions = a.conditions.takeIf { it.isNotEmpty() }?.let { LauncherConditions(a.mode, it) },
            )
        }
        return LauncherPolicy(
            default = d.default, apps = apps,
            bedtime = LauncherBedtime(d.bedEnabled, bs, be, (d.windDown.toIntOrNull() ?: 0).coerceIn(0, 180)),
            school = LauncherSchool(d.schoolEnabled, d.schoolDays.sorted(), ss, se, listOf(d.schoolAllow)),
            essentials = listOf(d.essentials), dailyMinutes = d.dailyMinutes.toIntOrNull()?.coerceIn(0, 1440) ?: 0,
        ) to ""
    }
}

data class ScreenTimeState(
    val devices: List<LauncherDevice> = emptyList(),
    val requests: List<LauncherRequest> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val loaded: Boolean = false,
    val error: String = "",
    val busy: String = "",
    val device: Pair<String?, DeviceDraft>? = null,
    val rules: RulesDraft? = null,
    val granting: Pair<LauncherDevice, GrantDraft>? = null,
) {
    fun who(id: String?) = names[id] ?: "Someone"
}

class ScreenTimeModel(
    private val backend: () -> ScreenTimeBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val zone: () -> String = { java.util.TimeZone.getDefault().id },
) {
    private val _state = MutableStateFlow(ScreenTimeState())
    val state: StateFlow<ScreenTimeState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = ScreenTimeState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = ScreenTimeState() }

    private suspend fun load() {
        val g = groupId ?: return
        val b = backend() ?: return
        try {
            val d = b.devices(g)
            val r = runCatching { b.requests(g) }.getOrDefault(emptyList())
            val m = runCatching { b.members(g) }.getOrDefault(_state.value.names)
            _state.update { it.copy(devices = d, requests = r, names = m, loaded = true, error = "") }
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            _state.update { it.copy(loaded = true, error = p.message ?: "Could not load Screen time.") }
        }
    }

    private fun act(key: String, fallback: String, then: (ScreenTimeState) -> ScreenTimeState = { it }, call: suspend (ScreenTimeBackend, String) -> Unit) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            _state.update { it.copy(busy = key) }
            try {
                call(b, g)
                _state.update { then(it.copy(error = "")) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: fallback) }
            } finally {
                _state.update { it.copy(busy = "") }
                load()
            }
        }
    }

    fun answer(r: LauncherRequest, approve: Boolean) = act((if (approve) "ok" else "no") + r.id, "Could not answer that.") { b, g -> b.answer(g, r.id, approve) }
    fun takeBack(d: LauncherDevice) = act("rv" + d.id, "Could not take back the approvals.") { b, g -> b.revoke(g, d.id) }
    fun remove(d: LauncherDevice) = act("rd" + d.id, "Could not remove the device.") { b, g -> b.retire(g, d.id) }

    // A device
    fun newDevice() = _state.update { it.copy(device = null to DeviceDraft(zone = zone())) }
    fun editDevice(d: LauncherDevice) = _state.update { it.copy(device = d.id to DeviceDraft(d.name, d.subjectId.orEmpty(), d.mode, d.managed, d.zone, d.level)) }
    fun typeDevice(d: DeviceDraft) = _state.update { s -> s.copy(device = s.device?.copy(second = d)) }
    fun cancelDevice() = _state.update { it.copy(device = null) }
    fun saveDevice() {
        val (id, d) = _state.value.device ?: return
        if (d.name.isBlank()) return
        act("device", "Could not save the device.", then = { it.copy(device = null) }) { b, g -> b.saveDevice(g, id, d) }
    }

    // Rules
    fun openRules(d: LauncherDevice) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                _state.update { it.copy(rules = ScreenTimeWords.draftOf(d.name, b.policy(g, d.id)), error = "") }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: "Could not open the rules.") }
            }
        }
    }
    fun editRules(r: RulesDraft) = _state.update { it.copy(rules = r.copy(error = "")) }
    fun cancelRules() = _state.update { it.copy(rules = null) }
    fun saveRules() {
        val d = _state.value.rules ?: return
        val g = groupId ?: return
        val (policy, err) = ScreenTimeWords.policyOf(d)
        if (policy == null) { _state.update { it.copy(rules = d.copy(error = err)) }; return }
        scope.launch {
            val b = backend() ?: return@launch
            _state.update { it.copy(busy = "rules") }
            try {
                b.savePolicy(g, d.deviceId, d.version, policy)
                _state.update { it.copy(rules = null) }
                load()
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                val text = (p.message ?: "Could not save the rules.") + if (p.conflict) " Close this and open the rules again." else ""
                _state.update { it.copy(rules = it.rules?.copy(error = text)) }
            } finally {
                _state.update { it.copy(busy = "") }
            }
        }
    }

    // Extra access
    fun startGrant(d: LauncherDevice) = _state.update { it.copy(granting = d to GrantDraft()) }
    fun editGrant(g: GrantDraft) = _state.update { s -> s.copy(granting = s.granting?.copy(second = g)) }
    fun cancelGrant() = _state.update { it.copy(granting = null) }
    fun giveAccess() {
        val (d, g) = _state.value.granting ?: return
        if (g.kind != "extra_time" && g.app.isBlank()) return
        act("grant", "Could not give access.", then = { it.copy(granting = null) }) { b, gid -> b.grant(gid, d.id, g) }
    }
}

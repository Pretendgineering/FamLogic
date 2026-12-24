package org.famlogic.core.launcher

import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.LauncherApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AskLauncherRequest
import org.famlogic.core.api.models.LauncherEvaluateRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** One app installed on the device. */
data class AppInfo(val id: String, val label: String)

/** What the device can enforce, in the words every screen uses (spec 06AZ: show the effective level). */
object EnforcementLevel {
    fun title(level: String) = when (level) {
        "device" -> "Enforced by this device"
        "launch" -> "Enforced through FamLogic"
        else -> "Hidden in FamLogic only"
    }

    fun explain(level: String) = when (level) {
        "device" -> "This device's system also stops these apps from running."
        "launch" -> "FamLogic will not open these apps from the home screen, the app list, search, folders or recent apps. It cannot close an app that is already running, and an app opened another way is not stopped."
        else -> "FamLogic only hides these apps' shortcuts. They can still be opened another way."
    }
}

/** A device the signed-in person may choose as "this one". */
data class DeviceInfo(val id: String, val groupId: String, val name: String, val managed: Boolean)

/** The last answer from the server, kept so the rules still hold with no connection (04D). */
data class Snapshot(
    val groupId: String,
    val deviceId: String,
    val deviceName: String,
    val managed: Boolean,
    val zone: String,
    val level: String,
    val policy: Policy,
    val policyVersion: Long,
    val facts: Facts,
    val grants: List<Grant>,
    val used: Map<String, Int>,
    val usedTotal: Int,
    val takenAt: Instant,
)

interface LauncherBackend {
    suspend fun devices(groupId: String): List<DeviceInfo>
    suspend fun evaluate(groupId: String, deviceId: String, apps: List<String>, usage: Map<String, Int>): Snapshot
    suspend fun ask(groupId: String, deviceId: String, kind: String, app: String, label: String, minutes: Int)

    /** The people a grown-up may add a tablet for (membership id and name). */
    suspend fun people(groupId: String): List<Pair<String, String>> = emptyList()

    /** Registers this tablet as a managed device for a child. Needs the right to create shared Screen time records; the server decides. */
    suspend fun register(groupId: String, name: String, subjectId: String, zone: String): DeviceInfo = throw ShellProblem("This is not available here.")
}

/** Keeps the snapshot and the chosen device on the device. */
interface LauncherStore {
    fun load(): Snapshot?
    fun save(s: Snapshot)
    fun chosen(): Pair<String, String>?
    fun choose(groupId: String, deviceId: String)
    fun clear()
}

class MemoryLauncherStore : LauncherStore {
    private var snap: Snapshot? = null
    private var pick: Pair<String, String>? = null
    override fun load() = snap
    override fun save(s: Snapshot) { snap = s }
    override fun chosen() = pick
    override fun choose(groupId: String, deviceId: String) { pick = groupId to deviceId }
    override fun clear() { snap = null; pick = null }
}

class ApiLauncherBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : LauncherBackend {
    private val api = LauncherApi(baseUrl, client)
    private val groups = org.famlogic.core.api.apis.GroupsApi(baseUrl, client)

    override suspend fun people(groupId: String) = guarded { groups.listMembers(groupId).members.map { it.membershipId to it.displayName } }

    override suspend fun register(groupId: String, name: String, subjectId: String, zone: String) = guarded {
        val d = api.createLauncherDevice(groupId, org.famlogic.core.api.models.SaveLauncherDeviceRequest(name = name, mode = "standard", managed = true, zone = zone, level = "launch", subjectId = subjectId))
        DeviceInfo(d.id, groupId, d.name, d.managed)
    }

    override suspend fun devices(groupId: String) = guarded { api.listLauncherDevices(groupId).devices.map { DeviceInfo(it.id, groupId, it.name, it.managed) } }

    override suspend fun evaluate(groupId: String, deviceId: String, apps: List<String>, usage: Map<String, Int>) = guarded {
        val e = api.evaluateLauncherDevice(groupId, deviceId, LauncherEvaluateRequest(apps, usage))
        Snapshot(
            groupId, deviceId, e.device.name, e.device.managed, e.device.zone, e.level,
            Policy(
                e.policy.policy.default, e.policy.policy.essentials.orEmpty(),
                e.policy.policy.apps.map { r ->
                    AppRule(
                        r.app, r.label.orEmpty(), r.access,
                        r.windows.orEmpty().map { Window(it.days, it.start, it.end) }, r.dailyMinutes ?: 0,
                        r.conditions?.let { c -> Conditions(c.mode, c.items.map { Condition(it.kind, it.label.orEmpty(), it.state.orEmpty(), it.respKind.orEmpty(), it.respId.orEmpty()) }) },
                        r.place?.value.orEmpty(),
                    )
                },
                e.policy.policy.bedtime.let { Bedtime(it.enabled, it.start, it.end, it.windDownMinutes) },
                e.policy.policy.school.let { School(it.enabled, it.days, it.start, it.end, it.allowApps.orEmpty()) },
                e.policy.policy.dailyMinutes ?: 0,
                e.policy.policy.day?.let { d ->
                    DayRules(
                        d.date,
                        BaseRules(
                            d.base.bedtime.let { Bedtime(it.enabled, it.start, it.end, it.windDownMinutes) },
                            d.base.school.let { School(it.enabled, it.days, it.start, it.end, it.allowApps.orEmpty()) },
                            d.base.dailyMinutes ?: 0,
                        ),
                    )
                },
            ),
            e.policy.version,
            Facts(
                e.facts.blockLabel?.let { BlockFact(it) }, e.facts.timelineKnown, e.facts.wake.orEmpty(),
                e.facts.resps.map { Resp(it.kind, it.id, it.title, it.done) }, e.facts.respsKnown,
            ),
            e.grants.map { Grant(it.kind, it.app.orEmpty(), it.minutes ?: 0, it.until.orEmpty()) },
            e.used, e.usedTotal, e.at.toInstant(),
        )
    }

    override suspend fun ask(groupId: String, deviceId: String, kind: String, app: String, label: String, minutes: Int) {
        guarded { api.askLauncher(groupId, deviceId, AskLauncherRequest(kind, app.ifEmpty { null }, label.ifEmpty { null }, minutes.takeIf { it > 0 })) }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. The last rules stay in force.", offline = true)
    }
}

data class LauncherState(
    val chosen: Boolean = false,
    val choices: List<DeviceInfo> = emptyList(),
    val apps: List<AppInfo> = emptyList(),
    val snapshot: Snapshot? = null,
    val decisions: Map<String, Decision> = emptyMap(),
    val global: GlobalState = GlobalState(),
    /** True when the last refresh failed and the rules shown are the last ones the server sent. */
    val stale: Boolean = false,
    val error: String = "",
    val asked: Set<String> = emptySet(),
    /** The people a grown-up can add this tablet for, and whether adding is under way. */
    val people: List<Pair<String, String>> = emptyList(),
    val adding: Boolean = false,
)

/**
 * The Launcher's brain. Every way of opening an app (home tiles, favourites, the app list, search, folders and
 * recent apps) asks [gate] and nothing else, so a restriction cannot be skipped by using a different door.
 */
class LauncherModel(
    private val backend: () -> LauncherBackend?,
    private val store: LauncherStore,
    private val scope: CoroutineScope,
    private val now: () -> Instant = { Instant.now() },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(LauncherState())
    val state: StateFlow<LauncherState> = _state
    private val localUsage = HashMap<String, Int>()
    private var usageDay = ""

    /** Minutes counted on this device today; a new local day starts from nothing. */
    private fun localDay(): Map<String, Int> {
        val snap = _state.value.snapshot
        val day = now().atZone(ZoneId.of(snap?.zone ?: "UTC")).toLocalDate().toString()
        if (day != usageDay) { usageDay = day; localUsage.clear() }
        return localUsage
    }

    init {
        val s = store.load()
        if (s != null) _state.value = recompute(LauncherState(chosen = true, snapshot = s, stale = true))
    }

    /** Lists the devices this person may pick as "this one". */
    fun chooseFrom(groupId: String) {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.devices(groupId)
                _state.update { it.copy(choices = list, error = "") }
            } catch (e: ShellProblem) { problem(e) }
        }
    }

    /** Loads who a tablet can be added for; a person who may not add one simply sees none. */
    fun loadPeople(groupId: String) {
        scope.launch {
            val b = backend() ?: return@launch
            try { _state.update { it.copy(people = b.people(groupId)) } } catch (e: ShellProblem) { /* the list is optional */ }
        }
    }

    /**
     * A signed-in grown-up adds this tablet for a child. The tablet is NOT chosen here: the grown-up is signed out
     * of it next (see [DeviceSetup.signOutPhase]) and the child signs in as themselves and picks it from the list,
     * so the child is never left in the grown-up's account. [before] runs first so the hand-over can be remembered
     * if the app closes part-way; [after] runs once the server has the device. The server decides who may; a
     * refusal is shown in its own words and nothing changes.
     */
    fun addThisDevice(groupId: String, name: String, subjectId: String, zone: String, before: () -> Unit = {}, after: () -> Unit = {}, failed: () -> Unit = {}) {
        if (name.isBlank() || subjectId.isEmpty()) { _state.update { it.copy(error = "Choose whose tablet this is and give it a name.") }; return }
        _state.update { it.copy(adding = true, error = "") }
        scope.launch {
            val b = backend()
            if (b == null) { _state.update { it.copy(adding = false) }; return@launch }
            before()
            try {
                b.register(groupId, name.trim(), subjectId, zone)
                _state.update { it.copy(adding = false) }
                after()
            } catch (e: ShellProblem) {
                _state.update { it.copy(adding = false) }
                failed()
                problem(e)
            }
        }
    }

    fun choose(d: DeviceInfo, apps: List<AppInfo>) {
        store.choose(d.groupId, d.id)
        _state.update { it.copy(chosen = true) }
        refresh(apps)
    }

    /** Asks the server for the current rules and facts, reporting the minutes used here. */
    fun refresh(apps: List<AppInfo>) {
        _state.update { it.copy(apps = apps) }
        val pick = store.chosen() ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val snap = b.evaluate(pick.first, pick.second, apps.map { it.id }, localDay().toMap())
                store.save(snap)
                _state.update { recompute(it.copy(snapshot = snap, stale = false, error = "", apps = apps)) }
            } catch (e: ShellProblem) {
                forgetAsked()
                _state.update { recompute(it.copy(stale = it.snapshot != null)) }
                problem(e)
            }
        }
    }

    /** Re-works every decision from the held rules and facts and the clock, with no server. Call about each minute. */
    fun tick() {
        _state.update { recompute(it) }
        refreshIfNewDay()
    }

    private var askedForDay = ""

    /**
     * The rules held were made for a local date. Once this device's own date moves on, whether at midnight, after a
     * time-zone or clock change, or after a restart, ask for the new day's rules, whichever way they differ: a
     * stricter day must arrive as surely as a looser one. Until they do, the rules for the old date fall back to the
     * usual ones (see [Policy.forDate]). Asks once for each date until an answer comes, then again on the next call
     * after a failure, so coming back online is enough to catch up.
     */
    fun refreshIfNewDay() {
        val s = _state.value
        val snap = s.snapshot ?: return
        if (store.chosen() == null) return
        val today = now().atZone(ZoneId.of(snap.zone)).toLocalDate().toString()
        val held = snap.takenAt.atZone(ZoneId.of(snap.zone)).toLocalDate().toString()
        val ruleDate = snap.policy.day?.date ?: held
        if ((held == today && ruleDate == today) || askedForDay == today) return
        askedForDay = today
        refresh(s.apps)
    }

    /** A failed ask is tried again at the next call. */
    private fun forgetAsked() { askedForDay = "" }

    /** Adds whole minutes spent in an app on this device today. */
    fun used(app: String, minutes: Int) {
        if (minutes <= 0) return
        val today = localDay()
        localUsage[app] = (today[app] ?: 0) + minutes
        _state.update { recompute(it) }
    }

    private fun recompute(s: LauncherState): LauncherState {
        val snap = s.snapshot ?: return s
        if (!snap.managed) return s.copy(decisions = emptyMap(), global = GlobalState())
        // This device counts the day's minutes itself and reports the running total, so the server keeps
        // the larger of the two. Taking the larger here means a minute is never counted twice.
        val used = HashMap(snap.used)
        for ((app, m) in localDay()) used[app] = maxOf(used[app] ?: 0, m)
        val total = maxOf(snap.usedTotal, used.filterKeys { !AccessRules.isEssential(snap.policy, it) }.values.sum())
        val inputs = Inputs(now(), ZoneId.of(snap.zone), snap.facts, used, total, snap.grants)
        val decisions = s.apps.associate { it.id to AccessRules.decide(snap.policy, it.id, inputs) }
        return s.copy(decisions = decisions, global = AccessRules.globalState(snap.policy, inputs))
    }

    /** The one question every door asks. An app the device has not been told about is checked on the spot. */
    fun gate(app: String): Decision {
        val s = _state.value
        val snap = s.snapshot ?: return Decision(app, allowed = true)
        if (!snap.managed) return Decision(app, allowed = true)
        return s.decisions[app] ?: AccessRules.decide(
            snap.policy, app,
            Inputs(now(), ZoneId.of(snap.zone), snap.facts, snap.used, snap.usedTotal, snap.grants),
        )
    }

    /** The effective level to show beside any restriction. */
    val level: String get() = _state.value.snapshot?.level ?: "launch"

    fun ask(app: AppInfo) = request("app", app.id, app.label, 0)
    fun askTime(minutes: Int) = request("time", "", "", minutes)

    private fun request(kind: String, app: String, label: String, minutes: Int) {
        val pick = store.chosen() ?: return
        val key = if (kind == "app") app else "time"
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.ask(pick.first, pick.second, kind, app, label, minutes)
                _state.update { it.copy(asked = it.asked + key, error = "") }
            } catch (e: ShellProblem) { problem(e) }
        }
    }

    private fun problem(e: ShellProblem) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: "That did not work.") }
    }

    fun reset() { store.clear(); localUsage.clear(); _state.value = LauncherState() }
}

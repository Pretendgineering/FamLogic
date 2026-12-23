package org.famlogic.core.safety

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.SafetyApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SafetyAlert
import org.famlogic.core.api.models.SafetyCheckIn
import org.famlogic.core.api.models.SafetyCheckInRequest
import org.famlogic.core.api.models.SafetyContact
import org.famlogic.core.api.models.SafetyContactInput
import org.famlogic.core.api.models.SafetyContactsRequest
import org.famlogic.core.api.models.SafetyPlan
import org.famlogic.core.api.models.SafetyPlanRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/**
 * Safety: check in, who I tell, and arrival windows. Sent and seen are shown apart: sent means handed to the notification
 * outbox, never delivered or seen. Practice sends nothing. This does not contact emergency services, and the screen says so.
 */
interface SafetyBackend {
    suspend fun members(groupId: String): List<Member> = emptyList()
    suspend fun contacts(groupId: String): List<SafetyContact> = emptyList()
    suspend fun alerts(groupId: String): List<SafetyAlert> = emptyList()
    suspend fun plans(groupId: String): List<SafetyPlan> = emptyList()
    suspend fun checkIn(groupId: String, request: SafetyCheckInRequest): SafetyCheckIn = error("no server")
    suspend fun setContacts(groupId: String, contacts: List<SafetyContactInput>): List<SafetyContact> = error("no server")
    suspend fun addPlan(groupId: String, request: SafetyPlanRequest): SafetyPlan = error("no server")
    suspend fun removePlan(groupId: String, planId: String) { error("no server") }
    suspend fun acknowledge(groupId: String, alertId: String) { error("no server") }
}

object NoSafetyBackend : SafetyBackend

class ApiSafetyBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : SafetyBackend {
    private val api = SafetyApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun contacts(groupId: String) = guarded { api.listSafetyContacts(groupId).contacts }
    override suspend fun alerts(groupId: String) = guarded { api.listSafetyAlerts(groupId).alerts }
    override suspend fun plans(groupId: String) = guarded { api.listSafetyPlans(groupId).plans }
    override suspend fun checkIn(groupId: String, request: SafetyCheckInRequest) = guarded { api.createSafetyCheckIn(groupId, request) }
    override suspend fun setContacts(groupId: String, contacts: List<SafetyContactInput>) = guarded { api.setSafetyContacts(groupId, SafetyContactsRequest(contacts)).contacts }
    override suspend fun addPlan(groupId: String, request: SafetyPlanRequest) = guarded { api.createSafetyPlan(groupId, request) }
    override suspend fun removePlan(groupId: String, planId: String) { guarded { api.removeSafetyPlan(groupId, planId) } }
    override suspend fun acknowledge(groupId: String, alertId: String) { guarded { api.acknowledgeSafetyAlert(groupId, alertId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The same words as web/src/safety/words.ts and Safety.svelte. */
object SafetyWords {
    val dayNames = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")
    const val NOT_EMERGENCY = "This tells the people you chose. FamLogic does not contact emergency services; call them yourself if you need them."
    const val PLAN_PROBLEM = "Give it a name, at least one day, and an end time after the start."
    const val NO_ALERTS = "No alerts yet. A check-in or a missed arrival shows here."
    const val NO_PLANS = "No arrival windows yet. Add one to be told when someone has not checked in."
    const val NO_OTHERS = "No other people in this group yet."
    val roleChoices = listOf("" to "Not told", "primary" to "Told first", "escalation" to "Told only if nobody answers")

    fun time(m: Int) = "%02d:%02d".format((m / 60) % 24, m % 60)

    /** A typed "HH:MM" as minutes after midnight, or null when it is not a time. */
    fun minutes(v: String): Int? {
        val m = Regex("^(\\d{1,2}):(\\d{2})$").matchEntire(v.trim()) ?: return null
        val h = m.groupValues[1].toInt(); val mi = m.groupValues[2].toInt()
        return if (h < 24 && mi < 60) h * 60 + mi else null
    }

    /** What an alert says in words. It never claims delivery, a response or that help is coming. */
    fun alertLine(a: SafetyAlert, myName: String): String {
        val who = if (a.subject == myName) "You" else a.subject
        return if (a.kind == SafetyAlert.Kind.missed_arrival) "$who did not check in by the end of the arrival window" else "$who checked in"
    }

    fun recipientLine(r: org.famlogic.core.api.models.SafetyRecipient): String {
        val sent = when (r.state) {
            org.famlogic.core.api.models.SafetyRecipient.State.simulated -> "Would have been sent"
            org.famlogic.core.api.models.SafetyRecipient.State.failed -> "Could not be sent"
            else -> "Sent"
        }
        return "${r.name}: $sent" + if (r.acknowledgedAt.isNotEmpty()) ", seen" else ", not yet seen"
    }

    fun contactsLine(contacts: List<SafetyContact>): String =
        if (contacts.isEmpty()) "Nobody is chosen, so a check-in tells nobody."
        else "A check-in tells ${contacts.filter { it.role == SafetyContact.Role.primary }.joinToString(", ") { it.name }.ifEmpty { "nobody" }}."

    fun planLine(p: SafetyPlan) = p.days.joinToString(", ") { dayNames.getOrElse(it) { "" } } + ", ${time(p.startMin)} to ${time(p.endMin)}" + (if (p.practice) ", practice" else "") + (if (p.today.isNotEmpty()) ". Today: ${p.today}" else "")

    fun checkedIn(c: SafetyCheckIn) = when {
        c.alertId.isEmpty() -> "Checked in. You have no contacts chosen, so nobody was told."
        c.practice -> "Practice only: nothing was sent."
        else -> "Checked in. Your contacts were sent a notice."
    }
}

data class SafetyState(
    val loaded: Boolean = false,
    val members: List<Member> = emptyList(),
    val contacts: List<SafetyContact> = emptyList(),
    val alerts: List<SafetyAlert> = emptyList(),
    val plans: List<SafetyPlan> = emptyList(),
    /** Each other person's role as chosen on screen: "", "primary" or "escalation". */
    val roles: Map<String, String> = emptyMap(),
    val checkNote: String = "",
    val practice: Boolean = false,
    val label: String = "",
    val subject: String = "",
    val days: Set<Int> = setOf(1, 2, 3, 4, 5),
    val start: String = "15:00",
    val end: String = "16:00",
    val grace: String = "15",
    val escalate: String = "0",
    val planPractice: Boolean = false,
    val busy: String = "",
    val error: String = "",
    val note: String = "",
)

class SafetyModel(
    private val backend: () -> SafetyBackend?,
    private val scope: CoroutineScope,
    private val zone: () -> String = { java.time.ZoneId.systemDefault().id },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(SafetyState())
    val state: StateFlow<SafetyState> = _state
    private var groupId: String? = null
    var me: String = ""
        private set

    fun others(s: SafetyState = _state.value) = s.members.filter { it.membershipId != me }
    fun nameOf(id: String) = _state.value.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = SafetyState()
        this.groupId = groupId
        me = membershipId
        scope.launch { load() }
    }

    fun clear() { groupId = null; me = ""; _state.value = SafetyState() }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val members = b.members(g); val contacts = b.contacts(g); val alerts = b.alerts(g); val plans = b.plans(g)
            _state.update { it.copy(loaded = true, members = members, contacts = contacts, alerts = alerts, plans = plans, roles = contacts.associate { c -> c.membershipId to c.role.value }) }
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            _state.update { it.copy(loaded = true, error = p.message ?: "Could not load Safety.") }
        }
    }

    fun checkNote(v: String) = _state.update { it.copy(checkNote = v.take(200)) }
    fun practice(on: Boolean) = _state.update { it.copy(practice = on) }
    fun role(member: String, role: String) = _state.update { it.copy(roles = it.roles + (member to role)) }
    fun label(v: String) = _state.update { it.copy(label = v.take(80)) }
    fun subject(v: String) = _state.update { it.copy(subject = v) }
    fun day(d: Int, on: Boolean) = _state.update { it.copy(days = if (on) it.days + d else it.days - d) }
    fun start(v: String) = _state.update { it.copy(start = v) }
    fun end(v: String) = _state.update { it.copy(end = v) }
    fun grace(v: String) = _state.update { it.copy(grace = v.filter(Char::isDigit)) }
    fun escalate(v: String) = _state.update { it.copy(escalate = v.filter(Char::isDigit)) }
    fun planPractice(on: Boolean) = _state.update { it.copy(planPractice = on) }

    fun checkIn(kind: SafetyCheckInRequest.Kind) {
        val s = _state.value
        act(kind.value, "Could not check in.") { b, g ->
            val c = b.checkIn(g, SafetyCheckInRequest(kind, s.checkNote.trim(), s.practice))
            _state.update { it.copy(checkNote = "") }
            SafetyWords.checkedIn(c)
        }
    }

    fun saveContacts() {
        val roles = _state.value.roles.filterValues { it.isNotEmpty() }
        act("contacts", "Could not save contacts.") { b, g ->
            b.setContacts(g, roles.map { (id, r) -> SafetyContactInput(id, SafetyContactInput.Role.entries.first { it.value == r }) })
            "Contacts saved."
        }
    }

    fun addPlan() {
        val s = _state.value
        val from = SafetyWords.minutes(s.start); val to = SafetyWords.minutes(s.end)
        if (s.label.isBlank() || from == null || to == null || to <= from || s.days.isEmpty()) { _state.update { it.copy(error = SafetyWords.PLAN_PROBLEM, note = "") }; return }
        act("plan", "Could not add the arrival window.") { b, g ->
            b.addPlan(g, SafetyPlanRequest(
                label = s.label.trim(), days = s.days.sorted(), startMin = from, endMin = to, zone = zone(),
                subject = s.subject.ifEmpty { null }, graceMin = s.grace.toIntOrNull() ?: 0, escalateMin = s.escalate.toIntOrNull() ?: 0, practice = s.planPractice,
            ))
            _state.update { it.copy(label = "") }
            "Arrival window added."
        }
    }

    fun removePlan(id: String) = act("rm$id", "Could not remove the arrival window.") { b, g -> b.removePlan(g, id); "Arrival window removed." }
    fun acknowledge(alertId: String) = act("ack$alertId", "Could not mark it as seen.") { b, g -> b.acknowledge(g, alertId); "Marked as seen." }

    private fun act(key: String, fallback: String, block: suspend (SafetyBackend, String) -> String) {
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            val g = groupId ?: return@launch
            try {
                val done = block(b, g)
                _state.update { it.copy(note = done) }
                load()
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: fallback) }
            } finally {
                _state.update { it.copy(busy = "") }
            }
        }
    }
}

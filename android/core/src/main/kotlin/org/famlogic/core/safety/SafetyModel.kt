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
import org.famlogic.core.api.models.SafetyNudge
import org.famlogic.core.api.models.SafetyNudgeRequest
import org.famlogic.core.api.models.SafetyPlan
import org.famlogic.core.api.models.SafetyRide
import org.famlogic.core.api.models.SafetyRideAnswer
import org.famlogic.core.api.models.SafetyRideAnswerRequest
import org.famlogic.core.api.models.SafetyRideEndRequest
import org.famlogic.core.api.models.SafetyRideRequest
import org.famlogic.core.api.models.SafetyPositionReport
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.api.models.SafetySosRecipient
import org.famlogic.core.api.models.SafetySosRequest
import org.famlogic.core.api.models.SafetySosRespondRequest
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
    suspend fun sos(groupId: String): List<SafetySos> = emptyList()
    /** The first phone number on a contact card linked to each person, by membership id; used to call someone who sent an SOS. */
    suspend fun phones(groupId: String): Map<String, String> = emptyMap()
    suspend fun startSos(groupId: String, note: String, practice: Boolean, position: SafetyPositionReport? = null): SafetySos = error("no server")
    suspend fun shareSosPosition(groupId: String, sosId: String, report: SafetyPositionReport): SafetySos = error("no server")
    suspend fun resolveSos(groupId: String, sosId: String): SafetySos = error("no server")
    suspend fun respondSos(groupId: String, sosId: String, response: SafetySosRespondRequest.Response, etaMin: Int, shareDistance: Boolean = false): SafetySos = error("no server")
    suspend fun nudges(groupId: String): List<SafetyNudge> = emptyList()
    suspend fun sendNudge(groupId: String, to: String, kind: SafetyNudgeRequest.Kind): SafetyNudge = error("no server")
    suspend fun seeNudge(groupId: String, nudgeId: String) { error("no server") }
    suspend fun rides(groupId: String): List<SafetyRide> = emptyList()
    suspend fun requestRide(groupId: String, note: String, to: List<String>): SafetyRide = error("no server")
    suspend fun answerRide(groupId: String, rideId: String, answer: SafetyRideAnswerRequest.Answer, etaMin: Int): SafetyRide = error("no server")
    suspend fun endRide(groupId: String, rideId: String, done: Boolean): SafetyRide = error("no server")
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
    override suspend fun sos(groupId: String) = guarded { api.listSafetySos(groupId).sos }
    private val profiles = org.famlogic.core.api.apis.ProfilesApi(baseUrl, client)
    override suspend fun phones(groupId: String): Map<String, String> = guarded {
        val out = mutableMapOf<String, String>()
        for (c in profiles.listContacts(groupId).contacts) {
            if (c.member.isEmpty() || c.member in out) continue
            val n = c.details.firstOrNull { it.kind == org.famlogic.core.api.models.ContactDetail.Kind.phone && SafetyWords.phoneHref(it.value).isNotEmpty() }?.value ?: continue
            out[c.member] = n
        }
        out
    }
    override suspend fun startSos(groupId: String, note: String, practice: Boolean, position: SafetyPositionReport?) = guarded { api.startSafetySos(groupId, SafetySosRequest(note.ifEmpty { null }, practice, position?.position, position?.lastKnown)) }
    override suspend fun shareSosPosition(groupId: String, sosId: String, report: SafetyPositionReport) = guarded { api.shareSafetySosPosition(groupId, sosId, report) }
    override suspend fun resolveSos(groupId: String, sosId: String) = guarded { api.resolveSafetySos(groupId, sosId) }
    override suspend fun respondSos(groupId: String, sosId: String, response: SafetySosRespondRequest.Response, etaMin: Int, shareDistance: Boolean) = guarded { api.respondSafetySos(groupId, sosId, SafetySosRespondRequest(response, etaMin, if (shareDistance) true else null)) }
    override suspend fun nudges(groupId: String) = guarded { api.listSafetyNudges(groupId).nudges }
    override suspend fun sendNudge(groupId: String, to: String, kind: SafetyNudgeRequest.Kind) = guarded { api.sendSafetyNudge(groupId, SafetyNudgeRequest(to, kind)) }
    override suspend fun seeNudge(groupId: String, nudgeId: String) { guarded { api.seeSafetyNudge(groupId, nudgeId) } }
    override suspend fun rides(groupId: String) = guarded { api.listSafetyRides(groupId).rides }
    override suspend fun requestRide(groupId: String, note: String, to: List<String>) = guarded { api.requestSafetyRide(groupId, SafetyRideRequest(to, note.ifEmpty { null })) }
    override suspend fun answerRide(groupId: String, rideId: String, answer: SafetyRideAnswerRequest.Answer, etaMin: Int) = guarded { api.answerSafetyRide(groupId, rideId, SafetyRideAnswerRequest(answer, etaMin)) }
    override suspend fun endRide(groupId: String, rideId: String, done: Boolean) = guarded { api.endSafetyRide(groupId, rideId, SafetyRideEndRequest(done)) }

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

    val nudgeLabels = listOf(
        SafetyNudgeRequest.Kind.heart to "Heart", SafetyNudgeRequest.Kind.thumbs_up to "Thumbs up", SafetyNudgeRequest.Kind.here_i_am to "Here I am",
        SafetyNudgeRequest.Kind.call_me to "Call me", SafetyNudgeRequest.Kind.where_are_you to "Where are you?",
    )

    fun nudgeLine(n: SafetyNudge) = when (n.kind) {
        SafetyNudge.Kind.heart -> "${n.from} sent a heart"
        SafetyNudge.Kind.thumbs_up -> "${n.from} sent a thumbs up"
        SafetyNudge.Kind.here_i_am -> "${n.from} says here I am"
        SafetyNudge.Kind.call_me -> "${n.from} asks you to call"
        SafetyNudge.Kind.where_are_you -> "${n.from} asks where you are"
    }

    /** Metres in words, in miles where the person's region uses them (the United States, the United Kingdom) and kilometres elsewhere. Always rounded, never exact. */
    fun distanceWords(metres: Int, locale: java.util.Locale = java.util.Locale.getDefault()): String {
        if (locale.country.uppercase() in setOf("US", "GB", "LR", "MM")) {
            val miles = metres / 1609.344
            if (miles < 0.2) return "${maxOf(1, Math.round(metres * 3.28084 / 100).toInt()) * 100} feet"
            val one = Math.round(miles * 10) / 10.0
            return "${if (one == one.toInt().toDouble()) one.toInt().toString() else one.toString()} ${if (one == 1.0) "mile" else "miles"}"
        }
        if (metres < 1000) return "${Math.round(metres / 100.0) * 100} metres"
        val km = Math.round(metres / 100.0) / 10.0
        return "${if (km == km.toInt().toDouble()) km.toInt().toString() else km.toString()} km"
    }

    const val SHARE_DISTANCE = "Show %s roughly how far away I am for the next 90 minutes (only if I am sharing my position with them)"

    private fun minutesWord(n: Int) = "$n ${if (n == 1) "minute" else "minutes"}"

    fun rideAnswerLine(a: SafetyRideAnswer): String {
        if (a.answer == "cannot") return "${a.name} cannot"
        if (a.answer != "on_my_way") return "${a.name} has not answered"
        val base = "${a.name} is on the way, about ${minutesWord(a.etaMin)}"
        return if (a.etaState == SafetyRideAnswer.EtaState.stale) "$base, not updated for a while" else base
    }

    fun rideStatus(r: SafetyRide) = when (r.status) {
        SafetyRide.Status.open -> "open"; SafetyRide.Status.done -> "picked up"; SafetyRide.Status.cancelled -> "cancelled"; else -> "ended"
    }

    /** A contact's row: how the notice went, and separately whether and how they answered. */
    /** A phone number as a tel: link, or empty when it has too few digits to call. */
    fun phoneHref(value: String): String {
        val cleaned = value.trim().replace(Regex("(?!^\\+)[^\\d]"), "")
        return if (Regex("\\d{3,}").containsMatchIn(cleaned)) "tel:$cleaned" else ""
    }

    /** Opens the phone's own map app at a position; nothing is sent by FamLogic. */
    fun directionsHref(p: org.famlogic.core.api.models.SafetyPosition): String { val a = "%.5f,%.5f".format(java.util.Locale.ROOT, p.lat, p.lng); return "geo:$a?q=$a" }

    fun sosRecipientLine(r: SafetySosRecipient, locale: java.util.Locale = java.util.Locale.getDefault()): String {
        val sent = when (r.state) { SafetySosRecipient.State.simulated -> "Would have been sent"; SafetySosRecipient.State.failed -> "Could not be sent"; else -> "Sent" }
        val answer = when (r.response) { "on_my_way" -> "on the way, about ${minutesWord(r.etaMin)}"; "seen" -> "has seen it"; else -> "no answer yet" }
        val far = when {
            r.response != "on_my_way" -> ""
            r.close == true -> ", close by now"
            (r.distanceM ?: 0) > 0 -> ", about ${distanceWords(r.distanceM ?: 0, locale)} away"
            else -> ""
        }
        return "${r.name}: $sent, $answer$far"
    }

    const val SOS_HOW = "Press and hold the button until it fills. With a screen reader or a switch, activate it. Either way you get a few seconds to cancel."
    const val SOS_ABOUT = "Tells everyone you chose, at once, even if they have quiet hours on. It does not contact emergency services. If this device can tell where you are, your latest position from outside your private places goes with it, and it stops when the SOS ends. If you need help right now, call emergency services yourself."
    const val RIDE_ABOUT = "Asks the people you choose for a lift. No position is sent: say where you are in the note. It ends by itself after 90 minutes."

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
    val sos: List<SafetySos> = emptyList(),
    /** Phone numbers of people who sent an active SOS, by membership id, from their linked contact cards. */
    val phones: Map<String, String> = emptyMap(),
    val nudges: List<SafetyNudge> = emptyList(),
    val rides: List<SafetyRide> = emptyList(),
    /** Seconds left before an SOS is sent; 0 when no countdown is running. */
    val counting: Int = 0,
    val sosPractice: Boolean = false,
    val nudgeTo: String = "",
    val rideNote: String = "",
    val rideTo: Set<String> = emptySet(),
    /** Minutes until I get there, typed per SOS or ride id. */
    val eta: Map<String, String> = emptyMap(),
    /** Which SOS answers will also show the sender roughly how far away I am; off unless chosen. */
    val shareDistance: Set<String> = emptySet(),
    val busy: String = "",
    val error: String = "",
    val note: String = "",
)

class SafetyModel(
    private val backend: () -> SafetyBackend?,
    private val scope: CoroutineScope,
    private val zone: () -> String = { java.time.ZoneId.systemDefault().id },
    /** One second of the SOS countdown; tests pass a faster one. */
    private val tick: suspend () -> Unit = { kotlinx.coroutines.delay(1000) },
    private val onSignedOut: () -> Unit = {},
    private val positions: PositionBody = PositionBody(),
    /** The wait between position updates while my SOS is active; tests pass their own. */
    private val minute: suspend () -> Unit = { kotlinx.coroutines.delay(60_000) },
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

    fun clear() { positions.clear(); counter?.cancel(); sharing?.cancel(); sharing = null; groupId = null; me = ""; _state.value = SafetyState() }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val members = b.members(g); val contacts = b.contacts(g); val alerts = b.alerts(g); val plans = b.plans(g)
            val sos = b.sos(g); val nudges = b.nudges(g); val rides = b.rides(g)
            val phones = if (sos.any { it.state == SafetySos.State.active && it.subjectId != me }) runCatching { b.phones(g) }.getOrDefault(emptyMap()) else emptyMap()
            _state.update { it.copy(loaded = true, members = members, contacts = contacts, alerts = alerts, plans = plans, sos = sos, phones = phones, nudges = nudges, rides = rides, roles = contacts.associate { c -> c.membershipId to c.role.value }) }
            keepSharing()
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

    fun sosPractice(on: Boolean) = _state.update { it.copy(sosPractice = on) }
    fun nudgeTo(id: String) = _state.update { it.copy(nudgeTo = id) }
    fun rideNote(v: String) = _state.update { it.copy(rideNote = v.take(200)) }
    fun rideTo(id: String, on: Boolean) = _state.update { it.copy(rideTo = if (on) it.rideTo + id else it.rideTo - id) }
    fun eta(id: String, v: String) = _state.update { it.copy(eta = it.eta + (id to v.filter(Char::isDigit).take(3))) }
    fun shareDistance(id: String, on: Boolean) = _state.update { it.copy(shareDistance = if (on) it.shareDistance + id else it.shareDistance - id) }
    private fun etaOf(id: String) = _state.value.eta[id]?.toIntOrNull() ?: 0

    private var counter: kotlinx.coroutines.Job? = null
    private var sharing: kotlinx.coroutines.Job? = null

    private fun mineActive() = _state.value.sos.firstOrNull { it.state == SafetySos.State.active && !it.practice && it.subjectId == me }

    /** While my own SOS is active the phone's newest reading goes with it every minute; the server keeps only readings from outside my private places, and it stops when the SOS ends. */
    private fun keepSharing() {
        if (sharing?.isActive == true || mineActive() == null) return
        sharing = scope.launch {
            while (true) {
                val x = mineActive() ?: break
                val g = groupId ?: break
                val report = positions.next()
                if (report != null) runCatching { backend()?.shareSosPosition(g, x.id, report) }
                minute()
            }
        }
    }

    /** Starts the cancel countdown. Nothing is sent until it reaches zero, and Cancel sends nothing at all. */
    fun beginSos() {
        if (_state.value.counting > 0) return
        _state.update { it.copy(counting = 5, error = "", note = "") }
        counter = scope.launch {
            while (_state.value.counting > 0) {
                tick()
                _state.update { it.copy(counting = (it.counting - 1).coerceAtLeast(0)) }
            }
            sendSos()
        }
    }

    fun cancelSos() {
        counter?.cancel()
        _state.update { it.copy(counting = 0, note = "Cancelled. Nothing was sent.") }
    }

    private fun sendSos() {
        val s = _state.value
        act("sos", "Could not send the SOS.") { b, g -> b.startSos(g, s.checkNote.trim(), s.sosPractice, if (s.sosPractice) null else positions.next()); if (s.sosPractice) "Practice SOS: nothing was sent." else "SOS sent." }
    }

    fun sosAgain(x: SafetySos) = act("sos", "Could not send the SOS.") { b, g -> b.startSos(g, _state.value.checkNote.trim(), x.practice, if (x.practice) null else positions.next()); "Sent again to anyone who has not answered." }
    fun endSos(x: SafetySos) = act("ok${x.id}", "Could not end the SOS.") { b, g -> b.resolveSos(g, x.id); "Ended. Your contacts were told." }
    fun seeSos(x: SafetySos) = act("se${x.id}", "Could not answer.") { b, g -> b.respondSos(g, x.id, SafetySosRespondRequest.Response.seen, 0); "Marked as seen." }
    fun onMyWaySos(x: SafetySos) = act("om${x.id}", "Could not answer.") { b, g -> b.respondSos(g, x.id, SafetySosRespondRequest.Response.on_my_way, etaOf(x.id), x.id in _state.value.shareDistance); "Answered." }

    fun nudge(kind: SafetyNudgeRequest.Kind) {
        val to = _state.value.nudgeTo.ifEmpty { return }
        act("n${kind.value}", "Could not send it.") { b, g -> b.sendNudge(g, to, kind); "Sent." }
    }
    fun dismissNudge(id: String) = act("s$id", "Could not dismiss it.") { b, g -> b.seeNudge(g, id); "" }

    fun askForLift() {
        val s = _state.value
        if (s.rideTo.isEmpty()) return
        act("ride", "Could not ask for a lift.") { b, g -> b.requestRide(g, s.rideNote.trim(), s.rideTo.toList()); _state.update { it.copy(rideNote = "", rideTo = emptySet()) }; "Asked." }
    }
    fun answerLift(r: SafetyRide, answer: SafetyRideAnswerRequest.Answer) = act("w${r.id}$answer", "Could not answer.") { b, g -> b.answerRide(g, r.id, answer, if (answer == SafetyRideAnswerRequest.Answer.cannot) 0 else etaOf(r.id)); "Answered." }
    fun endLift(r: SafetyRide, done: Boolean) = act("d${r.id}$done", "Could not end the request.") { b, g -> b.endRide(g, r.id, done); if (done) "Marked as picked up." else "Cancelled." }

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

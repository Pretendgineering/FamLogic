package org.famlogic.feature.safety

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SafetyAlert
import org.famlogic.core.api.models.SafetyCheckIn
import org.famlogic.core.api.models.SafetyCheckInRequest
import org.famlogic.core.api.models.SafetyContact
import org.famlogic.core.api.models.SafetyContactInput
import org.famlogic.core.api.models.SafetyNudge
import org.famlogic.core.api.models.SafetyNudgeRequest
import org.famlogic.core.api.models.SafetyRide
import org.famlogic.core.api.models.SafetyRideAnswer
import org.famlogic.core.api.models.SafetyRideAnswerRequest
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.api.models.SafetySosRecipient
import org.famlogic.core.api.models.SafetySosRespondRequest
import org.famlogic.core.api.models.SafetyPlan
import org.famlogic.core.api.models.SafetyPlanRequest
import org.famlogic.core.api.models.SafetyRecipient
import org.famlogic.core.safety.SafetyBackend
import org.famlogic.core.safety.SafetyModel
import org.famlogic.core.safety.SafetyWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

internal class FakeSafety : SafetyBackend {
    val log = mutableListOf<String>()
    var contactList = emptyList<SafetyContact>()
    var alertList = emptyList<SafetyAlert>()
    var planList = emptyList<SafetyPlan>()
    override suspend fun members(groupId: String) = listOf(Member("m-1", "Mira", true, false), Member("m-2", "Jonas", false, false), Member("m-3", "Ada", false, false))
    override suspend fun contacts(groupId: String) = contactList
    override suspend fun alerts(groupId: String) = alertList
    override suspend fun plans(groupId: String) = planList
    override suspend fun checkIn(groupId: String, request: SafetyCheckInRequest): SafetyCheckIn {
        log += "checkin ${request.kind.value} '${request.note}' ${request.practice}"
        return SafetyCheckIn("c1", SafetyCheckIn.Kind.safe, request.note.orEmpty(), request.practice == true, "2026-12-23T10:00:00Z", if (contactList.isEmpty()) "" else "a1")
    }
    override suspend fun setContacts(groupId: String, contacts: List<SafetyContactInput>): List<SafetyContact> {
        log += "contacts " + contacts.joinToString { "${it.membershipId}:${it.role.value}" }
        contactList = contacts.map { SafetyContact(it.membershipId, if (it.membershipId == "m-2") "Jonas" else "Ada", SafetyContact.Role.entries.first { r -> r.value == it.role.value }) }
        return contactList
    }
    override suspend fun addPlan(groupId: String, request: SafetyPlanRequest): SafetyPlan {
        log += "plan ${request.label} ${request.days} ${request.startMin}-${request.endMin} ${request.zone} ${request.subject} ${request.graceMin}/${request.escalateMin}"
        val p = SafetyPlan("p1", "Mira", "m-1", "Mira", "m-1", request.label, request.days, request.startMin, request.endMin, request.zone, request.graceMin ?: 0, request.escalateMin ?: 0, request.practice == true, "")
        planList = planList + p
        return p
    }
    override suspend fun removePlan(groupId: String, planId: String) { log += "remove $planId"; planList = planList.filter { it.id != planId } }
    override suspend fun acknowledge(groupId: String, alertId: String) { log += "ack $alertId" }
    var sosList = emptyList<SafetySos>()
    override suspend fun sos(groupId: String) = sosList
    var phoneMap = emptyMap<String, String>()
    override suspend fun phones(groupId: String) = phoneMap
    var sentPosition: org.famlogic.core.api.models.SafetyPositionReport? = null
    val shared = mutableListOf<org.famlogic.core.api.models.SafetyPositionReport>()
    override suspend fun shareSosPosition(groupId: String, sosId: String, report: org.famlogic.core.api.models.SafetyPositionReport): SafetySos { shared += report; return sosList.first() }
    override suspend fun startSos(groupId: String, note: String, practice: Boolean, position: org.famlogic.core.api.models.SafetyPositionReport?): SafetySos {
        log += "sos '$note' $practice"
        sentPosition = position
        return sosOf("s1", "Mira", "m-1", note, practice).also { sosList = sosList.filter { x -> x.id != "s1" } + it }
    }
    override suspend fun resolveSos(groupId: String, sosId: String): SafetySos { log += "resolve $sosId"; return sosList.first() }
    override suspend fun respondSos(groupId: String, sosId: String, response: SafetySosRespondRequest.Response, etaMin: Int, shareDistance: Boolean): SafetySos { log += "respond $sosId ${response.value} $etaMin" + (if (shareDistance) " distance" else ""); return sosList.first() }
    var nudgeList = emptyList<SafetyNudge>()
    override suspend fun nudges(groupId: String) = nudgeList
    override suspend fun sendNudge(groupId: String, to: String, kind: SafetyNudgeRequest.Kind): SafetyNudge { log += "nudge $to ${kind.value}"; return nudgeList.first() }
    override suspend fun seeNudge(groupId: String, nudgeId: String) { log += "see $nudgeId" }
    var rideList = emptyList<SafetyRide>()
    override suspend fun rides(groupId: String) = rideList
    override suspend fun requestRide(groupId: String, note: String, to: List<String>): SafetyRide { log += "ride '$note' $to"; return rideList.first() }
    override suspend fun answerRide(groupId: String, rideId: String, answer: SafetyRideAnswerRequest.Answer, etaMin: Int): SafetyRide { log += "answer $rideId ${answer.value} $etaMin"; return rideList.first() }
    override suspend fun endRide(groupId: String, rideId: String, done: Boolean): SafetyRide { log += "end $rideId $done"; return rideList.first() }
}

internal fun sosOf(id: String, who: String, whoId: String, note: String = "", practice: Boolean = false, recipients: List<SafetySosRecipient> = emptyList()) =
    SafetySos(id, who, whoId, note, practice, SafetySos.State.active, "2026-12-23T10:00:00Z", "2026-12-23T10:00:00Z", "", recipients)

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3000dp-xxhdpi")
class SafetyTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeSafety, tick: suspend () -> Unit = {}) = SafetyModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }, tick = tick).also { it.open("g1", "m-1") }
    private fun show(m: SafetyModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp).verticalScroll(rememberScrollState())) { SafetyCard(m) } } }

    @Test fun `words never claim delivery or help`() {
        assertEquals("09:05", SafetyWords.time(545))
        assertEquals(545, SafetyWords.minutes("9:05"))
        assertEquals(null, SafetyWords.minutes("24:00"))
        val alert = SafetyAlert("a1", "Jonas", "m-2", SafetyAlert.Kind.missed_arrival, "p1", false, "2026-12-23T10:00:00Z", emptyList())
        assertEquals("Jonas did not check in by the end of the arrival window", SafetyWords.alertLine(alert, "Mira"))
        assertEquals("You checked in", SafetyWords.alertLine(alert.copy(subject = "Mira", kind = SafetyAlert.Kind.checkin), "Mira"))
        fun rec(state: SafetyRecipient.State, seen: String) = SafetyRecipient("m-2", "Jonas", SafetyRecipient.Role.primary, state, "2026-12-23T10:00:00Z", seen)
        assertEquals("Jonas: Sent, not yet seen", SafetyWords.recipientLine(rec(SafetyRecipient.State.sent, "")))
        assertEquals("Jonas: Would have been sent, seen", SafetyWords.recipientLine(rec(SafetyRecipient.State.simulated, "x")))
        assertEquals("Jonas: Could not be sent, not yet seen", SafetyWords.recipientLine(rec(SafetyRecipient.State.failed, "")))
        assertEquals("Nobody is chosen, so a check-in tells nobody.", SafetyWords.contactsLine(emptyList()))
    }

    @Test fun `checking in says who was told and practice sends nothing`() {
        val b = FakeSafety()
        val m = model(b)
        m.checkNote("On the bus")
        m.checkIn(SafetyCheckInRequest.Kind.arrived)
        assertEquals("checkin arrived 'On the bus' false", b.log.single())
        assertEquals("Checked in. You have no contacts chosen, so nobody was told.", m.state.value.note)
        assertEquals("", m.state.value.checkNote)
        b.contactList = listOf(SafetyContact("m-2", "Jonas", SafetyContact.Role.primary))
        m.practice(true)
        m.checkIn(SafetyCheckInRequest.Kind.safe)
        assertEquals("Practice only: nothing was sent.", m.state.value.note)
        m.practice(false)
        m.checkIn(SafetyCheckInRequest.Kind.safe)
        assertEquals("Checked in. Your contacts were sent a notice.", m.state.value.note)
    }

    @Test fun `contacts and an arrival window are saved and checked first`() {
        val b = FakeSafety()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Told first, Jonas").performScrollTo().performClick()
        rule.onNodeWithContentDescription("Told only if nobody answers, Ada").performScrollTo().performClick()
        rule.onNodeWithText("Save contacts").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("contacts m-2:primary, m-3:escalation", b.log.last())
        rule.onNodeWithText("Contacts saved.").assertExists()
        rule.onNodeWithText("A check-in tells Jonas.").performScrollTo().assertExists()

        rule.onNodeWithText("Add arrival window").performScrollTo().performClick()
        assertEquals(SafetyWords.PLAN_PROBLEM, m.state.value.error)
        rule.onNodeWithContentDescription("Name").performScrollTo().performTextInput("School")
        m.end("14:00")
        rule.onNodeWithText("Add arrival window").performScrollTo().performClick()
        assertEquals(SafetyWords.PLAN_PROBLEM, m.state.value.error)
        m.end("16:00")
        rule.onNodeWithText("Add arrival window").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("plan School [1, 2, 3, 4, 5] 900-960 Europe/London null 15/0", b.log.last())
        rule.onNodeWithText("School for Mira").assertExists()
        rule.onNodeWithText("Monday, Tuesday, Wednesday, Thursday, Friday, 15:00 to 16:00", substring = true).assertExists()
        rule.onNodeWithText("Remove School").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("remove p1", b.log.last())
        assertTrue(m.state.value.plans.isEmpty())
    }

    @Test fun `an alert for me can be marked as seen`() {
        val b = FakeSafety().apply {
            alertList = listOf(SafetyAlert("a1", "Jonas", "m-2", SafetyAlert.Kind.checkin, "c1", false, "2026-12-23T10:00:00Z",
                listOf(SafetyRecipient("m-1", "Mira", SafetyRecipient.Role.primary, SafetyRecipient.State.sent, "2026-12-23T10:00:01Z", ""))))
        }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas checked in").performScrollTo().assertExists()
        rule.onNodeWithText("Mira: Sent, not yet seen").assertExists()
        rule.onNodeWithText("I have seen this").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("ack a1", b.log.last())
        rule.onNodeWithText("Marked as seen.").assertExists()
    }

    @Test fun `an SOS waits for its countdown, and cancelling sends nothing`() {
        val b = FakeSafety()
        val gate = kotlinx.coroutines.CompletableDeferred<Unit>()
        val m = model(b) { gate.await() }
        m.beginSos()
        assertEquals(5, m.state.value.counting)
        m.cancelSos()
        gate.complete(Unit)
        assertEquals(0, m.state.value.counting)
        assertEquals("Cancelled. Nothing was sent.", m.state.value.note)
        assertTrue(b.log.isEmpty())
        val m2 = model(b)
        m2.checkNote("Stuck at the station")
        m2.beginSos()
        assertEquals("sos 'Stuck at the station' false", b.log.single())
        assertEquals("SOS sent.", m2.state.value.note)
        assertEquals(0, m2.state.value.counting)
    }

    @Test fun `a practice SOS says nothing was sent, and the screen says what an SOS does not do`() {
        val b = FakeSafety()
        val m = model(b)
        m.sosPractice(true)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText(SafetyWords.SOS_ABOUT).performScrollTo().assertExists()
        rule.onNodeWithText("Hold for SOS").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals(true, b.log.isEmpty())
        rule.onNodeWithText("Hold for SOS").performScrollTo().performTouchInput { down(center); advanceEventTime(SOS_HOLD_MS + 200) }
        rule.mainClock.advanceTimeBy(SOS_HOLD_MS + 200)
        rule.onNodeWithText("Hold for SOS").performTouchInput { up() }
        rule.waitForIdle()
        assertEquals("sos '' true", b.log.last())
        rule.onNodeWithText("Practice SOS: nothing was sent.").assertExists()
    }

    @Test fun `a screen reader activates the SOS button without holding and a short press does nothing`() {
        val b = FakeSafety()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Hold for SOS").performScrollTo().performTouchInput { down(center); advanceEventTime(300); up() }
        rule.waitForIdle()
        assertEquals(0, m.state.value.counting)
        rule.onNodeWithText("Hold for SOS").performSemanticsAction(SemanticsActions.OnClick)
        rule.waitForIdle()
        assertEquals("sos '' false", b.log.last())
    }

    @Test fun `a contact can show the sender roughly how far away they are and the sender sees it in miles or kilometres`() {
        val sent = SafetySosRecipient("m-2", "Jonas", SafetySosRecipient.State.sent, "2026-12-23T10:00:00Z", "on_my_way", 10, "x")
        val us = java.util.Locale.US; val de = java.util.Locale.GERMANY
        assertEquals("Jonas: Sent, on the way, about 10 minutes, about 1.2 miles away", SafetyWords.sosRecipientLine(sent.copy(distanceM = 1900), us))
        assertEquals("Jonas: Sent, on the way, about 10 minutes, about 1.9 km away", SafetyWords.sosRecipientLine(sent.copy(distanceM = 1900), de))
        assertEquals("Jonas: Sent, on the way, about 10 minutes, about 300 metres away", SafetyWords.sosRecipientLine(sent.copy(distanceM = 300), de))
        assertEquals("Jonas: Sent, on the way, about 10 minutes, about 400 feet away", SafetyWords.sosRecipientLine(sent.copy(distanceM = 120), us))
        assertEquals("Jonas: Sent, on the way, about 10 minutes, close by now", SafetyWords.sosRecipientLine(sent.copy(close = true), us))
        assertEquals("Jonas: Sent, has seen it", SafetyWords.sosRecipientLine(sent.copy(response = "seen", distanceM = 500), us))
        val b = FakeSafety().apply { sosList = listOf(sosOf("s2", "Jonas", "m-2", "Lost my bag")) }
        show(model(b)); rule.waitForIdle()
        rule.onNodeWithText("On my way").performScrollTo().performClick(); rule.waitForIdle()
        assertEquals("respond s2 on_my_way 0", b.log.last())
        rule.onNodeWithContentDescription("Show Jonas how far away I am").performScrollTo().performClick(); rule.waitForIdle()
        rule.onNodeWithText("On my way").performScrollTo().performClick(); rule.waitForIdle()
        assertEquals("respond s2 on_my_way 0 distance", b.log.last())
    }

    @Test fun `an SOS from someone else offers to call them and to open directions to their position`() {
        val opened = mutableListOf<String>()
        val handler = object : androidx.compose.ui.platform.UriHandler { override fun openUri(uri: String) { opened += uri } }
        val pos = org.famlogic.core.api.models.SafetyPosition(12.0, 34.0, 25.0, "2026-12-23T10:00:00Z", true)
        val b = FakeSafety().apply {
            sosList = listOf(sosOf("s2", "Jonas", "m-2", "Lost my bag").copy(position = pos))
            phoneMap = mapOf("m-2" to "(555) 010-2030")
        }
        val m = model(b)
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(androidx.compose.ui.platform.LocalUriHandler provides handler) { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp).verticalScroll(rememberScrollState())) { SafetyCard(m) } } } }
        rule.waitForIdle()
        rule.onNodeWithText("Call Jonas").performScrollTo().performClick()
        rule.onNodeWithText("Directions to Jonas").performScrollTo().performClick()
        assertEquals("tel:5550102030", opened[0])
        org.junit.Assert.assertTrue(opened[1].startsWith("geo:") && opened[1].contains("?q="))
        assertEquals("", SafetyWords.phoneHref("12"))
        assertEquals("tel:+15550102030", SafetyWords.phoneHref("+1 (555) 010-2030"))
    }

    @Test fun `my own SOS can end or be sent again and a contact answers one`() {
        val b = FakeSafety().apply {
            sosList = listOf(
                sosOf("s1", "Mira", "m-1", recipients = listOf(SafetySosRecipient("m-2", "Jonas", SafetySosRecipient.State.sent, "2026-12-23T10:00:00Z", "on_my_way", 10, "x"))),
                sosOf("s2", "Jonas", "m-2", "Lost my bag"),
            )
        }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas: Sent, on the way, about 10 minutes").performScrollTo().assertExists()
        rule.onNodeWithText("I am OK").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("resolve s1", b.log.last())
        rule.onNodeWithText("Send again").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("sos '' false", b.log.last())
        rule.onNodeWithText("I have seen it").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("respond s2 seen 0", b.log.last())
        rule.onNodeWithContentDescription("Minutes until you get there").performScrollTo().performTextInput("12")
        rule.onNodeWithText("On my way").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("respond s2 on_my_way 12", b.log.last())
    }

    @Test fun `a nudge goes to the chosen person and is dismissed once seen`() {
        val b = FakeSafety().apply {
            nudgeList = listOf(SafetyNudge("n1", SafetyNudge.Kind.call_me, "Jonas", "m-2", "Mira", "m-1", "2026-12-23T10:00:00Z", false))
        }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas asks you to call").performScrollTo().assertExists()
        rule.onNodeWithText("Dismiss").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("see n1", b.log.last())
        rule.onNodeWithContentDescription("Nudge Ada").performScrollTo().performClick()
        rule.onNodeWithText("Heart").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("nudge m-3 heart", b.log.last())
        rule.onNodeWithText("Sent.").assertExists()
    }

    @Test fun `a lift is asked for with no position and answered or ended`() {
        val ride = SafetyRide("r1", "Jonas", "m-2", "At the pool", SafetyRide.Status.open, "2026-12-23T10:00:00Z", "2026-12-23T11:30:00Z",
            listOf(SafetyRideAnswer("m-1", "Mira", "", 0, SafetyRideAnswer.EtaState.unavailable, ""), SafetyRideAnswer("m-3", "Ada", "on_my_way", 1, SafetyRideAnswer.EtaState.stale, "x")))
        val b = FakeSafety().apply { rideList = listOf(ride) }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas asks for a lift: At the pool (open)").performScrollTo().assertExists()
        rule.onNodeWithText("Mira has not answered").assertExists()
        rule.onNodeWithText("Ada is on the way, about 1 minute, not updated for a while").assertExists()
        rule.onNodeWithContentDescription("Minutes until you get there").performScrollTo().performTextInput("7")
        rule.onNodeWithText("On my way").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("answer r1 on_my_way 7", b.log.last())
        rule.onNodeWithText("I cannot").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("answer r1 cannot 0", b.log.last())
        b.rideList = listOf(ride.copy(asker = "Mira", askerId = "m-1"))
        m.rideNote("By the school gate"); m.rideTo("m-2", true)
        rule.onNodeWithText("Ask for a lift").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("ride 'By the school gate' [m-2]", b.log.last())
        rule.onNodeWithText("I was picked up").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("end r1 true", b.log.last())
    }

    @Test fun `empty lists say what belongs`() {
        show(model(FakeSafety()))
        rule.waitForIdle()
        rule.onNodeWithText(SafetyWords.NO_ALERTS).performScrollTo().assertExists()
        rule.onNodeWithText(SafetyWords.NO_PLANS).assertExists()
        rule.onNodeWithText(SafetyWords.NOT_EMERGENCY).assertExists()
    }

    private fun fix(lat: Double) = org.famlogic.core.api.models.SafetyFix(lat = lat, lng = -1.5, accuracyM = 12.0, at = "2026-12-23T10:00:00Z")

    @Test fun `an SOS carries this phone's reading and the one before it, and a practice SOS carries none`() = kotlinx.coroutines.test.runTest {
        val b = FakeSafety()
        var n = 0
        val positions = org.famlogic.core.safety.PositionBody({ fix(51.0 + (n++) * 0.001) })
        val m = SafetyModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }, tick = {}, positions = positions, minute = { kotlinx.coroutines.awaitCancellation() }).also { it.open("g1", "m-1") }
        m.sosPractice(true); m.beginSos()
        assertEquals(null, b.sentPosition)
        m.sosPractice(false); m.beginSos()
        assertEquals(51.0, b.sentPosition!!.position!!.lat, 0.0)
        assertEquals(null, b.sentPosition!!.lastKnown)
        m.sosAgain(b.sosList.first())
        // The first minute's update also read the phone, so the one before is whichever reading came last.
        assertTrue(b.sentPosition!!.position!!.lat > b.sentPosition!!.lastKnown!!.lat)
        m.clear()
    }

    @Test fun `while my SOS is active the newest reading is sent again and nothing is sent without one`() {
        val b = FakeSafety()
        b.sosList = listOf(sosOf("s1", "Mira", "m-1"))
        val wake = kotlinx.coroutines.channels.Channel<Unit>(kotlinx.coroutines.channels.Channel.UNLIMITED)
        val m = SafetyModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }, tick = {}, positions = org.famlogic.core.safety.PositionBody({ fix(51.0) }), minute = { wake.receive() }).also { it.open("g1", "m-1") }
        assertEquals(1, b.shared.size)
        wake.trySend(Unit)
        assertEquals(2, b.shared.size)
        m.clear()
        val none = FakeSafety().also { it.sosList = listOf(sosOf("s1", "Mira", "m-1")) }
        SafetyModel({ none }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }, tick = {}, minute = { kotlinx.coroutines.awaitCancellation() }).also { it.open("g1", "m-1") }
        assertEquals(0, none.shared.size)
    }

    @Test fun `a position is told in words, live or last known, and never says why`() {
        val p = org.famlogic.core.api.models.SafetyPosition(lat = 51.5, lng = -1.25, accuracyM = 12.0, at = "2026-12-23T10:00:00Z", live = true)
        val zone = java.time.ZoneId.of("UTC")
        val spot = listOf(51.5, -1.25).joinToString(", ") { "%.5f".format(java.util.Locale.ROOT, it) }
        assertEquals("Where they are now: $spot, within about 12 metres, as of 10:00.", org.famlogic.core.safety.SafetyPositionWords.line(p, zone))
        assertEquals("Last known position: $spot, within about 12 metres, from 10:00. They may be somewhere else now.", org.famlogic.core.safety.SafetyPositionWords.line(p.copy(live = false), zone))
    }
}

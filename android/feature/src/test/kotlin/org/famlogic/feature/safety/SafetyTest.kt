package org.famlogic.feature.safety

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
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

private class FakeSafety : SafetyBackend {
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
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3000dp-xxhdpi")
class SafetyTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeSafety) = SafetyModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }).also { it.open("g1", "m-1") }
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

    @Test fun `empty lists say what belongs`() {
        show(model(FakeSafety()))
        rule.waitForIdle()
        rule.onNodeWithText(SafetyWords.NO_ALERTS).performScrollTo().assertExists()
        rule.onNodeWithText(SafetyWords.NO_PLANS).assertExists()
        rule.onNodeWithText(SafetyWords.NOT_EMERGENCY).assertExists()
    }
}

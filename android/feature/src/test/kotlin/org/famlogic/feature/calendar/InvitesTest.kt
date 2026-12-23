package org.famlogic.feature.calendar

import androidx.compose.runtime.getValue
import androidx.compose.runtime.collectAsState
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarInvite
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.calendar.InvitesModel
import org.famlogic.core.calendar.Rsvp
import org.famlogic.core.calendar.RsvpRules
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.famlogic.feature.shell.invite
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class InvitesTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun model(b: FakeCalendar, me: String, canEdit: Boolean, occurrence: String? = null) =
        InvitesModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", "e1", me, "m-g1", canEdit, occurrence)

    private fun show(m: InvitesModel, hasDate: Boolean = false) = rule.setContent {
        FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { InvitesSection(m, hasDate) } }
    }

    @Test fun `the summary counts answers and heads with guests`() {
        val list = listOf(
            invite("m-2", response = CalendarInvite.Response.attending, guests = 2),
            invite("m-3", response = CalendarInvite.Response.maybe),
            invite("m-4"),
        )
        assertEquals("1 attending (3 with guests), 1 maybe, 1 awaiting", RsvpRules.summary(list))
    }

    @Test fun `an answer for one date wins over the answer for the whole event`() {
        val inv = invite("m-2", response = CalendarInvite.Response.attending)
            .copy(dates = mapOf("2026-12-30" to org.famlogic.core.api.models.CalendarDateAnswer(org.famlogic.core.api.models.CalendarDateAnswer.Response.not_attending, 0)))
        assertEquals(Rsvp.NotAttending, RsvpRules.answerFor(inv, "2026-12-30").response)
        assertEquals(Rsvp.Attending, RsvpRules.answerFor(inv, "2026-12-31").response)
    }

    @Test fun `the organiser invites people and marks who is needed`() {
        val b = FakeCalendar()
        val m = model(b, "m-g1", true)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Invite Jonas").performClick()
        rule.onNodeWithContentDescription("Jonas is needed").performClick()
        rule.onNodeWithText("Save invitations").performClick()
        rule.waitForIdle()
        assertEquals(listOf(listOf("m-2" to true)), b.savedInvites)
        rule.onNodeWithText("Invitations saved.").assertExists()
        out.mkdirs()
        rule.onRoot().captureRoboImage(File(out, "invites-organiser-phone.png").path)
    }

    @Test fun `an answer deadline is set by the organiser and shown to everyone else`() {
        val b = FakeCalendar()
        val m = model(b, "m-g1", true)
        show(m)
        rule.waitForIdle()
        m.dueInput("2026-12-28 09:00")
        m.saveDue()
        rule.waitForIdle()
        assertEquals(java.time.LocalDateTime.of(2026, 12, 28, 9, 0).atZone(java.time.ZoneId.systemDefault()).toInstant(), b.rsvpDue!!.toInstant())
        rule.onNodeWithText("Deadline saved.").assertExists()
        m.dueInput(""); m.saveDue()
        rule.waitForIdle()
        assertEquals(null, b.rsvpDue)
        m.dueInput("soon"); m.saveDue()
        assertEquals("Enter the time as a date and hours and minutes, such as 2026-12-28 09:00.", m.state.value.error)

        val guest = FakeCalendar().apply { inviteList = listOf(invite("m-3")); rsvpDue = java.time.OffsetDateTime.parse("2026-12-28T09:00:00Z") }
        val g = model(guest, "m-3", false)
        rule.waitForIdle()
        assertTrue(org.famlogic.core.calendar.answerByText(g.state.value.dueAt ?: guest.rsvpDue).startsWith("Answer by "))
        assertEquals("", org.famlogic.core.calendar.answerByText(null))
    }

    @Test fun `an invited person answers for themselves`() {
        val b = FakeCalendar().apply { inviteList = listOf(invite("m-g1", response = CalendarInvite.Response.awaiting)) }
        val m = model(b, "m-g1", false)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Maybe").performClick()
        rule.waitForIdle()
        assertEquals(listOf(listOf(CalendarRsvpRequest.Response.maybe, 0, null)), b.rsvps)
        assertTrue(m.current() == Rsvp.Maybe)
    }

    @Test fun `someone not invited and not an editor sees nothing`() {
        val b = FakeCalendar().apply { inviteList = listOf(invite("m-2")) }
        val m = model(b, "m-3", false)
        show(m)
        rule.waitForIdle()
        assertFalse(m.state.value.visible)
        rule.onNodeWithText("Invitations").assertDoesNotExist()
    }
}

package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarProposal
import org.famlogic.core.api.models.CalendarProposalVote
import org.famlogic.core.calendar.ProposalWords
import org.famlogic.core.calendar.ProposalsModel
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
class ProposalsTest {
    @get:Rule val rule = createComposeRule()

    private fun one(votes: List<CalendarProposalVote>? = null, mine: CalendarProposal.MyVote? = null, clash: Boolean = false) =
        CalendarProposal("pr1", "e1", "2026-12-28T17:00:00", "m-g1", OffsetDateTime.parse("2026-12-23T08:00:00Z"), 2, 1, clash, null, null, "2026-12-28T18:00:00", mine, votes)

    private fun model(b: FakeCalendar, me: String, canEdit: Boolean) =
        ProposalsModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", "e1", me, canEdit, null, false, "2026-12-24T15:00:00", "2026-12-24T16:30:00", 7)

    private fun show(m: ProposalsModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ProposalsSection(m) } } }

    @Test fun `how a proposal stands reads as one plain line`() {
        assertEquals("2 yes, 1 no.", ProposalWords.standing(one()))
        assertEquals("2 yes, 1 no. You said yes. This overlaps something on your calendar.", ProposalWords.standing(one(mine = CalendarProposal.MyVote.yes, clash = true)))
        assertEquals("2026-12-29T10:30:00", ProposalWords.sameLength("2026-12-24T15:00:00", "2026-12-24T16:30:00", "2026-12-29T09:00:00"))
        assertEquals("", ProposalWords.sameLength("2026-12-24", "2026-12-25", "2026-12-29"))
    }

    @Test fun `a repeating event can change the time of every date`() {
        val b = FakeCalendar()
        val m = ProposalsModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", "e1", "m-g1", true, "2026-12-24T15:00:00", false, "2026-12-24T15:00:00", "2026-12-24T16:30:00", 7)
        assertEquals("2026-12-24T18:30:00", ProposalWords.everyDateStart("2026-12-24T15:00:00", "18:30"))
        assertEquals("", ProposalWords.everyDateStart("2026-12-24T15:00:00", "6pm"))
        assertTrue(m.canChangeEvery)
        m.everyDate(true)
        m.propose()
        assertEquals("Choose the new time first.", m.state.value.error)
        m.newTime("18:30")
        m.propose()
        assertEquals("propose 2026-12-24T18:30:00 2026-12-24T20:00:00 2026-12-24T15:00:00 every date", b.proposalLog.single())
        assertFalse(model(b, "m-g1", true).canChangeEvery)
    }

    @Test fun `someone who may edit proposes a time of the same length and sees who answered`() {
        val b = FakeCalendar().apply { proposalList = listOf(one(listOf(CalendarProposalVote("m-2", CalendarProposalVote.Vote.no, true)))) }
        val m = model(b, "m-g1", true)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Other times").assertExists()
        rule.onNodeWithText("Jonas: no, overlaps something of theirs").assertExists()
        m.`when`("2026-12-29 09:00")
        m.propose()
        rule.waitForIdle()
        assertEquals("propose 2026-12-29T09:00:00 2026-12-29T10:30:00 null", b.proposalLog.single())
        assertEquals("", m.state.value.when_)
        m.propose()
        assertEquals("Choose the new date and time first.", m.state.value.error)
    }

    @Test fun `an invited person answers and the organiser moves the event`() {
        val b = FakeCalendar().apply {
            inviteList = listOf(invite("m-2")); proposalList = listOf(one())
        }
        val guest = model(b, "m-2", false)
        show(guest)
        rule.waitForIdle()
        val label = ProposalWords.timeText("2026-12-28T17:00:00", "2026-12-28T18:00:00")
        rule.onNodeWithContentDescription("Works for me, $label").performClick()
        rule.waitForIdle()
        assertEquals("vote pr1 yes", b.proposalLog.last())
        rule.onNodeWithContentDescription("Move the event here, $label").assertDoesNotExist()
        val host = model(b, "m-g1", true)
        host.apply("pr1")
        assertEquals("apply pr1 7", b.proposalLog.last())
        assertTrue(host.state.value.applied)
        host.withdraw("pr1")
        assertEquals("withdraw pr1", b.proposalLog.last())
    }

    @Test fun `people who cannot edit see nothing when there are no proposals`() {
        show(model(FakeCalendar(), "m-2", false))
        rule.waitForIdle()
        rule.onNodeWithText("Other times").assertDoesNotExist()
    }
}

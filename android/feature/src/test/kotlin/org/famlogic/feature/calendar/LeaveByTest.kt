package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarLeaveBy
import org.famlogic.core.calendar.LeaveByModel
import org.famlogic.core.calendar.LeaveByWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class LeaveByTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeCalendar, canEdit: Boolean = true) = LeaveByModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", "e1", canEdit)
    private fun show(m: LeaveByModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { LeaveBySection(m) } } }

    @Test fun `the setting reads as one plain line`() {
        assertEquals("", LeaveByWords.text(CalendarLeaveBy()))
        assertEquals("20 min to get there, 10 min to get ready, 5 min to spare.", LeaveByWords.text(CalendarLeaveBy(20, 10, 5)))
        assertEquals("20 min to get there.", LeaveByWords.text(CalendarLeaveBy(20, 0, 0)))
    }

    @Test fun `minutes are checked before anything is sent`() {
        val b = FakeCalendar()
        val m = model(b)
        m.save()
        assertEquals("Give the minutes it takes to get there, 1 to 720, or choose a saved trip.", m.state.value.error)
        m.travel("800"); m.save()
        assertEquals("Give the minutes it takes to get there, 1 to 720, or choose a saved trip.", m.state.value.error)
        m.travel("20"); m.prep("300"); m.save()
        assertEquals("Getting ready is 0 to 240 minutes.", m.state.value.error)
        m.prep("10"); m.buffer("200"); m.save()
        assertEquals("Time to spare is 0 to 120 minutes.", m.state.value.error)
        assertEquals(emptyList<String>(), b.leaveLog)
    }

    @Test fun `typed minutes and a saved trip are saved and removed`() {
        val b = FakeCalendar()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Minutes to get there").performTextInput("20")
        rule.onNodeWithText("Save when to leave").performClick()
        rule.waitForIdle()
        assertEquals(listOf("20/null/null/null"), b.leaveLog)
        rule.onNodeWithText("Saved.").assertExists()
        rule.onNodeWithText("Use a saved trip").assertExists()
        rule.onNodeWithText("School run (25 min)").performClick()
        rule.onNodeWithText("Save when to leave", substring = true).performClick()
        rule.waitForIdle()
        assertEquals("null/t1/null/null", b.leaveLog.last())
        rule.onNodeWithText("Remove").performClick()
        rule.waitForIdle()
        assertEquals("clear", b.leaveLog.last())
        rule.onNodeWithText("Removed.").assertExists()
    }

    @Test fun `someone who cannot change the event only reads it`() {
        val b = FakeCalendar().apply { leave = CalendarLeaveBy(30, 10, 5) }
        show(model(b, canEdit = false))
        rule.waitForIdle()
        rule.onNodeWithText("30 min to get there, 10 min to get ready, 5 min to spare.").assertExists()
        rule.onNodeWithText("Save when to leave").assertDoesNotExist()
        val none = model(FakeCalendar(), canEdit = false)
        assertEquals(false, none.canEdit)
    }
}

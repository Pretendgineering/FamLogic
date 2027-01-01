package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Tasks that wait for other tasks. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w400dp-h800dp")
class WaitsTest {
    @get:Rule val rule = createComposeRule()

    @Test fun inWords() {
        val names = mapOf("a" to "Run the machine", "b" to "Buy pegs")
        assertNull(waitsText(emptyList(), false, names))
        assertEquals("waiting for Run the machine", waitsText(listOf("a"), true, names))
        assertEquals("after Run the machine and Buy pegs", waitsText(listOf("a", "b"), false, names))
        assertEquals("waiting for something else", waitsText(listOf("secret"), true, names)) // one this person can't see
    }

    @Test fun aWaitingChoreIsntDueNow() {
        val c = Chore(id = "c", title = "Hang it out", who = emptyList(), every = "", due = "2031-01-01", whenOfDay = "", stars = 0, notes = "", finished = false, done = emptyList())
        assertTrue(ChoreBoard.dueNow(c, "2031-01-01"))
        assertFalse(ChoreBoard.dueNow(c.copy(after = listOf("a"), waiting = true, notYet = true), "2031-01-01"))
    }

    @Test fun choosingOne() {
        var picked = ""
        rule.setContent { Column { AfterPicker(mapOf("a" to "Run the machine"), "gone") { picked = it } } }
        rule.onNodeWithText("Something else", substring = true).performClick()
        rule.onNodeWithText("Run the machine").performClick()
        assertEquals("a", picked)
    }
}

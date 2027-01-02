package io.github.pretendgineering.famlogic

import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Checklists that untick themselves. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w400dp-h800dp")
class ListResetsTest {
    @get:Rule val rule = createComposeRule()

    private val list = FamilyList("l1", "Packing", "list", emptyList(), emptyList())

    @Test fun inWords() {
        assertNull(resetsText(list))
        assertEquals("Resets every week, next 2031-01-06", resetsText(list.copy(resets = "week", resetsOn = "2031-01-06")))
        assertEquals("Resets the day after it's all done", resetsText(list.copy(resets = "done")))
        assertEquals("Resets 2031-01-02", resetsText(list.copy(resets = "done", resetsOn = "2031-01-02")))
    }

    @Test fun choosing() {
        var saved: Pair<String, String>? = null
        rule.setContent { ResetsDialog(list.copy(resets = "week", resetsOn = "2031-01-06", points = 5), onDismiss = {}) { e, o -> saved = e to o } }
        rule.onNodeWithText("Next: 2031-01-06").assertExists()
        rule.onNodeWithText("points can be earned again", substring = true).assertExists()
        rule.onNodeWithText("Every month").performClick()
        rule.onNodeWithText("Choose the first day…").assertExists() // another repeat starts from its own day
        rule.onNodeWithText("Save").performClick()
        assertEquals("month" to "", saved)
    }

    @Test fun onceDoneHasNoDay() {
        var saved: Pair<String, String>? = null
        rule.setContent { ResetsDialog(list.copy(resets = "week", resetsOn = "2031-01-06"), onDismiss = {}) { e, o -> saved = e to o } }
        rule.onNodeWithText("The day after it's all done").performClick()
        rule.onNodeWithText("Choose the first day…").assertDoesNotExist()
        rule.onNodeWithText("Save").performClick()
        assertEquals("done" to "", saved)
    }
}

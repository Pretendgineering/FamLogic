package io.github.pretendgineering.famlogic

import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** A list item with a link: tapping the link opens it and doesn't tick the item; tapping the
 *  item ticks it and doesn't open the link. A view-only item opens its link but can't be ticked. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class ListItemRowTest {
    @get:Rule val rule = createComposeRule()

    private var ticks = 0
    private val opened = mutableListOf<String>()

    private fun show(tickable: Boolean = true, url: String = "https://www.example.com/tent") = rule.setContent {
        ListItemRow("Tent pegs", done = false, url = url, sub = "", points = 0, big = false, tickable = tickable,
            onTick = { ticks++ }, onLongPress = {}, onOpenLink = { opened += it })
    }

    @Test fun linkOpensWithoutTicking() {
        show()
        rule.onNodeWithText("🔗 example.com").assertHasClickAction().performClick()
        rule.waitForIdle()
        assertEquals(listOf("https://www.example.com/tent"), opened)
        assertEquals(0, ticks)
    }

    @Test fun rowTicksWithoutOpening() {
        show()
        rule.onNodeWithText("Tent pegs").performClick()
        rule.waitForIdle()
        assertEquals(1, ticks)
        assertEquals(emptyList<String>(), opened)
    }

    @Test fun viewOnlyOpensButDoesntTick() {
        show(tickable = false)
        rule.onNodeWithText("Tent pegs").performClick()
        rule.onNodeWithText("🔗 example.com").performClick()
        rule.waitForIdle()
        assertEquals(0, ticks)
        assertEquals(1, opened.size)
    }

    @Test fun noLinkNoLinkTarget() {
        show(url = "")
        rule.onNodeWithText("Tent pegs").performClick()
        rule.waitForIdle()
        assertEquals(1, ticks)
        assertEquals(0, rule.onAllNodes(androidx.compose.ui.test.hasText("🔗", substring = true)).fetchSemanticsNodes().size)
    }
}

package org.famlogic.feature.home

import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.PageRule
import org.famlogic.core.home.PageRules
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.session.SavedHome
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeBackend
import org.famlogic.feature.shell.group
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class PageRulesTest {
    @get:Rule val rule = createComposeRule()

    private val everyDay = listOf("mon", "tue", "wed", "thu", "fri", "sat", "sun")
    private val twoPages = HomeGrid(4, 2, listOf(TileItem("a", "clock", 2, 1, 0, 0), TileItem("b", "group.summary", 2, 1, 2, 2)))

    private fun open(grid: HomeGrid, b: FakeBackend = FakeBackend(saved = SavedHome(1, false, grid))): Pair<HomeEditor, FakeBackend> {
        val editor = HomeEditor({ b }, CoroutineScope(Dispatchers.Unconfined), saveDelayMs = 0)
        editor.load("g1", Surface.Phone, UiMode.Standard)
        rule.setContent {
            val s by editor.state.collectAsState()
            FamTheme(UiPrefs(), systemDark = false) { HomeView(s, editor, group("g1", "Cedar family"), 0) }
        }
        rule.waitForIdle()
        return editor to b
    }

    @Test fun `a suggestion offers the page and Go to takes the person there`() {
        val (editor, _) = open(twoPages.copy(pageRules = PageRules("suggest", listOf(PageRule(1, everyDay)))))
        rule.onNodeWithText("Open Page 2?").assertExists()
        rule.onNodeWithText("Go to Page 2").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Open Page 2?").assertDoesNotExist()
        assertNull((editor.state.value as HomeState.Ready).goTo)
    }

    @Test fun `not now drops the suggestion and moves nothing`() {
        val (editor, b) = open(twoPages.copy(pageRules = PageRules("suggest", listOf(PageRule(1, everyDay)))))
        rule.onNodeWithText("Not now").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Open Page 2?").assertDoesNotExist()
        assertEquals(twoPages.items, (editor.state.value as HomeState.Ready).grid.items)
        assertEquals(0, b.saves.size)
    }

    @Test fun `automatic goes straight to the page without asking`() {
        val (editor, _) = open(twoPages.copy(pageRules = PageRules("automatic", listOf(PageRule(1, everyDay)))))
        rule.onNodeWithText("Open Page 2?").assertDoesNotExist()
        assertNull((editor.state.value as HomeState.Ready).goTo)
    }

    @Test fun `rules are chosen while arranging and saved with the layout`() {
        val (_, b) = open(twoPages)
        rule.onNodeWithText("Arrange").performClick()
        rule.onNodeWithText("Pages by time of day").performClick()
        rule.onNodeWithText("Suggest the page").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add a rule").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Rule 1", substring = false).assertExists()
        rule.onNodeWithText("Mon, Tue, Wed, Thu, Fri, 06:00 to 09:00").assertExists()
        rule.onNodeWithContentDescription("Rule 1 on Sat").performClick()
        rule.waitForIdle()
        val saved = b.saves.last().pageRules!!
        assertEquals("suggest", saved.mode)
        assertEquals(listOf("mon", "tue", "wed", "thu", "fri", "sat"), saved.rules.single().days)
        assertEquals(twoPages.items, b.saves.last().items)
        rule.onNodeWithText("Remove rule 1").performClick()
        rule.waitForIdle()
        assertEquals(0, b.saves.last().pageRules!!.rules.size)
    }
}

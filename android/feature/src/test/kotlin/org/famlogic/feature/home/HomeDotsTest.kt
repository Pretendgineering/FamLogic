package org.famlogic.feature.home

import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.session.SavedHome
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeBackend
import org.famlogic.feature.shell.group
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class HomeDotsTest {
    @get:Rule val rule = createComposeRule()

    @Test fun `a new Home is two columns by eight rows on a phone and four by six on a tablet`() {
        assertEquals(2 to 8, Surface.Phone.columns to Surface.Phone.pageRows)
        assertEquals(4 to 6, Surface.Tablet.columns to Surface.Tablet.pageRows)
        assertEquals(4 to 6, Surface.Desktop.columns to Surface.Desktop.pageRows)
    }

    @Test fun `pages are dots named for their page and each one can be pressed`() {
        val grid = HomeGrid(2, 1, listOf(TileItem("a", "clock", 2, 1, 0, 0), TileItem("b", "group.summary", 2, 1, 0, 1)), pageNames = listOf("Mornings"))
        val b = FakeBackend(saved = SavedHome(1, false, grid))
        val editor = HomeEditor({ b }, CoroutineScope(Dispatchers.Unconfined), saveDelayMs = 0)
        editor.load("g1", Surface.Phone, UiMode.Standard)
        rule.setContent {
            val s by editor.state.collectAsState()
            FamTheme(UiPrefs(), systemDark = false) { HomeView(s, editor, group("g1", "Cedar family"), 0) }
        }
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Mornings").assertExists()
        rule.onNodeWithContentDescription("Page 2").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Home pages").assertExists()
    }
}

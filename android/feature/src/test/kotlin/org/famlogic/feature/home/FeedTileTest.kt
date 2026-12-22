package org.famlogic.feature.home

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.FeedPost
import org.famlogic.core.feed.FeedState
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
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
@Config(sdk = [35], qualifiers = "w390dp-h900dp-xxhdpi")
class FeedTileTest {
    @get:Rule val rule = createComposeRule()
    private var opened = 0

    private fun post(id: String, text: String) = FeedPost(id = id, revision = 1, author = "m1", text = text, pinned = false, posted = OffsetDateTime.parse("2026-12-22T10:00:00Z"))
    private fun home(feed: FeedState, w: Int = 4) {
        val grid = HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, listOf(TileItem("a", "feed", w, 2, 0, 0)))
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { HomeView(HomeState.Ready(grid, managed = false, saved = true), editor, group("g1", "Cedar family"), 0, feed = feed, onOpenFeed = { opened++ }) } }
        rule.waitForIdle()
    }
    private val two = FeedState(loaded = true, names = mapOf("m1" to "Mira Cedar"), posts = listOf(post("p1", "Soup tonight"), post("p2", "Dentist Thursday")))

    @Test fun `a wide tile shows the newest two posts and opens the feed`() {
        home(two)
        rule.onNodeWithText("Soup tonight").assertExists()
        rule.onNodeWithText("Dentist Thursday").assertExists()
        rule.onNodeWithText("Soup tonight").performClick()
        assertEquals(1, opened)
    }

    @Test fun `a narrow tile shows one post`() {
        home(two, w = 2)
        rule.onNodeWithText("Soup tonight").assertExists()
        rule.onNodeWithText("Dentist Thursday").assertDoesNotExist()
    }

    @Test fun `an empty or failed feed says so`() {
        home(FeedState(loaded = true))
        rule.onNodeWithText("No posts yet").assertExists()
    }
}

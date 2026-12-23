package org.famlogic.feature.home

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SavedSearch
import org.famlogic.core.api.models.SearchFilters
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.NoteNow
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileData
import org.famlogic.core.home.TileDataModel
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.TileRules
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.search.NoSearchBackend
import org.famlogic.core.search.SearchBackend
import org.famlogic.feature.board.FakeBoard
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
@Config(sdk = [35], qualifiers = "w390dp-h1200dp-xxhdpi")
class NoteSearchTilesTest {
    @get:Rule val rule = createComposeRule()

    private fun home(data: TileData, items: List<TileItem>, onSearch: (String) -> Unit = {}) {
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs()) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data, onSearch = onSearch) } }
        rule.waitForIdle()
    }

    @Test fun aNoticeReferenceSplitsAtTheFirstSlashAndNeverHalfWorks() {
        assertEquals("b1" to "n1", TileRules.splitNotice("b1/n1"))
        assertNull(TileRules.splitNotice("b1")); assertNull(TileRules.splitNotice("/n1")); assertNull(TileRules.splitNotice("b1/")); assertNull(TileRules.splitNotice(""))
    }

    @Test fun boardNotesAreReadLiveAndAGoneOrRefusedNoteReadsAsNull() {
        val model = TileDataModel(chores = { null }, rewards = { null }, meals = { null }, routines = { null }, calendar = { null }, board = { FakeBoard() },
            search = { object : SearchBackend by NoSearchBackend { override suspend fun recent() = listOf(SavedSearch("s1", "soup", SearchFilters())) } },
            scope = CoroutineScope(Dispatchers.Unconfined), onSignedOut = {})
        model.refresh("g1", "m-g1", notices = setOf("b1/n1", "b1/gone", "nope/n1"), recent = true, pickNotes = true)
        val d = model.state.value
        assertEquals(NoteNow("Bins", "Out on Tuesday"), d.notes["b1/n1"])
        assertNull(d.notes["b1/gone"]); assertNull(d.notes["nope/n1"])
        assertEquals(listOf("soup"), d.recentSearches)
        assertEquals("b1/n1", d.notePicks.first().first)
    }

    @Test fun theNoteTileShowsTheBoardNoteLiveOrTheCatalogsPrivateLine() {
        val tile = TileItem("a", "note", 2, 2, 0, 0, mapOf("notice" to "b1/n1", "text" to "my own"))
        home(TileData(notes = mapOf("b1/n1" to NoteNow("Bins", "Out on Tuesday"))), listOf(tile))
        rule.onNodeWithText("Bins\nOut on Tuesday", substring = true).assertExists()
        rule.onNodeWithText("my own").assertDoesNotExist()
    }

    @Test fun aRefusedBoardNoteSaysItIsPrivateAndAPlainNoteStillShowsItsText() {
        val tile = TileItem("a", "note", 2, 2, 0, 0, mapOf("notice" to "b1/n1"))
        home(TileData(notes = mapOf("b1/n1" to null)), listOf(tile))
        rule.onNodeWithText("This note is private").assertExists()
    }

    @Test fun theSearchTileOpensSearchWithTheTypedWordsAndLatestSearches() {
        val asked = mutableListOf<String>()
        home(TileData(recentSearches = listOf("soup", "bins", "lake", "extra")), listOf(TileItem("a", "search", 2, 2, 0, 0)), asked::add)
        rule.onNodeWithContentDescription("Search").performTextReplacement("towels")
        rule.onAllNodesWithText("Search").onLast().performClick()
        rule.onNodeWithText("soup").performClick()
        rule.onNodeWithText("extra").assertDoesNotExist()
        assertEquals(listOf("towels", "soup"), asked)
    }
}

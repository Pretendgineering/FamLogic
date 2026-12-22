package org.famlogic.feature.board

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Board
import org.famlogic.core.api.models.BoardNotice
import org.famlogic.core.api.models.CalendarAudience
import org.famlogic.core.api.models.CreateBoardNoticeRequest
import org.famlogic.core.board.BoardBackend
import org.famlogic.core.board.BoardModel
import org.famlogic.core.board.BoardWords
import org.famlogic.core.board.NoBoardBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun notice(id: String, board: String, title: String, text: String, p: BoardNotice.Priority = BoardNotice.Priority.normal, pinned: Boolean = false, at: String = "2026-12-22T10:00:00Z") =
    BoardNotice(id, 1, board, "m-g1", title, text, p, pinned, OffsetDateTime.parse(at), canRemove = true, required = false, acknowledged = false, acknowledgedBy = emptyList())

class FakeBoard(var offline: Boolean = false, var canMake: Boolean = true, var canPostHere: Boolean = true) : BoardBackend by NoBoardBackend {
    val log = mutableListOf<String>()
    val boards = mutableListOf(
        Board("b1", 1, "Family", "m-g1", false, CalendarAudience(CalendarAudience.Kind.everyone), canPost = true, canRemove = true),
        Board("b2", 1, "My list", "m-g1", true, CalendarAudience(CalendarAudience.Kind.selected), canPost = true, canRemove = true),
    )
    val all = mutableListOf(
        notice("n1", "b1", "Bins", "Out on Tuesday", at = "2026-12-20T10:00:00Z"),
        notice("n2", "b1", "Power cut", "Friday 9 to 11", BoardNotice.Priority.urgent),
        notice("n3", "b2", "", "Buy stamps", BoardNotice.Priority.low, pinned = true),
    )
    override suspend fun boards(groupId: String): org.famlogic.core.board.BoardsView {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        return org.famlogic.core.board.BoardsView(boards.map { it.copy(canPost = canPostHere) }, canMake, canMake)
    }
    override suspend fun notices(groupId: String, boardId: String) = all.filter { it.boardId == boardId }
    override suspend fun names(groupId: String) = mapOf("m-g1" to "Mira Cedar")
    override suspend fun createBoard(groupId: String, name: String, shared: Boolean): Board {
        log += "board $name shared=$shared"
        return Board("b9", 1, name, "m-g1", false, CalendarAudience(CalendarAudience.Kind.everyone), canPost = true, canRemove = true).also { boards += it }
    }
    override suspend fun deleteBoard(groupId: String, boardId: String) { log += "delete board $boardId"; boards.removeAll { it.id == boardId } }
    override suspend fun post(groupId: String, boardId: String, request: CreateBoardNoticeRequest): BoardNotice {
        log += "post $boardId title=${request.title} priority=${request.priority?.value} pinned=${request.pinned} expires=${request.expires}"
        return notice("n9", boardId, request.title.orEmpty(), request.text).also { all += it }
    }
    override suspend fun remove(groupId: String, noticeId: String) { log += "remove $noticeId"; all.removeAll { it.id == noticeId } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class BoardTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: BoardBackend) = BoardModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    @Test fun importanceIsPinnedThenUrgentThenNewest() {
        val order = FakeBoard().all.sortedWith(BoardWords.byImportance).map { it.id }
        assertEquals(listOf("n3", "n2", "n1"), order)
        assertEquals("Only me", BoardWords.audience(FakeBoard().boards[1]))
        assertEquals("Everyone in the group", BoardWords.audience(FakeBoard().boards[0]))
        assertNull(BoardWords.expiry(""))
        assertEquals(OffsetDateTime.parse("2026-12-24T00:00:00Z"), BoardWords.expiry("2026-12-24"))
    }

    @Test fun showsBoardsNoticesAndTheTileList() {
        val m = model(FakeBoard())
        rule.setContent { FamTheme(UiPrefs()) { BoardScreen(m, {}) } }
        rule.onNodeWithText("Everyone in the group", substring = true).assertExists()
        rule.onNodeWithText("Bins").assertExists()
        rule.onAllNodesWithText("Urgent").onFirst().assertExists()
        assertEquals(listOf("n3", "n2", "n1"), m.state.value.top.map { it.id })
    }

    @Test fun postingANoticeSendsItsSettings() {
        val b = FakeBoard()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { BoardScreen(m, {}) } }
        rule.onNodeWithContentDescription("Title (optional)").performTextReplacement("Soup")
        rule.onNodeWithContentDescription("Notice").performTextReplacement("Soup is on the stove")
        rule.onAllNodesWithText("Urgent").onFirst().performClick()
        rule.onNodeWithText("Pin to the top").performClick()
        rule.onNodeWithText("Post notice").performClick()
        assertEquals(listOf("post b1 title=Soup priority=urgent pinned=true expires=null"), b.log)
        rule.onNodeWithText("Soup is on the stove").assertExists()
    }

    @Test fun withoutPermissionsThereAreNoPostOrMakeControls() {
        val m = model(FakeBoard(canMake = false, canPostHere = false))
        rule.setContent { FamTheme(UiPrefs()) { BoardScreen(m, {}) } }
        rule.onNodeWithText("Bins").assertExists()
        rule.onNodeWithText("Post notice").assertDoesNotExist()
        rule.onNodeWithText("Make board").assertDoesNotExist()
    }

    @Test fun anEmptyNoticeCannotBePosted() {
        val m = model(FakeBoard())
        assertTrue(!m.canPost())
    }

    @Test fun removingANoticeAndMakingAndRemovingABoard() {
        val b = FakeBoard()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { BoardScreen(m, {}) } }
        rule.onNodeWithContentDescription("Remove notice Bins").performClick()
        rule.onNodeWithText("Bins").assertDoesNotExist()
        rule.onNodeWithContentDescription("New board name").performTextReplacement("Chores")
        rule.onNodeWithText("Make board").performClick()
        assertEquals("b9", m.state.value.current)
        rule.onNodeWithText("Remove this board").performClick()
        assertEquals(listOf("remove n1", "board Chores shared=true", "delete board b9"), b.log)
    }

    @Test fun offlineShowsTheError() {
        val m = model(FakeBoard(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { BoardScreen(m, {}) } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
        rule.onNodeWithText("No boards yet. Make one below.").assertDoesNotExist()
    }
}

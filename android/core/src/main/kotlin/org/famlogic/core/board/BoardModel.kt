package org.famlogic.core.board

import java.io.IOException
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.BoardApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Board
import org.famlogic.core.api.models.BoardNotice
import org.famlogic.core.api.models.CalendarAudience
import org.famlogic.core.api.models.CreateBoardNoticeRequest
import org.famlogic.core.api.models.CreateBoardRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What the Bulletin Board shows (the same as web/src/boardscreen/boardscreen.ts). */
object BoardWords {
    fun priority(p: BoardNotice.Priority) = when (p) {
        BoardNotice.Priority.urgent -> "Urgent"
        BoardNotice.Priority.normal -> "Normal"
        BoardNotice.Priority.low -> "Low"
    }

    private fun rank(p: BoardNotice.Priority) = when (p) { BoardNotice.Priority.urgent -> 0; BoardNotice.Priority.normal -> 1; BoardNotice.Priority.low -> 2 }

    /** Pinned first, then urgent to low, then newest. */
    val byImportance = Comparator<BoardNotice> { a, b ->
        when {
            a.pinned != b.pinned -> if (a.pinned) -1 else 1
            rank(a.priority) != rank(b.priority) -> rank(a.priority) - rank(b.priority)
            else -> b.posted.compareTo(a.posted)
        }
    }

    /** "Until 24 December", or nothing for a notice that stays. */
    fun expired(expires: OffsetDateTime?): String =
        if (expires == null) "" else "Expired " + expires.format(DateTimeFormatter.ofPattern("d MMMM", Locale.getDefault()))

    fun until(expires: OffsetDateTime?): String =
        if (expires == null) "" else "Until " + expires.format(DateTimeFormatter.ofPattern("d MMMM", Locale.getDefault()))

    fun audience(b: Board): String = when {
        b.`private` -> "Only me"
        b.audience.kind == CalendarAudience.Kind.everyone -> "Everyone in the group"
        else -> "Chosen people"
    }

    fun boardLine(b: Board) = "${b.name} (${audience(b)})"

    /** A blank date stays up; "2026-12-24" is taken down at the start of that day, as on the web. */
    /** "23 Dec 2026, 9:00 AM" for an acknowledge-by time. */
    fun ackBy(t: OffsetDateTime): String =
        DateTimeFormatter.ofLocalizedDateTime(java.time.format.FormatStyle.MEDIUM, java.time.format.FormatStyle.SHORT).withLocale(Locale.getDefault()).format(t.atZoneSameInstant(java.time.ZoneId.systemDefault()))

    fun expiry(date: String): OffsetDateTime? =
        runCatching { LocalDate.parse(date.trim()).atStartOfDay().atOffset(ZoneOffset.UTC) }.getOrNull()
}

/** The boards this person can read, and what they may make. */
data class BoardsView(val boards: List<Board>, val canMakeShared: Boolean, val canMakePrivate: Boolean)

interface BoardBackend {
    suspend fun boards(groupId: String): BoardsView
    suspend fun notices(groupId: String, boardId: String): List<BoardNotice>
    suspend fun names(groupId: String): Map<String, String>
    suspend fun createBoard(groupId: String, name: String, shared: Boolean): Board
    suspend fun deleteBoard(groupId: String, boardId: String)
    suspend fun post(groupId: String, boardId: String, request: CreateBoardNoticeRequest): BoardNotice
    suspend fun remove(groupId: String, noticeId: String)
    /** Whether I may acknowledge notices on this board. Seeing a notice never counts as acknowledging it. */
    suspend fun canAcknowledge(groupId: String, boardId: String): Boolean = false
    suspend fun acknowledge(groupId: String, noticeId: String) { error("no server") }
    /** Events coming up that a notice can be taken down with, as (id, label). */
    suspend fun events(groupId: String): List<Pair<String, String>> = emptyList()
    /** Expired notices on a board, newest first. Expiring never deletes a notice; this is where it can still be read. */
    suspend fun archive(groupId: String, boardId: String): List<BoardNotice> = emptyList()
}

object NoBoardBackend : BoardBackend {
    override suspend fun boards(groupId: String): BoardsView = BoardsView(emptyList(), false, false)
    override suspend fun notices(groupId: String, boardId: String): List<BoardNotice> = emptyList()
    override suspend fun names(groupId: String): Map<String, String> = emptyMap()
    override suspend fun createBoard(groupId: String, name: String, shared: Boolean): Board = error("no server")
    override suspend fun deleteBoard(groupId: String, boardId: String) = error("no server")
    override suspend fun post(groupId: String, boardId: String, request: CreateBoardNoticeRequest): BoardNotice = error("no server")
    override suspend fun remove(groupId: String, noticeId: String) = error("no server")
}

class ApiBoardBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : BoardBackend {
    private val api = BoardApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun boards(groupId: String) = guarded { api.listBoards(groupId).let { BoardsView(it.boards, it.canMakeShared, it.canMakePrivate) } }
    override suspend fun notices(groupId: String, boardId: String) = guarded { api.listBoardNotices(groupId, boardId).notices }
    override suspend fun names(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun createBoard(groupId: String, name: String, shared: Boolean) =
        guarded { api.createBoard(groupId, CreateBoardRequest(name, newChangeId(), if (shared) CalendarAudience(CalendarAudience.Kind.everyone) else null)) }
    override suspend fun deleteBoard(groupId: String, boardId: String) = guarded { api.deleteBoard(groupId, boardId) }
    override suspend fun post(groupId: String, boardId: String, request: CreateBoardNoticeRequest) = guarded { api.createBoardNotice(groupId, boardId, request) }
    override suspend fun remove(groupId: String, noticeId: String) = guarded { api.deleteBoardNotice(groupId, noticeId) }
    override suspend fun canAcknowledge(groupId: String, boardId: String) = guarded { api.listBoardNotices(groupId, boardId).canInteract }
    override suspend fun acknowledge(groupId: String, noticeId: String) = guarded { api.acknowledgeBoardNotice(groupId, noticeId) }
    override suspend fun archive(groupId: String, boardId: String) = guarded { api.listArchivedBoardNotices(groupId, boardId).notices }
    override suspend fun events(groupId: String): List<Pair<String, String>> = guarded {
        val from = OffsetDateTime.now(); val to = from.plusDays(60)
        val day = DateTimeFormatter.ofPattern("d MMM", Locale.getDefault())
        org.famlogic.core.api.apis.CalendarApi(baseUrl, client).listCalendarOccurrences(groupId, from, to).occurrences
            .filter { it.derived != true }.distinctBy { it.eventId }.map { it.eventId to "${it.title}, ${day.format(it.start)}" }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class BoardState(
    val loaded: Boolean = false,
    val boards: List<Board> = emptyList(),
    val current: String = "",
    val notices: List<BoardNotice> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val boardName: String = "",
    val shared: Boolean = true,
    val title: String = "",
    val text: String = "",
    val priority: BoardNotice.Priority = BoardNotice.Priority.normal,
    val pinned: Boolean = false,
    val expires: String = "",
    /** Ask people to acknowledge the notice, optionally by a time. */
    val required: Boolean = false,
    val ackBy: String = "",
    /** Take the notice down with an event: its id and whether at its start or end. */
    val eventId: String = "",
    val eventAt: CreateBoardNoticeRequest.EventAt = CreateBoardNoticeRequest.EventAt.end,
    val events: List<Pair<String, String>> = emptyList(),
    val canAcknowledge: Boolean = false,
    val busy: Boolean = false,
    val failed: Boolean = false,
    val canMakeShared: Boolean = false,
    val canMakePrivate: Boolean = false,
    val error: String = "",
    /** The Home tile: the most important notices across the boards this person can read. */
    val top: List<BoardNotice> = emptyList(),
    val topLoaded: Boolean = false,
    val topFailed: Boolean = false,
    /** The open board's expired notices, once asked for; null while hidden. */
    val archive: List<BoardNotice>? = null,
) {
    val board: Board? get() = boards.firstOrNull { it.id == current }
    fun nameOf(id: String) = names[id] ?: "Someone"
}

/** The Bulletin Board: named boards, each with its own audience, holding notices that stay until they expire or are removed. The server decides who may read, post and remove. */
class BoardModel(
    private val backend: () -> BoardBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(BoardState())
    val state: StateFlow<BoardState> = _state
    var groupId: String? = null
        private set
    /** My membership id, for "Nobody has acknowledged this yet" on my own notices. */
    var me: String = ""
        private set
    private var changeKey = 0

    fun open(groupId: String, membershipId: String = me) {
        me = membershipId
        if (this.groupId != groupId) _state.value = BoardState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = BoardState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val view = b.boards(g)
            val boards = view.boards
            val names = runCatching { b.names(g) }.getOrDefault(_state.value.names)
            val current = if (boards.any { it.id == _state.value.current }) _state.value.current else boards.firstOrNull()?.id.orEmpty()
            val notices = if (current.isEmpty()) emptyList() else b.notices(g, current)
            val interact = notices.any { it.required } && runCatching { b.canAcknowledge(g, current) }.getOrDefault(false)
            val events = if (boards.any { it.canPost }) runCatching { b.events(g) }.getOrDefault(emptyList()) else emptyList()
            val top = boards.take(5).flatMap { b.notices(g, it.id) }.sortedWith(BoardWords.byImportance)
            _state.update { it.copy(loaded = true, failed = false, canMakeShared = view.canMakeShared, canMakePrivate = view.canMakePrivate, boards = boards, names = names, current = current, notices = notices, canAcknowledge = interact, events = events, top = top, topLoaded = true, topFailed = false, error = "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loaded = true, failed = true, topLoaded = true, topFailed = true) }
            problem(e, "Could not load the boards.")
        }
    }

    fun reload() { scope.launch { load() } }

    /** Shows or hides the open board's expired notices. */
    fun toggleArchive() {
        val s = _state.value
        if (s.archive != null) { _state.update { it.copy(archive = null) }; return }
        val g = groupId ?: return
        if (s.current.isEmpty()) return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.archive(g, s.current)
                _state.update { it.copy(archive = list, error = "") }
            } catch (e: ShellProblem) { problem(e, "Could not load the expired notices.") }
        }
    }

    fun pick(boardId: String) {
        _state.update { it.copy(current = boardId, archive = null) }
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.notices(g, boardId)
                val interact = list.any { it.required } && runCatching { b.canAcknowledge(g, boardId) }.getOrDefault(false)
                _state.update { it.copy(notices = list, canAcknowledge = interact, error = "") }
            } catch (e: ShellProblem) { problem(e, "Could not load the notices.") }
        }
    }

    fun edit(f: (BoardState) -> BoardState) = _state.update(f)
    fun canPost(s: BoardState = _state.value) = s.board != null && s.text.isNotBlank()

    fun makeBoard() {
        val g = groupId ?: return
        val s = _state.value
        if (s.boardName.isBlank() || s.busy || !(s.canMakeShared || s.canMakePrivate)) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val made = b.createBoard(g, s.boardName.trim(), if (s.canMakePrivate) s.shared else true)
                _state.update { it.copy(boardName = "", current = made.id) }
                load()
            } catch (e: ShellProblem) { problem(e, "Could not make that board.") }
            _state.update { it.copy(busy = false) }
        }
    }

    fun removeBoard() {
        val g = groupId ?: return
        val id = _state.value.board?.id ?: return
        _state.update { it.copy(error = "", current = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try { b.deleteBoard(g, id); load() } catch (e: ShellProblem) { problem(e, "Could not remove that board.") }
        }
    }

    fun post() {
        val g = groupId ?: return
        val s = _state.value
        val board = s.board ?: return
        if (!canPost(s) || s.busy) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val deadline = if (s.required && s.ackBy.isNotBlank()) org.famlogic.core.calendar.WallTime.parse(s.ackBy, false)?.atZone(java.time.ZoneId.systemDefault())?.toOffsetDateTime() else null
                if (s.required && s.ackBy.isNotBlank() && deadline == null) {
                    _state.update { it.copy(busy = false, error = "Enter the time as a date and hours and minutes, such as 2026-12-28 09:00.") }
                    return@launch
                }
                b.post(g, board.id, CreateBoardNoticeRequest(
                    text = s.text.trim(), changeId = newChangeId(), title = s.title.trim().ifEmpty { null },
                    priority = CreateBoardNoticeRequest.Priority.valueOf(s.priority.name), pinned = if (s.pinned) true else null,
                    required = if (s.required) true else null,
                    expires = if (s.eventId.isEmpty()) BoardWords.expiry(s.expires) else null,
                    event = s.eventId.ifEmpty { null }, eventAt = if (s.eventId.isEmpty()) null else s.eventAt,
                    ackDeadline = deadline,
                ))
                _state.update { it.copy(title = "", text = "", expires = "", ackBy = "", eventId = "", required = false, priority = BoardNotice.Priority.normal, pinned = false) }
                load()
            } catch (e: ShellProblem) { problem(e, "Could not post that.") }
            _state.update { it.copy(busy = false) }
        }
    }

    /** "I have read this": marks the notice acknowledged for me. */
    fun acknowledge(n: BoardNotice) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.acknowledge(g, n.id)
                _state.update { s -> s.copy(notices = s.notices.map { if (it.id == n.id) it.copy(acknowledged = true) else it }) }
            } catch (e: ShellProblem) { problem(e, "Could not do that.") }
        }
    }

    fun remove(n: BoardNotice) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.remove(g, n.id)
                _state.update { s -> s.copy(notices = s.notices.filter { it.id != n.id }, top = s.top.filter { it.id != n.id }) }
            } catch (e: ShellProblem) { problem(e, "Could not remove that.") }
        }
    }
}

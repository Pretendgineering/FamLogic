package org.famlogic.core.feed

import java.io.IOException
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.FeedApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateFeedPostRequest
import org.famlogic.core.api.models.FeedComment
import org.famlogic.core.api.models.FeedPost
import org.famlogic.core.api.models.FeedReaction
import org.famlogic.core.api.models.CreateFeedCommentRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What the Family Feed shows for a post (the same as web/src/feedscreen/feedscreen.ts). */
object FeedWords {
    data class Day(val heading: String, val posts: List<FeedPost>)

    /** "Today", "Yesterday" or "Tuesday, 22 December". */
    fun dayHeading(posted: OffsetDateTime, zone: ZoneId, today: LocalDate): String {
        val d = posted.atZoneSameInstant(zone).toLocalDate()
        return when (d) {
            today -> "Today"
            today.minusDays(1) -> "Yesterday"
            else -> d.format(DateTimeFormatter.ofPattern("EEEE, d MMMM", Locale.getDefault()))
        }
    }

    /** Posts grouped under day headings, in the order given. Pinned posts sit first, under their own heading. */
    fun grouped(posts: List<FeedPost>, zone: ZoneId, today: LocalDate): List<Day> {
        val out = mutableListOf<Day>()
        fun add(heading: String, p: FeedPost) {
            val last = out.lastOrNull()
            if (last != null && last.heading == heading) out[out.size - 1] = last.copy(posts = last.posts + p) else out += Day(heading, listOf(p))
        }
        for (p in posts.filter { it.pinned }) add("Pinned", p)
        for (p in posts.filter { !it.pinned }) add(dayHeading(p.posted, zone, today), p)
        return out
    }

    /** The oldest unpinned post's time, to ask for the page before it. */
    fun pageBefore(posts: List<FeedPost>): OffsetDateTime? = posts.filter { !it.pinned }.minOfOrNull { it.posted }

    /** The reactions a person can give, in the web's order. */
    val reactions: List<Pair<FeedReaction.Kind, String>> = listOf(
        FeedReaction.Kind.like to "Like", FeedReaction.Kind.love to "Love", FeedReaction.Kind.laugh to "Funny",
        FeedReaction.Kind.wow to "Wow", FeedReaction.Kind.sad to "Sad", FeedReaction.Kind.thanks to "Thanks",
    )

    /** A post's reactions after I add or take back one, without asking the server again. */
    fun withReaction(list: List<FeedReaction>, kind: FeedReaction.Kind, on: Boolean): List<FeedReaction> {
        val out = list.toMutableList()
        val i = out.indexOfFirst { it.kind == kind }
        if (i < 0) { if (on) out += FeedReaction(kind, 1, true) }
        else if (on && !out[i].mine) out[i] = out[i].copy(count = out[i].count + 1, mine = true)
        else if (!on && out[i].mine) out[i] = out[i].copy(count = out[i].count - 1, mine = false)
        val order = reactions.map { it.first }
        return out.filter { it.count > 0 }.sortedBy { order.indexOf(it.kind) }
    }

    fun commentsLabel(n: Int) = if (n == 0) "Comment" else if (n == 1) "1 comment" else "$n comments"

    fun timeOf(posted: OffsetDateTime, zone: ZoneId): String =
        posted.atZoneSameInstant(zone).format(java.time.format.DateTimeFormatter.ofLocalizedTime(java.time.format.FormatStyle.SHORT))
}

/** A page of posts, and whether this person may post. */
data class FeedPage(val posts: List<FeedPost>, val canPost: Boolean, val canInteract: Boolean = false)

interface FeedBackend {
    suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int): FeedPage
    suspend fun names(groupId: String): Map<String, String>
    suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String)
    suspend fun delete(groupId: String, postId: String)
    suspend fun react(groupId: String, postId: String, kind: FeedReaction.Kind, on: Boolean): Unit = error("no server")
    suspend fun comments(groupId: String, postId: String): List<FeedComment> = emptyList()
    suspend fun comment(groupId: String, postId: String, text: String, changeId: String): FeedComment = error("no server")
    suspend fun deleteComment(groupId: String, commentId: String): Unit = error("no server")
}

object NoFeedBackend : FeedBackend {
    override suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int): FeedPage = FeedPage(emptyList(), false)
    override suspend fun names(groupId: String): Map<String, String> = emptyMap()
    override suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String) = error("no server")
    override suspend fun delete(groupId: String, postId: String) = error("no server")
}

class ApiFeedBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : FeedBackend {
    private val api = FeedApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int) = guarded { api.listFeedPosts(groupId, before, limit).let { FeedPage(it.posts, it.canPost, it.canInteract) } }
    override suspend fun names(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String) {
        guarded { api.createFeedPost(groupId, CreateFeedPostRequest(text, changeId, if (pinned) true else null)) }
    }
    override suspend fun delete(groupId: String, postId: String) = guarded { api.deleteFeedPost(groupId, postId) }
    override suspend fun react(groupId: String, postId: String, kind: FeedReaction.Kind, on: Boolean) = guarded {
        if (on) api.addFeedReaction(groupId, postId, FeedApi.KindAddFeedReaction.entries.first { it.value == kind.value })
        else api.removeFeedReaction(groupId, postId, FeedApi.KindRemoveFeedReaction.entries.first { it.value == kind.value })
    }
    override suspend fun comments(groupId: String, postId: String) = guarded { api.listFeedComments(groupId, postId).comments }
    override suspend fun comment(groupId: String, postId: String, text: String, changeId: String) = guarded { api.createFeedComment(groupId, postId, CreateFeedCommentRequest(text, changeId)) }
    override suspend fun deleteComment(groupId: String, commentId: String) = guarded { api.deleteFeedComment(groupId, commentId) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class FeedState(
    val loaded: Boolean = false,
    val posts: List<FeedPost> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val more: Boolean = false,
    val text: String = "",
    val pinned: Boolean = false,
    val busy: Boolean = false,
    val failed: Boolean = false,
    val canPost: Boolean = false,
    /** Whether this person may react and comment. */
    val canInteract: Boolean = false,
    /** The post whose comments are shown, and its comments (null until loaded). */
    val talking: String = "",
    val comments: List<FeedComment>? = null,
    val commentText: String = "",
    /** The post whose polls are shown. */
    val polling: String = "",
    val error: String = "",
) {
    fun nameOf(id: String) = names[id] ?: "Someone"
}

/** The Family Feed: posts from the people in the group, newest first, with pinned posts on top. The server decides who may post or remove. */
class FeedModel(
    private val backend: () -> FeedBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val page: Int = 30,
) {
    private val _state = MutableStateFlow(FeedState())
    val state: StateFlow<FeedState> = _state
    var groupId: String? = null
        private set
    private var changeId = newChangeId()

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = FeedState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun reload() { scope.launch { load() } }
    fun clear() { groupId = null; _state.value = FeedState() }

    private fun problem(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val pageNow = b.posts(g, null, page)
            val posts = pageNow.posts
            val names = runCatching { b.names(g) }.getOrDefault(_state.value.names)
            _state.update { it.copy(loaded = true, failed = false, canPost = pageNow.canPost, canInteract = pageNow.canInteract, posts = posts, names = names, more = posts.count { p -> !p.pinned } >= page, error = "") }
        } catch (e: ShellProblem) {
            _state.update { it.copy(loaded = true, failed = true) }
            problem(e, "Could not load the feed.")
        }
    }

    fun older() {
        val g = groupId ?: return
        val before = FeedWords.pageBefore(_state.value.posts) ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val more = b.posts(g, before, page).posts
                _state.update { s ->
                    val have = s.posts.map { it.id }.toSet()
                    s.copy(posts = s.posts + more.filter { it.id !in have }, more = more.size >= page)
                }
            } catch (e: ShellProblem) { problem(e, "Could not load older posts.") }
        }
    }

    fun type(text: String) = _state.update { it.copy(text = text.take(4000)) }
    fun pin(on: Boolean) = _state.update { it.copy(pinned = on) }

    fun post() {
        val g = groupId ?: return
        val s = _state.value
        if (s.text.isBlank() || s.busy) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.create(g, s.text.trim(), s.pinned, changeId)
                changeId = newChangeId()
                _state.update { it.copy(text = "", pinned = false) }
                load()
            } catch (e: ShellProblem) { problem(e, "Could not post that.") }
            _state.update { it.copy(busy = false) }
        }
    }

    fun remove(p: FeedPost) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.delete(g, p.id)
                _state.update { s -> s.copy(posts = s.posts.filter { it.id != p.id }) }
            } catch (e: ShellProblem) { problem(e, "Could not remove that.") }
        }
    }

    private var commentChangeId = newChangeId()

    private fun replacePost(p: FeedPost) = _state.update { s -> s.copy(posts = s.posts.map { if (it.id == p.id) p else it }) }

    /** Add or take back my reaction on a post. */
    fun react(p: FeedPost, kind: FeedReaction.Kind) {
        val g = groupId ?: return
        val mine = p.reactions.firstOrNull { it.kind == kind }?.mine ?: false
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.react(g, p.id, kind, !mine)
                val now = _state.value.posts.firstOrNull { it.id == p.id } ?: p
                replacePost(now.copy(reactions = FeedWords.withReaction(now.reactions, kind, !mine)))
            } catch (e: ShellProblem) { problem(e, "Could not do that.") }
        }
    }

    /** Show or hide a post's comments, loading them the first time. */
    fun toggleComments(p: FeedPost) {
        val g = groupId ?: return
        if (_state.value.talking == p.id) { _state.update { it.copy(talking = "", comments = null, commentText = "") }; return }
        _state.update { it.copy(talking = p.id, comments = null, commentText = "", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.comments(g, p.id)
                _state.update { if (it.talking == p.id) it.copy(comments = list) else it }
            } catch (e: ShellProblem) { problem(e, "Could not load the comments.") }
        }
    }

    fun typeComment(text: String) = _state.update { it.copy(commentText = text.take(2000)) }

    fun comment(p: FeedPost) {
        val g = groupId ?: return
        val text = _state.value.commentText.trim()
        if (text.isEmpty()) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val c = b.comment(g, p.id, text, commentChangeId)
                commentChangeId = newChangeId()
                _state.update { it.copy(comments = it.comments.orEmpty() + c, commentText = "") }
                val now = _state.value.posts.firstOrNull { it.id == p.id } ?: p
                replacePost(now.copy(comments = now.comments + 1))
            } catch (e: ShellProblem) { problem(e, "Could not post that.") }
            _state.update { it.copy(busy = false) }
        }
    }

    fun removeComment(p: FeedPost, c: FeedComment) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.deleteComment(g, c.id)
                _state.update { s -> s.copy(comments = s.comments?.filter { it.id != c.id }) }
                val now = _state.value.posts.firstOrNull { it.id == p.id } ?: p
                replacePost(now.copy(comments = maxOf(0, now.comments - 1)))
            } catch (e: ShellProblem) { problem(e, "Could not remove that.") }
        }
    }

    /** Show or hide the polls under a post. */
    fun togglePolls(p: FeedPost) = _state.update { it.copy(polling = if (it.polling == p.id) "" else p.id) }
}

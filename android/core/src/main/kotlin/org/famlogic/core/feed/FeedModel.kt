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
import org.famlogic.core.api.models.FeedPost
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

    fun timeOf(posted: OffsetDateTime, zone: ZoneId): String =
        posted.atZoneSameInstant(zone).format(java.time.format.DateTimeFormatter.ofLocalizedTime(java.time.format.FormatStyle.SHORT))
}

/** A page of posts, and whether this person may post. */
data class FeedPage(val posts: List<FeedPost>, val canPost: Boolean)

interface FeedBackend {
    suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int): FeedPage
    suspend fun names(groupId: String): Map<String, String>
    suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String)
    suspend fun delete(groupId: String, postId: String)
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
    override suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int) = guarded { api.listFeedPosts(groupId, before, limit).let { FeedPage(it.posts, it.canPost) } }
    override suspend fun names(groupId: String) = guarded { groups.listMembers(groupId).members.associate { it.membershipId to it.displayName } }
    override suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String) {
        guarded { api.createFeedPost(groupId, CreateFeedPostRequest(text, changeId, if (pinned) true else null)) }
    }
    override suspend fun delete(groupId: String, postId: String) = guarded { api.deleteFeedPost(groupId, postId) }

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
    private var groupId: String? = null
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
            _state.update { it.copy(loaded = true, failed = false, canPost = pageNow.canPost, posts = posts, names = names, more = posts.count { p -> !p.pinned } >= page, error = "") }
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
}

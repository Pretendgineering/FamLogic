package org.famlogic.core.search

import java.io.IOException
import java.time.OffsetDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.SearchApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.SaveSearchRequest
import org.famlogic.core.api.models.SavedSearch
import org.famlogic.core.api.models.SearchFilters
import org.famlogic.core.api.models.SearchHit
import org.famlogic.core.api.models.SearchModule
import org.famlogic.core.api.models.SearchResult
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Universal search across everything the person may read, in every group they are in. The server decides what is found. */
interface SearchBackend {
    suspend fun modules(): List<SearchModule> = emptyList()
    suspend fun search(text: String, filters: SearchFilters): SearchResult = error("no server")
    suspend fun suggest(text: String): List<String> = emptyList()
    suspend fun recent(): List<SavedSearch> = emptyList()
    suspend fun saved(): List<SavedSearch> = emptyList()
    suspend fun save(name: String, text: String, filters: SearchFilters): Unit = error("no server")
    suspend fun forget(id: String): Unit = error("no server")
    suspend fun clearRecent(): Unit = error("no server")
}

object NoSearchBackend : SearchBackend

class ApiSearchBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : SearchBackend {
    private val api = SearchApi(baseUrl, client)
    override suspend fun modules() = guarded { api.listSearchModules().modules }
    override suspend fun search(text: String, filters: SearchFilters) = guarded { api.search(text, filters.modules, filters.kinds, filters.groups, filters.from, filters.to) }
    override suspend fun suggest(text: String) = guarded { api.suggestSearch(text).suggestions }
    override suspend fun recent() = guarded { api.listRecentSearches().searches }
    override suspend fun saved() = guarded { api.listSavedSearches().searches }
    override suspend fun save(name: String, text: String, filters: SearchFilters) { guarded { api.saveSearch(SaveSearchRequest(name, text, filters)) } }
    override suspend fun forget(id: String) { guarded { api.forgetSearch(id) } }
    override suspend fun clearRecent() { guarded { api.clearRecentSearches() } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** Where a hit opens, as in web/src/search/plan.ts. */
sealed interface Destination {
    data object Tasks : Destination
    data object Calendar : Destination
    /** A part of Groups, by its [org.famlogic.core.session.GroupFeature] name. */
    data class GroupPart(val feature: String) : Destination
    data object Board : Destination
    data object Feed : Destination
    data object Home : Destination
}

data class SearchSection(val module: String, val label: String, val hits: List<SearchHit>)

object SearchWords {
    fun destination(module: String): Destination = when (module) {
        "tasks" -> Destination.Tasks
        "calendar" -> Destination.Calendar
        "recipes" -> Destination.GroupPart("Recipes")
        "contacts" -> Destination.GroupPart("Contacts")
        "profiles" -> Destination.GroupPart("Profiles")
        "board" -> Destination.Board
        "feed" -> Destination.Feed
        else -> Destination.Home
    }

    /** The hits in module order of first appearance, each module with its own label. */
    fun sections(hits: List<SearchHit>, labels: Map<String, String>): List<SearchSection> {
        val out = linkedMapOf<String, MutableList<SearchHit>>()
        for (h in hits) out.getOrPut(h.module) { mutableListOf() } += h
        return out.map { (m, hs) -> SearchSection(m, labels[m] ?: m, hs) }
    }

    private val kinds = mapOf("single" to "Task", "checklist" to "Checklist", "chore" to "Chore", "routine" to "Routine", "event" to "Event", "recipe" to "Recipe", "contact" to "Contact", "person" to "Person", "pet" to "Pet")
    fun kindLabel(kind: String) = kinds[kind] ?: kind

    fun hitLine(h: SearchHit, severalGroups: Boolean, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String =
        kindLabel(h.kind) + (if (severalGroups) ", ${h.groupName}" else "") + (h.`when`?.let { ", " + DateTimeFormatter.ofPattern("d MMM yyyy", Locale.getDefault()).format(it.atZoneSameInstant(zone)) } ?: "")
}

data class SearchState(
    val text: String = "",
    val module: String = "",
    val group: String = "",
    val modules: List<SearchModule> = emptyList(),
    val hits: List<SearchHit> = emptyList(),
    val counts: Map<String, Int> = emptyMap(),
    val partial: Boolean = false,
    /** The words that were searched for; empty before the first search. */
    val ran: String = "",
    val busy: Boolean = false,
    val error: String = "",
    val recent: List<SavedSearch> = emptyList(),
    val saved: List<SavedSearch> = emptyList(),
    val suggestions: List<String> = emptyList(),
    val saveName: String = "",
)

class SearchModel(
    private val backend: () -> SearchBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(SearchState())
    val state: StateFlow<SearchState> = _state
    private var typing: Job? = null

    val labels: Map<String, String> get() = _state.value.modules.associate { it.module to it.label }

    fun open() {
        scope.launch {
            val b = backend() ?: return@launch
            try { val m = b.modules(); _state.update { it.copy(modules = m) } } catch (_: ShellProblem) {}
        }
        loadLists()
    }

    fun clear() { typing?.cancel(); _state.value = SearchState() }

    private fun loadLists() {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.recent()
                val s = b.saved()
                _state.update { it.copy(recent = r, saved = s) }
            } catch (_: ShellProblem) { /* the lists come back next time */ }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, error = e.message ?: fallback) }
    }

    fun filters(s: SearchState = _state.value) = SearchFilters(modules = s.module.takeIf { it.isNotEmpty() }?.let { listOf(it) }, groups = s.group.takeIf { it.isNotEmpty() }?.let { listOf(it) })

    fun typed(v: String) {
        _state.update { it.copy(text = v.take(200), suggestions = emptyList()) }
        typing?.cancel()
        if (v.trim().length < 2) return
        typing = scope.launch {
            delay(250)
            val b = backend() ?: return@launch
            try { val sg = b.suggest(v.trim()); _state.update { it.copy(suggestions = sg) } } catch (_: ShellProblem) {}
        }
    }

    fun module(id: String) = _state.update { it.copy(module = id) }
    fun group(id: String) = _state.update { it.copy(group = id) }
    fun saveName(v: String) = _state.update { it.copy(saveName = v.take(80)) }

    fun run(text: String = _state.value.text, filters: SearchFilters = filters()) {
        val q = text.trim()
        if (q.isEmpty()) return
        _state.update { it.copy(text = q, busy = true, error = "", suggestions = emptyList()) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.search(q, filters)
                _state.update { it.copy(busy = false, hits = r.hits, counts = r.counts, partial = r.partial, ran = q, saveName = "") }
                loadLists()
            } catch (e: ShellProblem) { fail(e, "Could not search.") }
        }
    }

    fun rerun(s: SavedSearch) {
        _state.update { it.copy(module = s.filters.modules?.firstOrNull() ?: "", group = s.filters.groups?.firstOrNull() ?: "") }
        run(s.text, s.filters)
    }

    fun save() {
        val s = _state.value
        if (s.saveName.isBlank() || s.ran.isEmpty()) return
        scope.launch {
            val b = backend() ?: return@launch
            try { b.save(s.saveName.trim(), s.ran, filters(s)); _state.update { it.copy(saveName = "") }; loadLists() } catch (e: ShellProblem) { fail(e, "Could not save this search.") }
        }
    }

    fun forget(s: SavedSearch) {
        scope.launch {
            val b = backend() ?: return@launch
            try { b.forget(s.id); loadLists() } catch (e: ShellProblem) { fail(e, "Could not remove this search.") }
        }
    }

    fun clearRecent() {
        scope.launch {
            val b = backend() ?: return@launch
            try { b.clearRecent(); _state.update { it.copy(recent = emptyList()) } } catch (e: ShellProblem) { fail(e, "Could not clear recent searches.") }
        }
    }
}

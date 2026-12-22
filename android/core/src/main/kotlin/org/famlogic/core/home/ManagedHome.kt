package org.famlogic.core.home

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.HomeApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.HomeItem
import org.famlogic.core.api.models.SaveMemberHomeRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.UiMode

/** What a Group Admin sees of a member's Home: the saved layout and whether it is locked, or null when none is saved. */
data class MemberHome(val version: Long, val locked: Boolean, val grid: HomeGrid)

interface ManagedHomeBackend {
    suspend fun members(groupId: String): List<Pair<String, String>>
    suspend fun home(groupId: String, membershipId: String, surface: Surface, mode: UiMode): MemberHome?
    suspend fun save(groupId: String, membershipId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid, locked: Boolean): Long
}

object NoManagedHomeBackend : ManagedHomeBackend {
    override suspend fun members(groupId: String): List<Pair<String, String>> = emptyList()
    override suspend fun home(groupId: String, membershipId: String, surface: Surface, mode: UiMode): MemberHome? = null
    override suspend fun save(groupId: String, membershipId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid, locked: Boolean): Long = error("no server")
}

class ApiManagedHomeBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ManagedHomeBackend {
    private val api = HomeApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)

    private inline fun <T> guarded(block: () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw when (e.statusCode) {
            401 -> ShellProblem("You were signed out. Sign in again.", signedOut = true)
            409 -> ShellProblem(ApiProblem.message(e), conflict = true)
            else -> ShellProblem(ApiProblem.message(e))
        }
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members.map { it.membershipId to it.displayName } }

    override suspend fun home(groupId: String, membershipId: String, surface: Surface, mode: UiMode): MemberHome? = try {
        val r = api.getMemberHome(
            groupId, membershipId,
            HomeApi.SurfaceGetMemberHome.entries.first { it.value == surface.id },
            HomeApi.ModeGetMemberHome.entries.first { it.value == mode.id },
        )
        MemberHome(r.version, r.managed, HomeGrid(r.columns, r.pageRows, r.items.map { TileItem(it.id, it.tile, it.w, it.h, it.col, it.row, it.settings.orEmpty()) }, r.pageNames.orEmpty()))
    } catch (e: ClientException) {
        if (e.statusCode == 404) null else guarded { throw e }
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    override suspend fun save(groupId: String, membershipId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid, locked: Boolean) = guarded {
        api.putMemberHome(
            groupId, membershipId,
            HomeApi.SurfacePutMemberHome.entries.first { it.value == surface.id },
            HomeApi.ModePutMemberHome.entries.first { it.value == mode.id },
            SaveMemberHomeRequest(baseVersion, grid.columns, grid.pageRows, locked, grid.items.map { HomeItem(it.id, it.tile, it.w, it.h, it.col, it.row, it.settings.ifEmpty { null }) }, pageNames = grid.pageNames),
        ).version
    }
}

data class ManagedHomeState(
    val members: List<Pair<String, String>> = emptyList(),
    val who: String = "",
    val surface: Surface = Surface.Phone,
    val mode: UiMode = UiMode.Standard,
    val grid: HomeGrid = HomeGrid.starting(Surface.Phone),
    val version: Long = 0,
    val locked: Boolean = false,
    /** False while the person has not arranged this Home yet and the default is shown. */
    val saved: Boolean = false,
    val loading: Boolean = true,
    val busy: Boolean = false,
    val notice: String = "",
    val error: String = "",
) {
    val name: String get() = members.firstOrNull { it.first == who }?.second.orEmpty()
}

/**
 * A Group Admin's view of one member's Home: that member's grid at their screen and viewing mode, with sample content, and a save
 * that can lock it. What the person can see is still decided by their permissions; the server enforces who may manage a Home.
 */
class ManagedHomeModel(
    private val backend: () -> ManagedHomeBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ManagedHomeState())
    val state: StateFlow<ManagedHomeState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = ManagedHomeState()
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val m = b.members(groupId)
                _state.update { it.copy(members = m, who = it.who.takeIf { w -> m.any { x -> x.first == w } } ?: m.firstOrNull()?.first.orEmpty()) }
                load()
            } catch (e: ShellProblem) { fail(e, "Could not load the members.") }
        }
    }

    fun clear() { groupId = null; _state.value = ManagedHomeState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loading = false, busy = false, error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        val s = _state.value
        if (s.who.isEmpty()) { _state.update { it.copy(loading = false) }; return }
        _state.update { it.copy(loading = true, error = "", notice = "") }
        try {
            val h = b.home(g, s.who, s.surface, s.mode)
            _state.update {
                if (h != null) it.copy(grid = h.grid, version = h.version, locked = h.locked, saved = true, loading = false)
                else it.copy(grid = HomeGrid.starting(s.surface), version = 0, locked = false, saved = false, loading = false)
            }
        } catch (e: ShellProblem) { fail(e, "Could not load this Home.") }
    }

    private fun reload() = scope.launch { load() }

    fun chooseMember(id: String) { _state.update { it.copy(who = id) }; reload() }
    fun chooseSurface(s: Surface) { _state.update { it.copy(surface = s) }; reload() }
    fun chooseMode(m: UiMode) { _state.update { it.copy(mode = m) }; reload() }
    fun setLocked(on: Boolean) = _state.update { it.copy(locked = on, notice = "") }

    /** The tiles a Group Admin may add for someone else: those that need no data of their own. */
    fun add(tile: String, size: String) {
        val (w, h) = size.split("x").map { it.toInt() }
        _state.update { s ->
            s.copy(grid = HomeGridEngine.add(s.grid, "$tile-${System.nanoTime().toString(36)}", tile, w, h).layout, notice = "")
        }
    }
    fun remove(id: String) = _state.update { s -> s.copy(grid = HomeGridEngine.remove(s.grid, id).layout, notice = "") }
    fun compact() = _state.update { s -> s.copy(grid = HomeGridEngine.compact(s.grid).layout, notice = "") }

    fun save() {
        val g = groupId ?: return
        val s = _state.value
        _state.update { it.copy(busy = true, error = "", notice = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val v = b.save(g, s.who, s.surface, s.mode, s.version, s.grid, s.locked)
                _state.update {
                    it.copy(
                        version = v, saved = true, busy = false,
                        notice = if (s.locked) "Saved and locked. ${s.name} cannot rearrange this Home." else "Saved. ${s.name} can still rearrange it.",
                    )
                }
            } catch (e: ShellProblem) {
                if (e.conflict) {
                    load()
                    _state.update { it.copy(busy = false, error = "This Home was changed somewhere else, so it was reloaded. Your change was not kept.") }
                } else fail(e, "Could not save.")
            }
        }
    }
}

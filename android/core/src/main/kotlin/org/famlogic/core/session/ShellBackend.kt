package org.famlogic.core.session

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.DeliveryApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.HomeApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateGroupRequest
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Me
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.UiMode

/** What the screens need from the server, in one place, so the screens never touch the network code. */
interface ShellBackend {
    suspend fun start(): StartState
    suspend fun setup(setupPassword: String, username: String, password: String, groupName: String): Me
    suspend fun signIn(username: String, password: String): Me
    suspend fun signOut()
    suspend fun groups(): List<GroupMembership>
    suspend fun unread(): Map<String, Int>
    suspend fun openGroup(groupId: String)
    suspend fun createGroup(name: String, displayName: String): GroupMembership

    /** The saved Home for this person, or null when none is saved (a blank saved Home is an empty grid, not null). */
    suspend fun home(groupId: String, surface: Surface, mode: UiMode): SavedHome?
}

data class SavedHome(val version: Long, val managed: Boolean, val grid: HomeGrid)

/** The real backend, talking to a FamLogic server. */
class ApiBackend(
    baseUrl: String,
    store: SessionStore,
    client: Call.Factory = ApiClient.defaultClient,
    deviceName: String = "Android device",
) : ShellBackend {
    private val session = SessionManager(baseUrl, store, client, deviceName)
    private val groupsApi = GroupsApi(baseUrl, client)
    private val delivery = DeliveryApi(baseUrl, client)
    private val homeApi = HomeApi(baseUrl, client)

    override suspend fun start() = session.start()
    override suspend fun setup(setupPassword: String, username: String, password: String, groupName: String) =
        session.setup(setupPassword, username, password, groupName)
    override suspend fun signIn(username: String, password: String) = session.signIn(username, password)
    override suspend fun signOut() = session.signOut()

    override suspend fun groups(): List<GroupMembership> = guarded { groupsApi.listGroups().groups }
    override suspend fun unread(): Map<String, Int> = guarded { delivery.unreadCounts().counts }
    override suspend fun openGroup(groupId: String) = guarded { delivery.openGroup(groupId) }
    override suspend fun createGroup(name: String, displayName: String) =
        guarded { groupsApi.createGroup(CreateGroupRequest(name.trim(), displayName.trim())) }

    override suspend fun home(groupId: String, surface: Surface, mode: UiMode): SavedHome? = try {
        val r = homeApi.getHome(
            groupId,
            HomeApi.SurfaceGetHome.entries.first { it.value == surface.id },
            HomeApi.ModeGetHome.entries.first { it.value == mode.id },
        )
        SavedHome(r.version, r.managed, HomeGrid(r.columns, r.pageRows, r.items.map { TileItem(it.id, it.tile, it.w, it.h, it.col, it.row) }))
    } catch (e: ClientException) {
        if (e.statusCode == 404) null else throw ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE)
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE)
    }

    private companion object {
        const val UNREACHABLE = "Cannot reach the server. Check the connection and try again."
    }
}

/** Something the screens can show a person, in plain words. */
class ShellProblem(message: String, val signedOut: Boolean = false) : Exception(message)

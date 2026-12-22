package org.famlogic.core.tools

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.ToolsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.SetToolEnabledRequest
import org.famlogic.core.api.models.SetToolShortcutRequest
import org.famlogic.core.api.models.Tool
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What switching a tool on or off, or hiding a shortcut, will do, in plain words (the same as web/src/tools/words.ts). */
object ToolWords {
    fun whatItDoes(t: Tool, admin: Boolean): String = when {
        !t.available -> "Still being built."
        t.enabled -> if (admin) "On for everyone in this group. Switching it off stops ${t.label} for all of them and pauses its alerts; nothing is deleted." else "On for this group."
        else -> if (admin) "Off. Switching it on lets people in this group who have permission use ${t.label}." else "Off for this group. A Group Admin can switch it on."
    }

    fun shortcutNote(t: Tool): String = when {
        t.hidden -> "Your shortcut is hidden. Nobody else is affected, and it does not change what you may use."
        t.enabled -> "Hiding your shortcut affects only you."
        else -> ""
    }

    fun count(list: List<Tool>): String {
        val on = list.count { it.enabled }
        return if (on == 0) "No tools are on yet." else "$on ${if (on == 1) "tool is" else "tools are"} on."
    }
}

interface ToolsBackend {
    suspend fun list(groupId: String): List<Tool>
    suspend fun setEnabled(groupId: String, toolId: String, on: Boolean)
    suspend fun setHidden(groupId: String, toolId: String, hidden: Boolean)
}

object NoToolsBackend : ToolsBackend {
    override suspend fun list(groupId: String): List<Tool> = emptyList()
    override suspend fun setEnabled(groupId: String, toolId: String, on: Boolean) = error("no server")
    override suspend fun setHidden(groupId: String, toolId: String, hidden: Boolean) = error("no server")
}

class ApiToolsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ToolsBackend {
    private val api = ToolsApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listTools(groupId).tools }
    override suspend fun setEnabled(groupId: String, toolId: String, on: Boolean) {
        guarded { api.setToolEnabled(groupId, toolId, SetToolEnabledRequest(on)) }
    }
    override suspend fun setHidden(groupId: String, toolId: String, hidden: Boolean) {
        guarded { api.setToolShortcutHidden(groupId, toolId, SetToolShortcutRequest(hidden)) }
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

data class ToolsState(val list: List<Tool> = emptyList(), val admin: Boolean = false, val busy: String = "", val error: String = "")

/** Tools: the catalog of small tools. A Group Admin switches each on for the group; anyone can hide their own shortcut. */
class ToolsModel(
    private val backend: () -> ToolsBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ToolsState())
    val state: StateFlow<ToolsState> = _state
    private var groupId: String? = null

    fun open(groupId: String, admin: Boolean) {
        if (this.groupId != groupId) _state.value = ToolsState()
        this.groupId = groupId
        _state.update { it.copy(admin = admin) }
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = ToolsState() }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            _state.update { it.copy(list = list, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(error = e.message ?: "Could not load tools.") }
        }
    }

    private fun act(key: String, block: suspend (ToolsBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                block(b, g)
            } catch (e: ShellProblem) {
                failed = true
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not do that.") }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }

    fun setEnabled(t: Tool, on: Boolean) = act("e" + t.id) { b, g -> b.setEnabled(g, t.id, on) }
    fun setHidden(t: Tool, hidden: Boolean) = act("h" + t.id) { b, g -> b.setHidden(g, t.id, hidden) }
}

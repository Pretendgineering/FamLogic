package org.famlogic.core.vault

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.VaultApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.VaultEditorRequest
import org.famlogic.core.api.models.VaultReview
import org.famlogic.core.api.models.VaultStatus
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** A person who edits made in the vault can run as. */
data class VaultPerson(val membershipId: String, val name: String)

interface VaultBackend {
    suspend fun status(groupId: String): VaultStatus
    suspend fun people(groupId: String): List<VaultPerson>
    suspend fun setEditor(groupId: String, membershipId: String): VaultStatus
    suspend fun resolve(groupId: String, reviewId: String)
}

object NoVaultBackend : VaultBackend {
    override suspend fun status(groupId: String): VaultStatus = VaultStatus("", emptyList())
    override suspend fun people(groupId: String): List<VaultPerson> = emptyList()
    override suspend fun setEditor(groupId: String, membershipId: String): VaultStatus = error("no server")
    override suspend fun resolve(groupId: String, reviewId: String) = error("no server")
}

class ApiVaultBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : VaultBackend {
    private val api = VaultApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun status(groupId: String) = guarded { api.getVault(groupId) }
    override suspend fun people(groupId: String) = guarded {
        groups.listMembers(groupId).members.filter { !it.suspended }.map { VaultPerson(it.membershipId, it.displayName) }
    }
    override suspend fun setEditor(groupId: String, membershipId: String) = guarded { api.setVaultEditor(groupId, VaultEditorRequest(membershipId)) }
    override suspend fun resolve(groupId: String, reviewId: String) { guarded { api.resolveVaultReview(groupId, reviewId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class VaultState(
    val loaded: Boolean = false,
    val editor: String = "",
    /** What is chosen in the list; saved with Save. */
    val choice: String = "",
    val people: List<VaultPerson> = emptyList(),
    val reviews: List<VaultReview> = emptyList(),
    val busy: String = "",
    val error: String = "",
) {
    val changed get() = choice != editor
    /** The current editor's name, or a plain fallback when the list has no name for them. */
    val editorName get() = if (editor.isEmpty()) "" else people.firstOrNull { it.membershipId == editor }?.name ?: "a member"
}

/** The vault card for a Group Admin: who edits made in the vault run as, and edits that were not applied. */
class VaultModel(
    private val backend: () -> VaultBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(VaultState())
    val state: StateFlow<VaultState> = _state
    private var groupId: String? = null

    fun open(groupId: String, admin: Boolean) {
        if (this.groupId != groupId) _state.value = VaultState()
        this.groupId = if (admin) groupId else null
        if (!admin) { _state.value = VaultState(); return }
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = VaultState() }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val people = if (_state.value.people.isEmpty()) runCatching { b.people(g) }.getOrDefault(emptyList()) else _state.value.people
            val st = b.status(g)
            _state.update {
                it.copy(loaded = true, people = people, editor = st.editorMembershipId, choice = st.editorMembershipId, reviews = st.reviews, error = if (keepError) it.error else "")
            }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loaded = true, error = e.message ?: "Could not load the vault settings.") }
        }
    }

    fun choose(membershipId: String) = _state.update { it.copy(choice = membershipId) }

    fun save() {
        val g = groupId ?: return
        val choice = _state.value.choice
        _state.update { it.copy(busy = "save", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val st = b.setEditor(g, choice)
                _state.update { it.copy(editor = st.editorMembershipId, choice = st.editorMembershipId, reviews = st.reviews) }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not change the editor.") }
            }
            _state.update { it.copy(busy = "") }
        }
    }

    fun handled(r: VaultReview) {
        val g = groupId ?: return
        _state.update { it.copy(busy = r.id, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                b.resolve(g, r.id)
            } catch (e: ShellProblem) {
                failed = true
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(error = e.message ?: "Could not mark this handled.") }
            }
            _state.update { it.copy(busy = "") }
            load(keepError = failed)
        }
    }
}

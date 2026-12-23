package org.famlogic.core.safety

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.SafetyApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.EmergencyCard
import org.famlogic.core.api.models.EmergencyCardInput
import org.famlogic.core.api.models.SafetyPerson
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What the Emergency card needs from the server. It is sealed there; only the people the owner names can read it, and each read is logged for the owner. */
interface EmergencyBackend {
    suspend fun mine(groupId: String): EmergencyCard
    suspend fun shared(groupId: String): List<SafetyPerson>
    suspend fun save(groupId: String, input: EmergencyCardInput)
    suspend fun remove(groupId: String)
    suspend fun open(groupId: String, membershipId: String): EmergencyCard
}

object NoEmergencyBackend : EmergencyBackend {
    override suspend fun mine(groupId: String): EmergencyCard = error("no server")
    override suspend fun shared(groupId: String): List<SafetyPerson> = emptyList()
    override suspend fun save(groupId: String, input: EmergencyCardInput) = error("no server")
    override suspend fun remove(groupId: String) = error("no server")
    override suspend fun open(groupId: String, membershipId: String): EmergencyCard = error("no server")
}

class ApiEmergencyBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : EmergencyBackend {
    private val api = SafetyApi(baseUrl, client)
    override suspend fun mine(groupId: String) = guarded { api.getMyEmergencyCard(groupId) }
    override suspend fun shared(groupId: String) = guarded { api.listSharedEmergencyCards(groupId).people }
    override suspend fun save(groupId: String, input: EmergencyCardInput) { guarded { api.saveMyEmergencyCard(groupId, input) } }
    override suspend fun remove(groupId: String) { guarded { api.removeMyEmergencyCard(groupId) } }
    override suspend fun open(groupId: String, membershipId: String) = guarded { api.getEmergencyCardOf(groupId, membershipId) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The card as typed: one item per line, as on the web. */
data class EmergencyForm(
    val conditions: String = "",
    val allergies: String = "",
    val medications: String = "",
    val notes: String = "",
    val lockScreen: Boolean = false,
    val viewers: Set<String> = emptySet(),
)

data class EmergencyState(
    val loaded: Boolean = false,
    val card: EmergencyCard? = null,
    val form: EmergencyForm = EmergencyForm(),
    val shared: List<SafetyPerson> = emptyList(),
    val opened: EmergencyCard? = null,
    val busy: String = "",
    val note: String = "",
    val error: String = "",
)

object EmergencyWords {
    const val ABOUT = "Only what you choose to write. Only the people you pick below can read it, and you can see each time they do. It is kept sealed on the server."
    const val OPENING = "Opening a card tells its owner."
    fun lines(items: List<String>) = items.joinToString("\n")
    fun items(text: String) = text.split('\n').map { it.trim() }.filter { it.isNotEmpty() }
    fun viewLine(viewer: String, at: String) = "$viewer read it on ${at.take(10)}"
}

class EmergencyCardModel(
    private val backend: () -> EmergencyBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(EmergencyState())
    val state: StateFlow<EmergencyState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = EmergencyState()
        this.groupId = groupId
        reload(keepNote = false)
    }

    /** Leaving the screen drops anyone else's card that was opened. */
    fun close() = _state.update { it.copy(opened = null) }

    fun clear() { groupId = null; _state.value = EmergencyState() }

    private fun reload(keepNote: Boolean) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val c = b.mine(g)
                val s = b.shared(g)
                _state.update {
                    it.copy(loaded = true, card = c, shared = s, busy = "", error = "", note = if (keepNote) it.note else "",
                        form = EmergencyForm(EmergencyWords.lines(c.conditions), EmergencyWords.lines(c.allergies), EmergencyWords.lines(c.medications), c.notes, c.lockScreen, c.viewers.orEmpty().map { p -> p.membershipId }.toSet()))
                }
            } catch (e: ShellProblem) {
                fail(e, "That did not load.")
            }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    fun edit(f: EmergencyForm) = _state.update { it.copy(form = f) }

    fun toggleViewer(id: String, on: Boolean) = _state.update { it.copy(form = it.form.copy(viewers = if (on) it.form.viewers + id else it.form.viewers - id)) }

    fun save() {
        val g = groupId ?: return
        val f = _state.value.form
        _state.update { it.copy(busy = "save", error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.save(g, EmergencyCardInput(conditions = EmergencyWords.items(f.conditions), allergies = EmergencyWords.items(f.allergies), medications = EmergencyWords.items(f.medications), notes = f.notes.trim(), lockScreen = f.lockScreen, viewers = f.viewers.toList()))
                _state.update { it.copy(note = "Saved.") }
                reload(keepNote = true)
            } catch (e: ShellProblem) {
                fail(e, "That did not work.")
            }
        }
    }

    fun removeMine() {
        val g = groupId ?: return
        _state.update { it.copy(busy = "rm", error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.remove(g)
                _state.update { it.copy(note = "Removed. Its list and log are gone too.") }
                reload(keepNote = true)
            } catch (e: ShellProblem) {
                fail(e, "That did not work.")
            }
        }
    }

    fun openCard(p: SafetyPerson) {
        val g = groupId ?: return
        _state.update { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val c = b.open(g, p.membershipId)
                _state.update { it.copy(opened = c) }
            } catch (e: ShellProblem) {
                fail(e, "That did not open.")
            }
        }
    }

    fun closeCard() = _state.update { it.copy(opened = null) }
}

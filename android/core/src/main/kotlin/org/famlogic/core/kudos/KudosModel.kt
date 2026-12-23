package org.famlogic.core.kudos

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.FeedApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.GiveKudosRequest
import org.famlogic.core.api.models.Kudos
import org.famlogic.core.api.models.ReverseKudosRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What kudos needs from the server. Who may give stars, and who may decide on them, is decided there. */
interface KudosBackend {
    suspend fun mine(groupId: String): List<Kudos> = emptyList()
    suspend fun waiting(groupId: String): List<Kudos> = emptyList()
    suspend fun give(groupId: String, to: String, note: String, stars: Int, private: Boolean, changeId: String): Kudos = error("no server")
    suspend fun decide(groupId: String, kudosId: String, approve: Boolean): Kudos = error("no server")
    suspend fun reverse(groupId: String, kudosId: String, reason: String): Kudos = error("no server")
}

object NoKudosBackend : KudosBackend

class ApiKudosBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : KudosBackend {
    private val api = FeedApi(baseUrl, client)
    override suspend fun mine(groupId: String) = guarded { api.listKudos(groupId).kudos }
    override suspend fun waiting(groupId: String) = guarded { api.listKudosWaiting(groupId).kudos }
    override suspend fun give(groupId: String, to: String, note: String, stars: Int, private: Boolean, changeId: String) =
        guarded { api.giveKudos(groupId, GiveKudosRequest(to, note, changeId, private, stars)) }
    override suspend fun decide(groupId: String, kudosId: String, approve: Boolean) =
        guarded { if (approve) api.approveKudosStars(groupId, kudosId) else api.declineKudosStars(groupId, kudosId) }
    override suspend fun reverse(groupId: String, kudosId: String, reason: String) = guarded { api.reverseKudosStars(groupId, kudosId, ReverseKudosRequest(reason)) }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The same words as web/src/feedscreen/Kudos.svelte. There are no counts and no rankings. */
object KudosWords {
    val starChoices = listOf(0, 1, 2, 3, 5, 10)
    const val NONE_YET = "No thank-yous yet"
    fun stars(n: Int) = "$n ${if (n == 1) "star" else "stars"}"
    fun starText(k: Kudos): String {
        if (k.stars == 0) return ""
        val n = stars(k.stars)
        return when (k.status) {
            Kudos.Status.none -> ""
            Kudos.Status.proposed -> "$n waiting for an adult"
            Kudos.Status.credited -> "$n given"
            Kudos.Status.declined -> "$n not given"
            Kudos.Status.reversed -> "$n given, then corrected"
        }
    }
    fun visibility(private: Boolean) = if (private) "This will not appear in the Family Feed." else "This will appear in the Family Feed."
    const val STARS_NOTE = "Stars you give are credited once an adult who may give stars has approved them."
}

data class KudosState(
    val loaded: Boolean = false,
    val mine: List<Kudos> = emptyList(),
    val waiting: List<Kudos> = emptyList(),
    val to: String = "",
    val note: String = "",
    val stars: Int = 0,
    val private: Boolean = false,
    val reversing: String = "",
    val reason: String = "",
    val busy: Boolean = false,
    val error: String = "",
) {
    val canSend get() = !busy && to.isNotEmpty() && note.isNotBlank()
}

class KudosModel(
    private val backend: () -> KudosBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    /** Called after a thank-you is sent, so the Feed can show a public one. */
    private val onSent: () -> Unit = {},
) {
    private val _state = MutableStateFlow(KudosState())
    val state: StateFlow<KudosState> = _state
    private var groupId: String? = null
    private var changeId = newChangeId()

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = KudosState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = KudosState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, loaded = true, error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val a = b.mine(g)
            val w = b.waiting(g)
            _state.update { it.copy(loaded = true, mine = a, waiting = w, error = "") }
        } catch (e: ShellProblem) {
            fail(e, "Could not load kudos.")
        }
    }

    fun to(id: String) = _state.update { it.copy(to = id) }
    fun note(v: String) = _state.update { it.copy(note = v.take(500)) }
    fun stars(n: Int) = _state.update { it.copy(stars = n) }
    fun private(on: Boolean) = _state.update { it.copy(private = on) }

    fun give() {
        val s = _state.value
        val g = groupId ?: return
        if (!s.canSend) return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.give(g, s.to, s.note.trim(), s.stars, s.private, changeId)
                changeId = newChangeId()
                _state.update { it.copy(to = "", note = "", stars = 0, private = false, busy = false) }
                load()
                onSent()
            } catch (e: ShellProblem) {
                fail(e, "Could not send the thank-you.")
            }
        }
    }

    private fun act(fallback: String, call: suspend (KudosBackend, String) -> Unit) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try { call(b, g); load() } catch (e: ShellProblem) { fail(e, fallback) }
        }
    }

    fun approve(k: Kudos) = act("Could not approve the stars.") { b, g -> b.decide(g, k.id, true) }
    fun decline(k: Kudos) = act("Could not decline the stars.") { b, g -> b.decide(g, k.id, false) }
    fun startReverse(k: Kudos) = _state.update { it.copy(reversing = k.id, reason = "") }
    fun reason(v: String) = _state.update { it.copy(reason = v.take(200)) }
    fun cancelReverse() = _state.update { it.copy(reversing = "", reason = "") }
    fun reverse(k: Kudos) {
        val why = _state.value.reason.trim()
        if (why.isEmpty()) return
        _state.update { it.copy(reversing = "", reason = "") }
        act("Could not correct the stars.") { b, g -> b.reverse(g, k.id, why) }
    }
}

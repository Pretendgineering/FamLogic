package org.famlogic.core.vaccines

import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.ProfilesApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateProfileVaccineRequest
import org.famlogic.core.api.models.EditProfileVaccineRequest
import org.famlogic.core.api.models.ProfileVaccine
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What the Vaccinations block on a card needs from the server. The server decides who may read or change them. */
interface VaccinesBackend {
    /** The vaccinations on one card; empty for someone who may not read them. */
    suspend fun list(groupId: String, profileId: String): List<ProfileVaccine>
    suspend fun add(groupId: String, profileId: String, form: VaccineForm)
    suspend fun edit(groupId: String, existing: ProfileVaccine, form: VaccineForm)
    suspend fun remove(groupId: String, vaccineId: String)
}

object NoVaccinesBackend : VaccinesBackend {
    override suspend fun list(groupId: String, profileId: String): List<ProfileVaccine> = emptyList()
    override suspend fun add(groupId: String, profileId: String, form: VaccineForm) = error("no server")
    override suspend fun edit(groupId: String, existing: ProfileVaccine, form: VaccineForm) = error("no server")
    override suspend fun remove(groupId: String, vaccineId: String) = error("no server")
}

class ApiVaccinesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : VaccinesBackend {
    private val api = ProfilesApi(baseUrl, client)
    override suspend fun list(groupId: String, profileId: String) = guarded { api.listProfileVaccines(groupId, profileId).vaccines }
    override suspend fun add(groupId: String, profileId: String, form: VaccineForm) {
        guarded { api.createProfileVaccine(groupId, profileId, CreateProfileVaccineRequest(form.name.trim(), newChangeId(), form.givenOn, form.dueOn, form.notes.trim())) }
    }
    override suspend fun edit(groupId: String, existing: ProfileVaccine, form: VaccineForm) {
        guarded { api.editProfileVaccine(groupId, existing.id, EditProfileVaccineRequest(existing.revision, newChangeId(), form.name.trim(), form.givenOn, form.dueOn, form.notes.trim())) }
    }
    override suspend fun remove(groupId: String, vaccineId: String) { guarded { api.deleteProfileVaccine(groupId, vaccineId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** A vaccination being written; dates are typed or chosen as 2026-12-22. */
data class VaccineForm(val name: String = "", val givenOn: String = "", val dueOn: String = "", val notes: String = "")

/** [existing] is null for a new one. */
data class VaccineEditing(val existing: ProfileVaccine?, val form: VaccineForm)

data class VaccinesState(
    val profileId: String = "",
    val loaded: Boolean = false,
    val list: List<ProfileVaccine> = emptyList(),
    val editing: VaccineEditing? = null,
    val busy: Boolean = false,
    val error: String = "",
)

/** The same words as the web's Vaccinations block (web/src/profiles/Vaccines.svelte). */
object VaccineWords {
    /** "overdue", "due soon" (within two weeks) or nothing. */
    fun status(v: ProfileVaccine, today: LocalDate): String {
        val due = runCatching { LocalDate.parse(v.dueOn) }.getOrNull() ?: return ""
        return when {
            due.isBefore(today) -> "overdue"
            !due.isAfter(today.plusDays(14)) -> "due soon"
            else -> ""
        }
    }

    fun line(v: ProfileVaccine, today: LocalDate): String {
        val bits = listOfNotNull(v.name, v.givenOn.takeIf { it.isNotEmpty() }?.let { "given $it" }, v.dueOn.takeIf { it.isNotEmpty() }?.let { "next due $it" }, status(v, today).takeIf { it.isNotEmpty() })
        return bits.joinToString(" \u00B7 ")
    }
}

class VaccinesModel(
    private val backend: () -> VaccinesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    val today: () -> LocalDate = { LocalDate.now() },
) {
    private val _state = MutableStateFlow(VaccinesState())
    val state: StateFlow<VaccinesState> = _state
    private var groupId: String? = null

    fun open(groupId: String, profileId: String) {
        this.groupId = groupId
        if (_state.value.profileId != profileId) _state.value = VaccinesState(profileId = profileId)
        reload()
    }

    fun clear() { groupId = null; _state.value = VaccinesState() }

    private fun reload() {
        val g = groupId ?: return
        val id = _state.value.profileId
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.list(g, id)
                _state.update { if (it.profileId == id) it.copy(list = list, loaded = true, error = "") else it }
            } catch (e: ShellProblem) {
                fail(e, "Could not load the vaccinations.")
            }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, loaded = true, error = e.message ?: fallback) }
    }

    fun startNew() = _state.update { it.copy(editing = VaccineEditing(null, VaccineForm())) }
    fun change(v: ProfileVaccine) = _state.update { it.copy(editing = VaccineEditing(v, VaccineForm(v.name, v.givenOn, v.dueOn, v.notes))) }
    fun edit(f: VaccineForm) = _state.update { s -> s.copy(editing = s.editing?.copy(form = f)) }
    fun cancel() = _state.update { it.copy(editing = null) }

    fun canSave(f: VaccineForm?) = f != null && f.name.isNotBlank()

    fun save() {
        val g = groupId ?: return
        val e = _state.value.editing ?: return
        if (!canSave(e.form)) return
        val id = _state.value.profileId
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                if (e.existing == null) b.add(g, id, e.form) else b.edit(g, e.existing, e.form)
                _state.update { it.copy(busy = false, editing = null) }
                reload()
            } catch (p: ShellProblem) {
                fail(p, "Could not keep this vaccination.")
            }
        }
    }

    fun remove(v: ProfileVaccine) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.remove(g, v.id)
                reload()
            } catch (p: ShellProblem) {
                fail(p, "Could not remove this vaccination.")
            }
        }
    }
}

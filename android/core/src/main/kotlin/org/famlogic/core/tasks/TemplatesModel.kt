package org.famlogic.core.tasks

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.TasksApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AcceptChecklistTemplateRequest
import org.famlogic.core.api.models.ChecklistTemplate
import org.famlogic.core.api.models.ChecklistTemplateLink
import org.famlogic.core.api.models.ChecklistTemplateRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Checklist templates (06V): lists the family reuses, such as a swim kit. Starting one makes a fresh copy; the template never changes by being used. */
interface TemplatesBackend {
    suspend fun list(groupId: String): List<ChecklistTemplate> = emptyList()
    suspend fun save(groupId: String, id: String?, request: ChecklistTemplateRequest): ChecklistTemplate = error("no server")
    suspend fun retire(groupId: String, id: String) { error("no server") }
    /** Makes a fresh checklist from the template. [forWho] is a membership id, or null to keep it for me. */
    suspend fun start(groupId: String, id: String, forWho: String?) { error("no server") }
}

object NoTemplatesBackend : TemplatesBackend

class ApiTemplatesBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : TemplatesBackend {
    private val api = TasksApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listChecklistTemplates(groupId).templates }
    override suspend fun save(groupId: String, id: String?, request: ChecklistTemplateRequest) = guarded {
        if (id == null) api.createChecklistTemplate(groupId, request) else api.editChecklistTemplate(groupId, id, request)
    }
    override suspend fun retire(groupId: String, id: String) { guarded { api.retireChecklistTemplate(groupId, id) } }
    override suspend fun start(groupId: String, id: String, forWho: String?) { guarded { api.acceptChecklistTemplate(groupId, id, AcceptChecklistTemplateRequest(changeId = newChangeId(), `for` = forWho)) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

object TemplateWords {
    const val EMPTY = "No templates yet. Keep a list you reuse, such as a swim kit."
    const val KEEP = "Starting a copy never changes the template, and changing the template never changes copies already made."
    fun count(n: Int) = "$n ${if (n == 1) "item" else "items"}"
    fun starts(n: Int) = "It starts with ${count(n)}, none ticked."
    fun categories(t: ChecklistTemplate) = t.links.filter { it.kind == ChecklistTemplateLink.Kind.event_category }.joinToString(", ") { it.value }
}

/** The template being made or changed. [id] is null for a new one. */
data class TemplateDraft(val id: String? = null, val name: String = "", val lines: String = "", val categories: String = "", val keep: List<ChecklistTemplateLink> = emptyList())

data class TemplatesState(
    val loading: Boolean = true,
    val templates: List<ChecklistTemplate> = emptyList(),
    val editing: TemplateDraft? = null,
    val starting: ChecklistTemplate? = null,
    val forWho: String = "",
    val busy: Boolean = false,
    val error: String = "",
) {
    val canSave get() = editing != null && editing.name.isNotBlank() && editing.lines.isNotBlank()
}

class TemplatesModel(
    private val backend: () -> TemplatesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    /** Called after a copy is started, so the lists of checklists reload. */
    private val onStarted: (String) -> Unit = {},
) {
    private val _state = MutableStateFlow(TemplatesState())
    val state: StateFlow<TemplatesState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = TemplatesState()
        this.groupId = groupId
        scope.launch { load() }
    }

    fun clear() { groupId = null; _state.value = TemplatesState() }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            _state.update { it.copy(loading = false, templates = list, error = "") }
        } catch (p: ShellProblem) {
            if (p.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = p.message ?: "Could not load templates.") }
        }
    }

    fun startNew() = _state.update { it.copy(editing = TemplateDraft(), error = "") }
    fun change(t: ChecklistTemplate) = _state.update {
        it.copy(editing = TemplateDraft(t.id, t.name, t.items.joinToString("\n"), TemplateWords.categories(t), t.links.filter { l -> l.kind != ChecklistTemplateLink.Kind.event_category }), error = "")
    }
    fun name(v: String) = _state.update { s -> s.copy(editing = s.editing?.copy(name = v.take(100))) }
    fun lines(v: String) = _state.update { s -> s.copy(editing = s.editing?.copy(lines = v)) }
    fun categories(v: String) = _state.update { s -> s.copy(editing = s.editing?.copy(categories = v)) }
    fun cancel() = _state.update { it.copy(editing = null, starting = null, error = "") }

    fun save() {
        val d = _state.value.editing ?: return
        val g = groupId ?: return
        val cats = d.categories.split(',').map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        val request = ChecklistTemplateRequest(
            name = d.name,
            items = d.lines.split('\n').map { it.trim() }.filter { it.isNotEmpty() },
            links = d.keep + cats.map { ChecklistTemplateLink(ChecklistTemplateLink.Kind.event_category, it) },
        )
        run("Could not save the template.") { b -> b.save(g, d.id, request); _state.update { it.copy(editing = null) }; load() }
    }

    fun retire() {
        val id = _state.value.editing?.id ?: return
        val g = groupId ?: return
        run("Could not remove the template.") { b -> b.retire(g, id); _state.update { it.copy(editing = null) }; load() }
    }

    fun chooseStart(t: ChecklistTemplate) = _state.update { it.copy(starting = t, forWho = "", error = "") }
    fun forWho(id: String) = _state.update { it.copy(forWho = id) }

    fun start() {
        val t = _state.value.starting ?: return
        val g = groupId ?: return
        val who = _state.value.forWho.ifEmpty { null }
        run("Could not start the checklist.") { b -> b.start(g, t.id, who); _state.update { it.copy(starting = null) }; onStarted(g) }
    }

    private fun run(fallback: String, block: suspend (TemplatesBackend) -> Unit) {
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b)
                _state.update { it.copy(busy = false) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(busy = false, error = p.message ?: fallback) }
            }
        }
    }
}

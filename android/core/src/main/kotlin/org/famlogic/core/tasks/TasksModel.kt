package org.famlogic.core.tasks

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Task
import org.famlogic.core.session.ShellProblem

/** The task being edited: a new one, or an existing one. */
sealed interface Editing {
    data object New : Editing
    data class Existing(val task: Task) : Editing
}

data class TasksState(
    val tab: TaskTab = TaskTab.Tasks,
    val all: List<Task> = emptyList(),
    val members: List<Member> = emptyList(),
    val loading: Boolean = true,
    val error: String = "",
    val adding: Boolean = false,
    val editing: Editing? = null,
    val saving: Boolean = false,
    val editorError: String = "",
    val confirmDelete: Task? = null,
) {
    val shown: List<Task> get() = all.filter { TaskTab.of(it.kind) == tab }
    val who: Map<String, String> get() = members.associate { it.membershipId to it.displayName }
}

/**
 * Tasks, Checklists, Chores and Routines: four views of the same records, as on the web.
 * Behaviour only; screens show [state] and call these functions. When a change fails the list is loaded again,
 * so the screen never shows something the server did not accept.
 */
class TasksModel(
    private val backend: () -> TasksBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(TasksState())
    val state: StateFlow<TasksState> = _state

    private var groupId: String? = null

    /** Show the tasks of this group. Calling again for the same group just reloads. */
    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = TasksState(tab = _state.value.tab)
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            runCatching { b.members(groupId) }.onSuccess { m -> _state.update { it.copy(members = m) } }  // naming people is optional
            load()
        }
    }

    /** Forget everything shown (signed out, or another server). */
    fun clear() { groupId = null; _state.value = TasksState() }

    fun selectTab(tab: TaskTab) = _state.update { it.copy(tab = tab, error = "") }

    fun reload() { scope.launch { load() } }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val all = TaskTab.entries.flatMap { b.list(g, it) }
            _state.update { it.copy(all = all, loading = false, error = "") }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(loading = false, error = e.message ?: "Could not load tasks.") }
        }
    }

    /** The quick add box: a title, and for a checklist its first item. Chores and routines are made with More options. */
    fun addQuick(title: String, firstItem: String = "") {
        val t = title.trim()
        if (t.isEmpty()) return
        val tab = _state.value.tab
        if (tab == TaskTab.Chores || tab == TaskTab.Routines) return
        if (tab == TaskTab.Checklists && firstItem.isBlank()) return
        change(adding = true) { b, g ->
            b.create(g, TaskDraft(title = t, items = if (tab == TaskTab.Checklists) listOf(DraftItem(null, firstItem.trim(), false)) else emptyList()))
        }
    }

    fun toggle(task: Task) = change { b, g -> b.setDone(g, task, task.status != Task.Status.done) }

    fun tick(task: Task, itemId: String, done: Boolean) = change { b, g -> b.setItem(g, task, itemId, done) }

    fun askDelete(task: Task?) = _state.update { it.copy(confirmDelete = task) }

    fun delete(task: Task) {
        _state.update { it.copy(editing = null, confirmDelete = null) }
        change { b, g -> b.delete(g, task.id) }
    }

    fun edit(e: Editing?) = _state.update { it.copy(editing = e, editorError = "", confirmDelete = null) }

    /** Save the editor. Closes it when the server accepts the change. */
    fun save(draft: TaskDraft) {
        val e = _state.value.editing ?: return
        if (draft.title.isBlank()) {
            _state.update { it.copy(editorError = "Give it a title.") }
            return
        }
        val g = groupId ?: return
        _state.update { it.copy(saving = true, editorError = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                when (e) {
                    Editing.New -> b.create(g, draft)
                    is Editing.Existing -> b.edit(g, e.task, draft)
                }
                _state.update { it.copy(saving = false, editing = null) }
                load()
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(saving = false, editorError = p.message ?: "Could not save this task.") }
            }
        }
    }

    private fun change(adding: Boolean = false, block: suspend (TasksBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(error = "", adding = adding) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b, g)
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _state.update { it.copy(error = p.message ?: "Could not change that.") }
            }
            _state.update { it.copy(adding = false) }
            load()
        }
    }
}

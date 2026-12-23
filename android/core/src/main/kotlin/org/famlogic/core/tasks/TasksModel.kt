package org.famlogic.core.tasks

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Task
import org.famlogic.core.calendar.WallTime
import org.famlogic.core.session.ShellProblem

/** The task being edited: a new one, or an existing one. */
sealed interface Editing {
    data object New : Editing
    data class Existing(val task: Task) : Editing
}

/** The open tasks that are mine, for the My tasks tile on Home. */
data class MineState(val loaded: Boolean = false, val failed: Boolean = false, val tasks: List<Task> = emptyList())

/** The My tasks tile's rule, the same as the web's: open, assigned to me or private to me, and not waiting on something. */
object MineRules {
    fun mine(all: List<Task>, membershipId: String): List<Task> =
        all.filter { it.status == Task.Status.open && (membershipId in it.assignees || (it.`private` && it.owner == membershipId)) && !it.waiting.blocked }

    /** How many titles the tile shows: four on a tile two rows or taller, else only a count. */
    fun rows(h: Int) = if (h >= 2) 4 else 1
}

/** Changing what kind of task this is, after seeing exactly what would change. */
data class ConvertState(
    val task: Task,
    val to: Task.Kind,
    val rule: String = "",
    val lines: String = "",
    val plan: org.famlogic.core.api.models.ConvertPlan? = null,
    val confirmed: Boolean = false,
    val busy: Boolean = false,
    val error: String = "",
) {
    val kinds: List<Task.Kind> get() = Task.Kind.entries.filter { it != task.kind }
    val needsRepeat: Boolean get() = (to == Task.Kind.chore || to == Task.Kind.routine) && task.repeat == null
    val needsItems: Boolean get() = (to == Task.Kind.checklist || to == Task.Kind.routine) && task.items.isEmpty()
    val ready: Boolean get() = plan != null && (!plan.needsConfirmation || confirmed)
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
    val converting: ConvertState? = null,
    /** Titles of new tasks kept on this device until the connection returns. */
    val waitingNew: List<String> = emptyList(),
    /** Kinds of day (id and name) reminders can be limited to; empty when this person may not read them, and then the choices are not offered. */
    val dayKinds: List<Pair<String, String>> = emptyList(),
    /** Due times whose reminders were held for this person's kind of day. Never names the kind. */
    val held: List<String> = emptyList(),
    /** The Snooze panel, when open for a task. */
    val snoozing: SnoozeState? = null,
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
    /** Where a change waits when there is no connection; null when nothing can wait. */
    private val queue: TaskQueue? = null,
    /** The person's own zone and clock; snooze shortcuts are worked out on the device. */
    private val zone: java.time.ZoneId = java.time.ZoneId.systemDefault(),
    private val clock: () -> java.time.Instant = java.time.Instant::now,
) {
    private val _state = MutableStateFlow(TasksState())
    val state: StateFlow<TasksState> = _state

    private var groupId: String? = null

    private val _mine = MutableStateFlow(MineState())
    val mine: StateFlow<MineState> = _mine

    /** Load the tasks for the My tasks tile. Failing here only means the tile says so; it never blocks Home. */
    fun refreshMine(groupId: String, membershipId: String) {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val all = b.list(groupId, TaskTab.Tasks)
                _mine.value = MineState(loaded = true, tasks = MineRules.mine(all, membershipId))
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                _mine.value = MineState(loaded = true, failed = true)
            }
        }
    }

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
    fun clear() { groupId = null; _state.value = TasksState(); _mine.value = MineState() }

    fun selectTab(tab: TaskTab) = _state.update { it.copy(tab = tab, error = "") }

    fun reload() { scope.launch { load() } }

    /** A task asked for by id (a search result): opens it on its own tab once it is known, and does nothing when it is not there. */
    fun reveal(taskId: String) { wanted = taskId; showWanted() }
    private var wanted: String? = null
    private fun showWanted() {
        val id = wanted ?: return
        val t = _state.value.all.firstOrNull { it.id == id } ?: return
        wanted = null
        _state.update { it.copy(tab = TaskTab.of(t.kind), editing = Editing.Existing(t), editorError = "", confirmDelete = null) }
    }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val all = TaskTab.entries.flatMap { b.list(g, it) }
            val waiting = queue?.waiting(g)?.map { it.second } ?: emptyList()
            _state.update { it.copy(all = TaskOverlay.apply(all, waiting), waitingNew = TaskOverlay.newTitles(waiting), loading = false, error = "") }
            showWanted()
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            // With no connection the Offline banner already says so, and the list on screen stays.
            val quiet = e.offline && queue != null && _state.value.all.isNotEmpty()
            _state.update { it.copy(loading = false, error = if (quiet) "" else e.message ?: "Could not load tasks.") }
        }
    }

    /** The quick add box: a title, and for a checklist its first item. Chores and routines are made with More options. */
    fun addQuick(title: String, firstItem: String = "") {
        val t = title.trim()
        if (t.isEmpty()) return
        val tab = _state.value.tab
        if (tab == TaskTab.Chores || tab == TaskTab.Routines) return
        if (tab == TaskTab.Checklists && firstItem.isBlank()) return
        val items = if (tab == TaskTab.Checklists) listOf(firstItem.trim()) else emptyList()
        change(adding = true, waits = TaskChange.Create(t, items)) { b, g ->
            b.create(g, TaskDraft(title = t, items = items.map { DraftItem(null, it, false) }))
        }
    }

    fun toggle(task: Task) {
        val done = task.status != Task.Status.done
        change(waits = TaskChange.Complete(task.id, task.revision, done)) { b, g -> b.setDone(g, task, done) }
    }

    fun tick(task: Task, itemId: String, done: Boolean) =
        change(waits = TaskChange.Item(task.id, task.revision, itemId, done)) { b, g -> b.setItem(g, task, itemId, done) }

    fun askDelete(task: Task?) = _state.update { it.copy(confirmDelete = task) }

    fun delete(task: Task) {
        _state.update { it.copy(editing = null, confirmDelete = null) }
        change { b, g -> b.delete(g, task.id) }
    }

    fun edit(e: Editing?) {
        _state.update { it.copy(editing = e, editorError = "", confirmDelete = null, held = emptyList()) }
        val g = groupId ?: return
        if (e == null) return
        scope.launch {
            val b = backend() ?: return@launch
            val kinds = b.dayKinds(g)
            val held = (e as? Editing.Existing)?.task?.takeIf { !it.reminders.isNullOrEmpty() }?.let { b.heldReminders(g, it.id) }.orEmpty()
            _state.update { if (it.editing == e) it.copy(dayKinds = kinds, held = held) else it }
        }
    }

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

    /** Runs one change. With no connection a change that may wait ([waits]) is kept on this device and shown as done; the rest say so. */
    private fun change(adding: Boolean = false, waits: TaskChange? = null, block: suspend (TasksBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(error = "", adding = adding) }
        scope.launch {
            val b = backend() ?: return@launch
            val q = queue
            try {
                if (waits != null && q != null && q.offline) keep(q, g, waits) else block(b, g)
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                if (p.offline && waits != null && q != null) keep(q, g, waits)
                else _state.update { it.copy(error = p.message ?: "Could not change that.") }
            }
            _state.update { it.copy(adding = false) }
            load()
        }
    }

    private fun keep(q: TaskQueue, g: String, change: TaskChange) {
        q.add(g, change)
        _state.update { it.copy(all = TaskOverlay.apply(it.all, listOf(change)), waitingNew = it.waitingNew + TaskOverlay.newTitles(listOf(change))) }
    }

    // Snooze

    private fun snooze(f: (SnoozeState) -> SnoozeState) = _state.update { st -> st.snoozing?.let { st.copy(snoozing = f(it)) } ?: st }

    fun startSnooze(task: Task) {
        val g = groupId ?: return
        _state.update { it.copy(snoozing = SnoozeState(task), editing = null) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val mine = b.snoozes(g).filter { it.recordRef == task.id }
                val value = b.snoozeShortcuts(g)
                val places = b.places(g)
                snooze { it.copy(loaded = true, mine = mine, value = value, places = places) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                snooze { it.copy(loaded = true, error = p.message ?: "Could not open this.") }
            }
        }
    }

    fun closeSnooze() = _state.update { it.copy(snoozing = null) }
    fun snoozeCustom(v: String) = snooze { it.copy(custom = v) }

    /** Puts my reminder off until a shortcut's time, worked out now in my zone. */
    fun snoozeWith(shortcutId: String) {
        val s = SnoozeShortcuts.ALL.firstOrNull { it.id == shortcutId } ?: return
        snoozeUntil(s.at(clock().atZone(zone)).toOffsetDateTime())
    }

    /** Puts my reminder off until the typed date and time in my zone; says so when it cannot be read. */
    fun snoozeCustomTime() {
        val at = WallTime.parse(_state.value.snoozing?.custom.orEmpty(), false)
        if (at == null) { snooze { it.copy(error = "Enter a date and time, such as 2026-12-24 18:00.") }; return }
        snoozeUntil(at.atZone(zone).toOffsetDateTime())
    }

    fun snoozePlace(id: String) = snooze { it.copy(placeId = id) }

    /** Until I get to the chosen place, and never longer than a day: a reminder is not lost while location is off. */
    fun snoozeAtPlace() {
        val place = _state.value.snoozing?.placeId?.takeIf { it.isNotEmpty() } ?: return
        snoozeUntil(clock().plusSeconds(24 * 3600L).atZone(zone).toOffsetDateTime(), place)
    }

    private fun snoozeUntil(until: java.time.OffsetDateTime, placeId: String? = null) {
        val g = groupId ?: return
        val task = _state.value.snoozing?.task ?: return
        snooze { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.snooze(g, task.id, until, placeId)
                _state.update { it.copy(snoozing = null) }
                load()
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                snooze { it.copy(busy = false, error = p.message ?: "Could not snooze that.") }
            }
        }
    }

    fun cancelSnooze(id: String) {
        val g = groupId ?: return
        snooze { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.cancelSnooze(g, id)
                snooze { it.copy(mine = it.mine.filter { m -> m.id != id }) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                snooze { it.copy(error = p.message ?: "Could not cancel that.") }
            }
        }
    }

    fun editShortcuts(on: Boolean) = snooze { it.copy(editing = on, picked = if (on) it.list.map { s -> s.id } else it.picked) }
    fun togglePicked(id: String) = snooze { it.copy(picked = if (id in it.picked) it.picked - id else it.picked + id) }

    fun saveShortcuts() {
        val g = groupId ?: return
        val st = _state.value.snoozing ?: return
        // Keep my order for the ones still ticked, then add newly ticked ones after.
        val keep = st.picked.filter { id -> st.list.any { it.id == id } } + st.picked.filter { id -> st.list.none { it.id == id } }
        val v = SnoozeShortcuts.toValue(SnoozeShortcuts.chosen(keep.joinToString(",")))
        snooze { it.copy(error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.setSnoozeShortcuts(g, v)
                snooze { it.copy(value = v, editing = false) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                snooze { it.copy(error = p.message ?: "Could not save your shortcuts.") }
            }
        }
    }

    // Convert

    fun startConvert(task: Task) = _state.update {
        it.copy(editing = null, confirmDelete = null, converting = ConvertState(task, Task.Kind.entries.first { k -> k != task.kind }))
    }

    private fun convert(f: (ConvertState) -> ConvertState) = _state.update { st -> st.converting?.let { st.copy(converting = f(it)) } ?: st }

    fun convertTo(kind: Task.Kind) = convert { it.copy(to = kind, plan = null, confirmed = false, error = "") }
    fun convertRule(v: String) = convert { it.copy(rule = v, plan = null, confirmed = false) }
    fun convertLines(v: String) = convert { it.copy(lines = v, plan = null, confirmed = false) }
    fun convertConfirm(on: Boolean) = convert { it.copy(confirmed = on) }
    fun cancelConvert() = _state.update { it.copy(converting = null) }

    private fun items(c: ConvertState) = c.lines.lines()

    /** Ask the server what converting would do. */
    fun showPlan() {
        val c = _state.value.converting ?: return
        val g = groupId ?: return
        convert { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.convert(g, c.task, c.to, c.rule, items(c), preview = true, confirmed = false)
                convert { it.copy(busy = false, plan = r.plan, confirmed = false) }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                convert { it.copy(busy = false, plan = null, error = p.message ?: "Could not work that out.") }
            }
        }
    }

    /** Do the conversion the plan showed. Closes when it is applied. */
    fun applyConvert() {
        val c = _state.value.converting ?: return
        val g = groupId ?: return
        if (!c.ready) return
        convert { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.convert(g, c.task, c.to, c.rule, items(c), preview = false, confirmed = c.confirmed)
                if (r.applied) {
                    _state.update { it.copy(converting = null) }
                    load()
                } else {
                    convert { it.copy(busy = false, plan = r.plan) }
                }
            } catch (p: ShellProblem) {
                if (p.signedOut) onSignedOut()
                convert { it.copy(busy = false, error = p.message ?: "Could not convert it.") }
            }
        }
    }
}

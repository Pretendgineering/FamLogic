package org.famlogic.core.tasks

import java.io.IOException
import java.util.UUID
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.TasksApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AssignTaskRequest
import org.famlogic.core.api.models.ConvertTaskRequest
import org.famlogic.core.api.models.ConvertTaskResult
import org.famlogic.core.api.models.CreateTaskRequest
import org.famlogic.core.api.models.TaskRepeat
import org.famlogic.core.api.models.EditTaskRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SetPrerequisitesRequest
import org.famlogic.core.api.models.SetTaskItemRequest
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskChangeRequest
import org.famlogic.core.api.models.TaskItemInput
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** The four tabs, in the order the spec fixes (06T). */
enum class TaskTab(val id: String, val label: String, val kind: Task.Kind) {
    Tasks("tasks", "Tasks", Task.Kind.single),
    Checklists("checklists", "Checklists", Task.Kind.checklist),
    Chores("chores", "Chores", Task.Kind.chore),
    Routines("routines", "Routines", Task.Kind.routine);

    companion object {
        fun of(kind: Task.Kind) = entries.first { it.kind == kind }
    }
}

data class DraftItem(val id: String?, val text: String, val done: Boolean)

/** What the editor holds. Times are already in the server's form (empty for none). */
data class TaskDraft(
    val title: String = "",
    val notes: String = "",
    val priority: Task.Priority = Task.Priority.normal,
    val due: String = "",
    val items: List<DraftItem> = emptyList(),
    val assignees: List<String> = emptyList(),
    val prerequisites: List<String> = emptyList(),
    /** Minutes before it is due that a reminder goes out; up to five. */
    val reminders: List<Int> = emptyList(),
    /** Remind only people on these kinds of day; none means every day. */
    val onlyKinds: List<String> = emptyList(),
    /** Hold reminders back from people on these kinds of day. */
    val exceptKinds: List<String> = emptyList(),
) {
    companion object {
        fun of(t: Task) = TaskDraft(t.title, t.notes, t.priority, t.due, t.items.map { DraftItem(it.id, it.text, it.done) }, t.assignees, t.prerequisites, t.reminders.orEmpty().sorted(), t.onlyKinds.orEmpty(), t.exceptKinds.orEmpty())
    }
}

/** What the tasks screens need from the server. */
interface TasksBackend {
    /** Kinds of day (id and name) a reminder can be limited to; empty for someone who may not read them. */
    suspend fun dayKinds(groupId: String): List<Pair<String, String>> = emptyList()
    /** Due times whose reminders were held back for this person's kind of day. */
    suspend fun heldReminders(groupId: String, taskId: String): List<String> = emptyList()
    /** My own waiting snoozes (a snooze puts only my reminder off). */
    suspend fun snoozes(groupId: String): List<org.famlogic.core.api.models.ReminderSnooze> = emptyList()
    /** With a [placeId], the reminder comes back on arrival at that saved place, or at [until] if the person has not arrived. */
    suspend fun snooze(groupId: String, taskId: String, until: java.time.OffsetDateTime, placeId: String? = null) { throw ShellProblem("This cannot be done yet.") }
    /** The saved places I can see, as id and name; empty when there are none or they cannot be read. */
    suspend fun places(groupId: String): List<Pair<String, String>> = emptyList()
    suspend fun cancelSnooze(groupId: String, snoozeId: String) { throw ShellProblem("This cannot be done yet.") }
    /** The saved `snooze.shortcuts` setting, or null when never chosen. */
    suspend fun snoozeShortcuts(groupId: String): String? = null
    suspend fun setSnoozeShortcuts(groupId: String, value: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun list(groupId: String, tab: TaskTab): List<Task>
    suspend fun members(groupId: String): List<Member>
    suspend fun create(groupId: String, draft: TaskDraft): Task
    suspend fun edit(groupId: String, current: Task, draft: TaskDraft): Task
    suspend fun setDone(groupId: String, task: Task, done: Boolean): Task
    suspend fun setItem(groupId: String, task: Task, itemId: String, done: Boolean): Task
    suspend fun delete(groupId: String, taskId: String)
    /** Show what converting would do ([preview]), or do it. Nothing is removed until [confirmed] when the plan removes something. */
    suspend fun convert(groupId: String, task: Task, to: Task.Kind, rule: String, addItems: List<String>, preview: Boolean, confirmed: Boolean): ConvertTaskResult
    /** Sends one change that waited on the device. [changeId] is the id it was queued with, so a repeat is applied once. */
    suspend fun apply(groupId: String, change: TaskChange, changeId: String) { throw ShellProblem("This cannot be sent yet.") }
}

/** The task changes that may wait on the device when there is no connection. */
sealed interface TaskChange {
    data class Create(val title: String, val items: List<String> = emptyList()) : TaskChange
    data class Complete(val taskId: String, val revision: Int, val done: Boolean) : TaskChange
    data class Item(val taskId: String, val revision: Int, val itemId: String, val done: Boolean) : TaskChange
}

fun newChangeId(): String = UUID.randomUUID().toString()

/** The real thing, over the generated client. Every change carries a fresh change id so a repeated send is applied once. */
class ApiTasksBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : TasksBackend {
    private val api = TasksApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)

    override suspend fun list(groupId: String, tab: TaskTab) =
        guarded { api.listTasks(groupId, TasksApi.TabListTasks.entries.first { it.value == tab.id }).tasks }

    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    private val settings = org.famlogic.core.api.apis.SettingsApi(baseUrl, client)
    override suspend fun snoozes(groupId: String) = guarded { api.listReminderSnoozes(groupId).snoozes }
    override suspend fun snooze(groupId: String, taskId: String, until: java.time.OffsetDateTime, placeId: String?) {
        guarded { api.snoozeReminder(groupId, org.famlogic.core.api.models.SnoozeReminderRequest(recordRef = taskId, until = until, placeId = placeId)) }
    }
    override suspend fun places(groupId: String) = runCatching { org.famlogic.core.api.apis.MapApi(baseUrl, client).listPlaces(groupId).places.map { it.id to it.name } }.getOrDefault(emptyList())
    override suspend fun cancelSnooze(groupId: String, snoozeId: String) { guarded { api.cancelReminderSnooze(groupId, snoozeId) } }
    override suspend fun snoozeShortcuts(groupId: String) = guarded { settings.listMySettings(groupId).settings.firstOrNull { it.key == SnoozeShortcuts.KEY }?.value as? String }
    override suspend fun setSnoozeShortcuts(groupId: String, value: String) { guarded { settings.setMySetting(groupId, SnoozeShortcuts.KEY, org.famlogic.core.api.models.SetMySettingRequest(value)) } }
    override suspend fun dayKinds(groupId: String) = runCatching { org.famlogic.core.api.apis.DayprofilesApi(baseUrl, client).listDayProfiles(groupId).profiles.map { it.id to it.name } }.getOrDefault(emptyList())
    override suspend fun heldReminders(groupId: String, taskId: String) = runCatching { api.listHeldTaskReminders(groupId, taskId).due }.getOrDefault(emptyList())

    override suspend fun create(groupId: String, draft: TaskDraft): Task = guarded {
        val items = draft.items.map { it.text.trim() }.filter { it.isNotEmpty() }
        var t = api.createTask(
            groupId,
            CreateTaskRequest(
                title = draft.title.trim(),
                changeId = newChangeId(),
                notes = draft.notes.ifEmpty { null },
                priority = draft.priority.takeIf { it != Task.Priority.normal }?.let { p -> CreateTaskRequest.Priority.entries.first { it.value == p.value } },
                due = draft.due.ifEmpty { null },
                assignees = draft.assignees.ifEmpty { null },
                items = items.ifEmpty { null },
                reminders = draft.reminders.takeIf { draft.due.isNotEmpty() && it.isNotEmpty() },
                onlyKinds = draft.onlyKinds.ifEmpty { null },
                exceptKinds = draft.exceptKinds.ifEmpty { null },
            ),
        )
        if (draft.prerequisites.isNotEmpty()) t = api.setTaskPrerequisites(groupId, t.id, SetPrerequisitesRequest(t.revision, newChangeId(), draft.prerequisites))
        t
    }

    override suspend fun edit(groupId: String, current: Task, draft: TaskDraft): Task = guarded {
        var cur = current
        val next = draft.items.filter { it.text.isNotBlank() }.map { TaskItemInput(text = it.text.trim(), done = it.done, id = it.id) }
        val itemsChanged = next.map { Triple(it.id, it.text, it.done) } != cur.items.map { Triple<String?, String, Boolean>(it.id, it.text, it.done) }
        val title = draft.title.trim()
        val remindersChanged = draft.reminders != cur.reminders.orEmpty().sorted()
        val onlyChanged = draft.onlyKinds.sorted() != cur.onlyKinds.orEmpty().sorted()
        val exceptChanged = draft.exceptKinds.sorted() != cur.exceptKinds.orEmpty().sorted()
        val changed = title != cur.title || draft.notes != cur.notes || draft.priority != cur.priority || draft.due != cur.due || itemsChanged || remindersChanged || onlyChanged || exceptChanged
        if (changed) {
            cur = api.editTask(
                groupId, cur.id,
                EditTaskRequest(
                    baseRevision = cur.revision, changeId = newChangeId(),
                    title = title.takeIf { it != cur.title },
                    notes = draft.notes.takeIf { it != cur.notes },
                    priority = draft.priority.takeIf { it != cur.priority }?.let { p -> EditTaskRequest.Priority.entries.first { it.value == p.value } },
                    due = draft.due.takeIf { it != cur.due },
                    items = next.takeIf { itemsChanged },
                    reminders = draft.reminders.takeIf { remindersChanged },
                    onlyKinds = draft.onlyKinds.takeIf { onlyChanged },
                    exceptKinds = draft.exceptKinds.takeIf { exceptChanged },
                ),
            )
        }
        if (draft.assignees.sorted() != cur.assignees.sorted()) cur = api.assignTask(groupId, cur.id, AssignTaskRequest(cur.revision, newChangeId(), draft.assignees))
        if (draft.prerequisites.sorted() != cur.prerequisites.sorted()) cur = api.setTaskPrerequisites(groupId, cur.id, SetPrerequisitesRequest(cur.revision, newChangeId(), draft.prerequisites))
        cur
    }

    override suspend fun setDone(groupId: String, task: Task, done: Boolean): Task = guarded {
        val req = TaskChangeRequest(task.revision, newChangeId())
        if (done) api.completeTask(groupId, task.id, req) else api.reopenTask(groupId, task.id, req)
    }

    override suspend fun setItem(groupId: String, task: Task, itemId: String, done: Boolean) =
        guarded { api.setTaskItem(groupId, task.id, itemId, SetTaskItemRequest(task.revision, newChangeId(), done)) }

    override suspend fun delete(groupId: String, taskId: String) = guarded { api.deleteTask(groupId, taskId) }

    override suspend fun apply(groupId: String, change: TaskChange, changeId: String) {
        guarded {
            when (change) {
                is TaskChange.Create -> api.createTask(groupId, CreateTaskRequest(title = change.title, changeId = changeId, items = change.items.ifEmpty { null }))
                is TaskChange.Complete -> {
                    val req = TaskChangeRequest(change.revision, changeId)
                    if (change.done) api.completeTask(groupId, change.taskId, req) else api.reopenTask(groupId, change.taskId, req)
                }
                is TaskChange.Item -> api.setTaskItem(groupId, change.taskId, change.itemId, SetTaskItemRequest(change.revision, changeId, change.done))
            }
        }
    }

    override suspend fun convert(groupId: String, task: Task, to: Task.Kind, rule: String, addItems: List<String>, preview: Boolean, confirmed: Boolean) = guarded {
        api.convertTask(
            groupId, task.id,
            ConvertTaskRequest(
                baseRevision = task.revision, changeId = newChangeId(), to = ConvertTaskRequest.To.entries.first { it.value == to.value },
                repeat = rule.trim().takeIf { it.isNotEmpty() }?.let { TaskRepeat(it) },
                addItems = addItems.map { it.trim() }.filter { it.isNotEmpty() }.ifEmpty { null },
                confirmed = if (preview) null else confirmed, preview = if (preview) true else null,
            ),
        )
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

package org.famlogic.feature.shell

import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.TaskItem
import org.famlogic.core.api.models.TaskWaiting
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.TaskDraft
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.tasks.TasksBackend

/** Made-up Cedar people and chores. */
val cedarMembers = listOf(
    Member("m-g1", "Mira", true, false),
    Member("m-2", "Jonas", false, false),
    Member("m-3", "Ada", false, false),
)

fun task(
    id: String,
    title: String,
    kind: Task.Kind = Task.Kind.single,
    priority: Task.Priority = Task.Priority.normal,
    due: String = "",
    done: Boolean = false,
    assignees: List<String> = emptyList(),
    items: List<TaskItem> = emptyList(),
    blocked: Boolean = false,
) = Task(
    id = id, revision = 1, kind = kind, title = title, notes = "", priority = priority,
    status = if (done) Task.Status.done else Task.Status.open,
    start = "", due = due, assignees = assignees, items = items, prerequisites = emptyList(),
    waiting = TaskWaiting(blocked, emptyList(), 0), owner = "m-g1", `private` = false,
    audience = TaskAudience(TaskAudience.Kind.everyone), completedAt = "", completedBy = "", history = emptyList(),
)

val cedarTasks = listOf(
    task("t1", "Book the dentist", priority = Task.Priority.high, due = "2026-12-23T09:00:00Z", assignees = listOf("m-g1")),
    task("t2", "Water the plants", done = true, assignees = listOf("m-2")),
    task("t3", "Pack for the lake", Task.Kind.checklist, items = listOf(TaskItem("i1", "Towels", false), TaskItem("i2", "Sunscreen", true))),
    task("t4", "Take out the bins", Task.Kind.chore, assignees = listOf("m-3")),
    task("t5", "Morning stretch", Task.Kind.routine),
    task("t6", "Send the invitations", blocked = true),
)

/** A server for tasks that does what the test says. */
class FakeTasks(var tasks: List<Task> = cedarTasks) : TasksBackend {
    var failWith: ShellProblem? = null
    val created = mutableListOf<TaskDraft>()
    val edits = mutableListOf<TaskDraft>()
    var kinds: List<Pair<String, String>> = emptyList()
    var held: List<String> = emptyList()
    override suspend fun dayKinds(groupId: String) = kinds
    override suspend fun heldReminders(groupId: String, taskId: String) = held
    val deleted = mutableListOf<String>()
    val snoozed = mutableListOf<Pair<String, java.time.OffsetDateTime>>()
    var waiting = listOf<org.famlogic.core.api.models.ReminderSnooze>()
    var shortcuts: String? = null
    override suspend fun snoozes(groupId: String) = waiting
    var snoozePlaces = emptyList<Pair<String, String>>()
    var snoozedAt = mutableListOf<String?>()
    override suspend fun places(groupId: String) = snoozePlaces
    override suspend fun snooze(groupId: String, taskId: String, until: java.time.OffsetDateTime, placeId: String?) { check(); snoozed += taskId to until; snoozedAt += placeId }
    override suspend fun cancelSnooze(groupId: String, snoozeId: String) { waiting = waiting.filter { it.id != snoozeId } }
    override suspend fun snoozeShortcuts(groupId: String) = shortcuts
    override suspend fun setSnoozeShortcuts(groupId: String, value: String) { shortcuts = value }

    private fun check() { failWith?.let { throw it } }

    override suspend fun list(groupId: String, tab: TaskTab): List<Task> { check(); return tasks.filter { it.kind == tab.kind } }
    override suspend fun members(groupId: String) = cedarMembers
    override suspend fun create(groupId: String, draft: TaskDraft): Task {
        check(); created += draft
        val t = task("n${created.size}", draft.title.trim(), priority = draft.priority, due = draft.due,
            items = draft.items.mapIndexed { i, d -> TaskItem("ni$i", d.text, d.done) })
        tasks = tasks + t
        return t
    }
    override suspend fun edit(groupId: String, current: Task, draft: TaskDraft): Task {
        check(); edits += draft
        val t = current.copy(title = draft.title.trim(), notes = draft.notes, priority = draft.priority, due = draft.due, assignees = draft.assignees)
        tasks = tasks.map { if (it.id == t.id) t else it }
        return t
    }
    override suspend fun setDone(groupId: String, task: Task, done: Boolean): Task {
        check()
        val t = task.copy(status = if (done) Task.Status.done else Task.Status.open)
        tasks = tasks.map { if (it.id == t.id) t else it }
        return t
    }
    override suspend fun setItem(groupId: String, task: Task, itemId: String, done: Boolean): Task {
        check()
        val t = task.copy(items = task.items.map { if (it.id == itemId) it.copy(done = done) else it })
        tasks = tasks.map { if (it.id == t.id) t else it }
        return t
    }
    val converted = mutableListOf<List<Any>>()
    var plan = org.famlogic.core.api.models.ConvertPlan("single", "checklist", listOf("It becomes a checklist."), emptyList(), false)
    override suspend fun convert(groupId: String, task: Task, to: Task.Kind, rule: String, addItems: List<String>, preview: Boolean, confirmed: Boolean): org.famlogic.core.api.models.ConvertTaskResult {
        check()
        if (preview) return org.famlogic.core.api.models.ConvertTaskResult(false, plan)
        if (plan.needsConfirmation && !confirmed) return org.famlogic.core.api.models.ConvertTaskResult(false, plan)
        converted += listOf(task.id, to, rule, addItems)
        val t = task.copy(kind = to)
        tasks = tasks.map { if (it.id == t.id) t else it }
        return org.famlogic.core.api.models.ConvertTaskResult(true, plan, t)
    }
    override suspend fun delete(groupId: String, taskId: String) { check(); deleted += taskId; tasks = tasks.filter { it.id != taskId } }
}

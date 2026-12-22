package org.famlogic.core.tasks

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.TaskWaiting
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.sync.MemoryCursors
import org.famlogic.core.sync.MemoryOutboxStorage
import org.famlogic.core.sync.Outbox
import org.famlogic.core.sync.SendResult
import org.famlogic.core.sync.SyncModel
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private fun task(id: String, done: Boolean = false) = Task(
    id = id, revision = 4, kind = Task.Kind.single, title = id, notes = "", priority = Task.Priority.normal,
    status = if (done) Task.Status.done else Task.Status.open, start = "", due = "", assignees = emptyList(), items = emptyList(),
    prerequisites = emptyList(), waiting = TaskWaiting(false, emptyList(), 0), owner = "m1", `private` = false,
    audience = TaskAudience(TaskAudience.Kind.everyone), completedAt = "", completedBy = "", history = emptyList(),
)

/** A server that can be unreachable, and that applies a change id once. */
private class FlakyTasks(var online: Boolean = false, var refuse: ShellProblem? = null) : TasksBackend {
    val applied = mutableListOf<Pair<String, TaskChange>>()
    var all = listOf(task("t1"))
    override suspend fun list(groupId: String, tab: TaskTab): List<Task> {
        if (!online) throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
        return if (tab == TaskTab.Tasks) all else emptyList()
    }
    override suspend fun members(groupId: String) = emptyList<org.famlogic.core.api.models.Member>()
    override suspend fun create(groupId: String, draft: TaskDraft): Task = throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    override suspend fun edit(groupId: String, current: Task, draft: TaskDraft): Task = error("not used")
    override suspend fun setDone(groupId: String, task: Task, done: Boolean): Task = throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    override suspend fun setItem(groupId: String, task: Task, itemId: String, done: Boolean): Task = throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    override suspend fun delete(groupId: String, taskId: String) = error("not used")
    override suspend fun convert(groupId: String, task: Task, to: Task.Kind, rule: String, addItems: List<String>, preview: Boolean, confirmed: Boolean): org.famlogic.core.api.models.ConvertTaskResult = error("not used")
    override suspend fun apply(groupId: String, change: TaskChange, changeId: String) {
        if (!online) throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
        refuse?.let { throw it }
        if (applied.none { it.first == changeId }) applied += changeId to change
    }
}

class TaskQueueTest {
    private val scope = CoroutineScope(Dispatchers.Unconfined)

    private fun rig(server: FlakyTasks): Triple<TasksModel, SyncModel, Outbox> {
        val outbox = Outbox(MemoryOutboxStorage())
        lateinit var sync: SyncModel
        sync = SyncModel({ null }, outbox, MemoryCursors(), scope, sender = { c -> sendTaskChange(server, c) })
        val queue = object : TaskQueue {
            override val offline get() = sync.state.value.offline
            override fun add(groupId: String, change: TaskChange) = sync.queue(TaskQueueCodec.kind(change), groupId, TaskQueueCodec.payload(change), TaskQueueCodec.record(change), TaskQueueCodec.revision(change))
            override fun waiting(groupId: String) = sync.waiting(groupId).mapNotNull { c -> TaskQueueCodec.read(c)?.let { c.requestId to it } }
        }
        return Triple(TasksModel({ server }, scope, queue = queue), sync, outbox)
    }

    @Test fun `a tick made with no connection is kept, shown, and sent once when the connection returns`() = runBlocking {
        val server = FlakyTasks()
        val (model, sync, outbox) = rig(server)
        model.open("g1")
        model.toggle(task("t1"))
        assertEquals(1, outbox.pendingCount())
        sync.refreshPending()
        assertEquals(1, sync.state.value.pending)
        server.online = true
        val first = outbox.flush { sendTaskChange(server, it) }
        assertEquals(1, first.sent)
        assertEquals(TaskChange.Complete("t1", 4, true), server.applied.single().second)
        assertEquals(0, outbox.pendingCount())
    }

    @Test fun `a new task made offline waits, with its title shown as waiting`() = runBlocking {
        val server = FlakyTasks()
        val (model, sync, outbox) = rig(server)
        model.open("g1")
        model.addQuick("Buy stamps")
        assertEquals(listOf("Buy stamps"), model.state.value.waitingNew)
        assertEquals(1, outbox.pendingCount())
        server.online = true
        outbox.flush { sendTaskChange(server, it) }
        assertEquals(TaskChange.Create("Buy stamps", emptyList()), server.applied.single().second)
        sync.refreshPending()
        assertEquals(0, sync.state.value.pending)
    }

    @Test fun `a change the server refuses stays for review with its reason`() = runBlocking {
        val server = FlakyTasks(online = true, refuse = ShellProblem("The revision is old.", conflict = true))
        val outbox = Outbox(MemoryOutboxStorage())
        outbox.enqueue("task.complete", "g1", mapOf("done" to true), "t1", 2)
        val r = outbox.flush { sendTaskChange(server, it) }
        assertEquals(1, r.rejected)
        val row = outbox.list().single()
        assertEquals("rejected", row.command.state)
        assertTrue(row.command.reason!!.startsWith("Someone changed this first."))
    }

    @Test fun `waiting changes show on top of what the server sent`() {
        val list = listOf(task("t1"), task("t2", done = true))
        val out = TaskOverlay.apply(list, listOf(TaskChange.Complete("t1", 4, true), TaskChange.Complete("t2", 4, false)))
        assertEquals(listOf(Task.Status.done, Task.Status.`open`), out.map { it.status })
    }

    @Test fun `a lost connection keeps every change and stops`() = runBlocking {
        val server = FlakyTasks()
        val outbox = Outbox(MemoryOutboxStorage())
        outbox.enqueue("task.create", "g1", mapOf("title" to "A", "items" to emptyList<String>()))
        outbox.enqueue("task.create", "g1", mapOf("title" to "B", "items" to emptyList<String>()))
        val r = outbox.flush { sendTaskChange(server, it) }
        assertTrue(r.stoppedOffline)
        assertEquals(2, outbox.pendingCount())
    }

    @Test fun `a chore marked done offline waits and is sent once with its own change id`() = runBlocking {
        val sent = mutableListOf<Pair<String, String>>()
        val chores = object : org.famlogic.core.chores.ChoresBackend by org.famlogic.core.chores.NoChoresBackend {
            override suspend fun applyCompletion(groupId: String, occurrenceId: String, changeId: String) { sent += occurrenceId to changeId }
        }
        val outbox = Outbox(MemoryOutboxStorage())
        val id = outbox.enqueue(org.famlogic.core.chores.CHORE_COMPLETE, "g1", emptyMap(), "occ1", null)
        val r = outbox.flush { org.famlogic.core.chores.sendChoreCompletion(chores, it) }
        assertEquals(1, r.sent)
        assertEquals(listOf("occ1" to id), sent)
    }

    @Test fun `a chore the server refuses stays for review with the server's words`() = runBlocking {
        val chores = object : org.famlogic.core.chores.ChoresBackend by org.famlogic.core.chores.NoChoresBackend {
            override suspend fun applyCompletion(groupId: String, occurrenceId: String, changeId: String) { throw ShellProblem("You are not allowed to do this chore.") }
        }
        val outbox = Outbox(MemoryOutboxStorage())
        outbox.enqueue(org.famlogic.core.chores.CHORE_COMPLETE, "g1", emptyMap(), "occ1", null)
        outbox.flush { org.famlogic.core.chores.sendChoreCompletion(chores, it) }
        assertEquals("You are not allowed to do this chore.", outbox.list().single().command.reason)
    }
}

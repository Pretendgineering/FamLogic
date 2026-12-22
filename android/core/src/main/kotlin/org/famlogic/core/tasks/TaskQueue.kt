package org.famlogic.core.tasks

import org.famlogic.core.api.models.Task
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.sync.Command
import org.famlogic.core.sync.SendResult

/** What the tasks screens use to keep a change on the device while there is no connection, and to see what still waits. */
interface TaskQueue {
    val offline: Boolean
    /** Keeps [change] for sending later; the returned id is the change id the server will de-duplicate on. */
    fun add(groupId: String, change: TaskChange): String
    fun waiting(groupId: String): List<Pair<String, TaskChange>>
}

/** How a queued task change is stored in, and read back from, the offline queue. */
object TaskQueueCodec {
    const val CREATE = "task.create"
    const val COMPLETE = "task.complete"
    const val ITEM = "task.item"

    fun kind(c: TaskChange) = when (c) { is TaskChange.Create -> CREATE; is TaskChange.Complete -> COMPLETE; is TaskChange.Item -> ITEM }
    fun record(c: TaskChange): String? = when (c) { is TaskChange.Create -> null; is TaskChange.Complete -> c.taskId; is TaskChange.Item -> c.taskId }
    fun revision(c: TaskChange): Int? = when (c) { is TaskChange.Create -> null; is TaskChange.Complete -> c.revision; is TaskChange.Item -> c.revision }
    fun payload(c: TaskChange): Map<String, Any?> = when (c) {
        is TaskChange.Create -> mapOf("title" to c.title, "items" to c.items)
        is TaskChange.Complete -> mapOf("done" to c.done)
        is TaskChange.Item -> mapOf("itemId" to c.itemId, "done" to c.done)
    }

    fun read(c: Command): TaskChange? {
        return when (c.kind) {
            CREATE -> TaskChange.Create(c.payload["title"] as? String ?: return null, (c.payload["items"] as? List<*>)?.filterIsInstance<String>() ?: emptyList())
            COMPLETE -> TaskChange.Complete(c.recordId ?: return null, c.expectedRevision ?: return null, c.payload["done"] as? Boolean ?: return null)
            ITEM -> TaskChange.Item(c.recordId ?: return null, c.expectedRevision ?: return null, c.payload["itemId"] as? String ?: return null, c.payload["done"] as? Boolean ?: return null)
            else -> null
        }
    }
}

/** Sends one waiting task change. A lost connection keeps it; a refusal returns the server's plain reason. */
suspend fun sendTaskChange(b: TasksBackend, c: Command): SendResult {
    val change = TaskQueueCodec.read(c) ?: return SendResult.Refused("This change could not be read on this device.")
    return try {
        b.apply(c.groupId, change, c.requestId)
        SendResult.Ok
    } catch (p: ShellProblem) {
        when {
            p.offline || p.signedOut -> SendResult.Retry
            p.conflict -> SendResult.Refused("Someone changed this first. Open it and make the change again. (${p.message})")
            else -> SendResult.Refused(p.message ?: "The server did not accept this change.")
        }
    }
}

/** Shows what still waits on top of the list the server sent, so the screen matches what the person did. */
object TaskOverlay {
    fun apply(tasks: List<Task>, waiting: List<TaskChange>): List<Task> {
        var out = tasks
        for (w in waiting) out = when (w) {
            is TaskChange.Create -> out
            is TaskChange.Complete -> out.map { if (it.id == w.taskId) it.copy(status = if (w.done) Task.Status.done else Task.Status.`open`) else it }
            is TaskChange.Item -> out.map { t -> if (t.id == w.taskId) t.copy(items = t.items.map { i -> if (i.id == w.itemId) i.copy(done = w.done) else i }) else t }
        }
        return out
    }

    fun newTitles(waiting: List<TaskChange>) = waiting.filterIsInstance<TaskChange.Create>().map { it.title }
}

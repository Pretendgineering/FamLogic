package org.famlogic.core.chores

import org.famlogic.core.session.ShellProblem
import org.famlogic.core.sync.Command
import org.famlogic.core.sync.SendResult

/** Where a chore marked done waits when there is no connection, and which ones still wait. */
interface ChoreQueue {
    val offline: Boolean
    fun add(groupId: String, occurrenceId: String): String
    fun waiting(groupId: String): Set<String>
}

const val CHORE_COMPLETE = "chore.complete"

/** Sends one chore completion that waited on the device. A lost connection keeps it; a refusal returns the server's plain reason. */
suspend fun sendChoreCompletion(b: ChoresBackend, c: Command): SendResult {
    val id = c.recordId ?: return SendResult.Refused("This change could not be read on this device.")
    return try {
        b.applyCompletion(c.groupId, id, c.requestId)
        SendResult.Ok
    } catch (p: ShellProblem) {
        when {
            p.offline || p.signedOut -> SendResult.Retry
            else -> SendResult.Refused(p.message ?: "The server did not accept this change.")
        }
    }
}

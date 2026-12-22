package org.famlogic.core.tasks

import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.TaskWaiting
import org.junit.Assert.assertEquals
import org.junit.Test

class MineRulesTest {
    private fun t(id: String, assignees: List<String> = emptyList(), done: Boolean = false, priv: Boolean = false, owner: String = "m-2", blocked: Boolean = false) = Task(
        id = id, revision = 1, kind = Task.Kind.single, title = id, notes = "", priority = Task.Priority.normal,
        status = if (done) Task.Status.done else Task.Status.open, start = "", due = "", assignees = assignees, items = emptyList(),
        prerequisites = emptyList(), waiting = TaskWaiting(blocked, emptyList(), 0), owner = owner, `private` = priv,
        audience = TaskAudience(TaskAudience.Kind.everyone), completedAt = "", completedBy = "", history = emptyList(),
    )

    @Test fun `mine are open tasks for me or private to me and not waiting`() {
        val all = listOf(
            t("assigned", listOf("m-1")),
            t("someone else", listOf("m-3")),
            t("done", listOf("m-1"), done = true),
            t("private mine", priv = true, owner = "m-1"),
            t("private theirs", priv = true, owner = "m-3"),
            t("waiting", listOf("m-1"), blocked = true),
            t("unassigned"),
        )
        assertEquals(listOf("assigned", "private mine"), MineRules.mine(all, "m-1").map { it.id })
    }

    @Test fun `a tall tile lists four, a short one gives a count`() {
        assertEquals(4, MineRules.rows(2))
        assertEquals(1, MineRules.rows(1))
    }
}

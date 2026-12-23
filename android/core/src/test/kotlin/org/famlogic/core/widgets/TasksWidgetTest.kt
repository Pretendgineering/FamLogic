package org.famlogic.core.widgets

import java.time.Instant
import java.time.ZoneId
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.TaskWaiting
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TasksWidgetTest {
    private val zone = ZoneId.of("UTC")
    private val now = Instant.parse("2026-12-26T10:00:00Z")

    private fun task(title: String, due: String = "", who: List<String> = listOf("robin"), kind: Task.Kind = Task.Kind.single, status: Task.Status = Task.Status.`open`) = Task(
        id = title, revision = 1, kind = kind, title = title, notes = "", priority = Task.Priority.normal, status = status, start = "", due = due,
        assignees = who, items = emptyList(), prerequisites = emptyList(), waiting = TaskWaiting(false, emptyList(), 0), owner = "jules", `private` = false,
        audience = TaskAudience(TaskAudience.Kind.entries.first()), completedAt = "", completedBy = "", history = emptyList(),
    )

    @Test fun mineOnlyOpenOverdueFirstThenByDueThenNoDueLast() {
        val b = TasksWidget.body(
            listOf(
                task("Undated"), task("Later", "2026-12-28T15:00:00Z"), task("Late", "2026-12-25T09:00:00Z"),
                task("Soon", "2026-12-26T14:00:00Z", kind = Task.Kind.chore), task("Theirs", "2026-12-26T11:00:00Z", who = listOf("casey")),
                task("Done", "2026-12-26T11:00:00Z", status = Task.Status.done), task("Checklist", "2026-12-26T12:00:00Z", kind = Task.Kind.checklist),
            ),
            "robin", now, zone, hour24 = true, showTitles = true,
        ) as TasksBody.Lines
        assertEquals(listOf("Late", "Soon", "Later", "Undated"), b.lines.map { it.title })
        assertEquals(listOf("Overdue", "Today 14:00", "Mon 15:00", "No due time"), b.lines.map { it.dueText })
        assertEquals("Chore", b.lines[1].what)
    }

    @Test fun hidingTitlesKeepsOnlyWhatKindItIs() {
        val l = (TasksWidget.body(listOf(task("Call the clinic")), "robin", now, zone, false, showTitles = false) as TasksBody.Lines).lines.single()
        assertNull(l.title)
        assertEquals("Task", l.what)
    }

    @Test fun moreThanFiveSaysHowManyAreLeft() {
        val b = TasksWidget.body((1..8).map { task("T$it") }, "robin", now, zone, true, true) as TasksBody.Lines
        assertEquals(5, b.lines.size)
        assertEquals(3, b.more)
    }

    @Test fun nothingAssignedIsNothing() {
        assertEquals(TasksBody.Nothing, TasksWidget.body(listOf(task("Theirs", who = listOf("casey"))), "robin", now, zone, true, true))
        assertTrue(TasksWidget.empty(TasksBody.Offline).endsWith("try again."))
    }
}

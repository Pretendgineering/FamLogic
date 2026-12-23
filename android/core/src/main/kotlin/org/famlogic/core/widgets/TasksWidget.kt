package org.famlogic.core.widgets

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle
import java.util.Locale
import org.famlogic.core.api.models.Task

/** What a Tasks and chores widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface TasksBody {
    data object SignedOut : TasksBody
    data object NoGroup : TasksBody
    data object Offline : TasksBody
    /** The person may no longer see tasks in this group. */
    data object NoAccess : TasksBody
    data object Nothing : TasksBody
    data class Lines(val lines: List<TaskLine>, val more: Int = 0) : TasksBody
}

/** One open task or chore. [title] is null when the widget is set to hide titles; [what] then says Task or Chore. */
data class TaskLine(val dueText: String, val title: String?, val what: String)

object TasksWidget {
    const val MAX_LINES = 5

    fun empty(body: TasksBody) = when (body) {
        TasksBody.SignedOut -> "Sign in to FamLogic to see your tasks."
        TasksBody.NoGroup -> "Open FamLogic and choose a group."
        TasksBody.Offline -> "Cannot reach the server. Check the connection and try again."
        TasksBody.NoAccess -> "You can no longer see tasks in this group."
        TasksBody.Nothing -> "Nothing to do right now."
        is TasksBody.Lines -> ""
    }

    /**
     * The open tasks and chores assigned to [me], overdue first, then by due time, those with no due time last. A task
     * that is done, or that someone else holds, is never listed. With [showTitles] off, only whether it is a task or a chore.
     */
    fun body(tasks: List<Task>, me: String, now: Instant, zone: ZoneId, hour24: Boolean, showTitles: Boolean, max: Int = MAX_LINES): TasksBody {
        val mine = tasks
            .filter { it.status == Task.Status.`open` && me in it.assignees && (it.kind == Task.Kind.single || it.kind == Task.Kind.chore) }
            .sortedWith(compareBy({ due(it) == null }, { due(it) }, { it.title }))
        if (mine.isEmpty()) return TasksBody.Nothing
        val lines = mine.take(max).map {
            TaskLine(dueText(due(it), now, zone, hour24), if (showTitles) it.title.ifBlank { "Task" } else null, if (it.kind == Task.Kind.chore) "Chore" else "Task")
        }
        return TasksBody.Lines(lines, mine.size - lines.size)
    }

    private fun due(t: Task): Instant? = if (t.due.isEmpty()) null else runCatching { Instant.parse(t.due) }.getOrNull()

    fun dueText(due: Instant?, now: Instant, zone: ZoneId, hour24: Boolean): String {
        if (due == null) return "No due time"
        if (due.isBefore(now)) return "Overdue"
        val at = due.atZone(zone)
        val today = now.atZone(zone).toLocalDate()
        val day = at.toLocalDate()
        val word = when (day) {
            today -> "Today"
            today.plusDays(1) -> "Tomorrow"
            else -> if (day.isBefore(today.plusDays(7))) day.dayOfWeek.getDisplayName(TextStyle.SHORT, Locale.ENGLISH)
            else day.dayOfMonth.toString() + " " + day.month.getDisplayName(TextStyle.SHORT, Locale.ENGLISH)
        }
        return "$word " + at.format(DateTimeFormatter.ofPattern(if (hour24) "HH:mm" else "h:mm a", Locale.ENGLISH))
    }
}

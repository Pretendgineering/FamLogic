package org.famlogic.core.widgets

import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.routines.RoutineBook

/** What a Routines widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface RoutinesBody {
    data object SignedOut : RoutinesBody
    data object NoGroup : RoutinesBody
    data object Offline : RoutinesBody
    data object NoAccess : RoutinesBody
    data object Nothing : RoutinesBody
    data class Lines(val lines: List<RoutineLine>, val more: Int = 0) : RoutinesBody
}

/** One routine under way ([progress] says how far) or ready to start ([progress] empty). [title] is null when titles are hidden. */
data class RoutineLine(val title: String?, val progress: String)

object RoutinesWidget {
    const val MAX_LINES = 4

    fun empty(body: RoutinesBody) = when (body) {
        RoutinesBody.SignedOut -> "Sign in to FamLogic to see your routines."
        RoutinesBody.NoGroup -> "Open FamLogic and choose a group."
        RoutinesBody.Offline -> "Cannot reach the server. Check the connection and try again."
        RoutinesBody.NoAccess -> "You can no longer see routines in this group."
        RoutinesBody.Nothing -> "No routines right now."
        is RoutinesBody.Lines -> ""
    }

    /**
     * Routines under way for this person first (how many steps are done), then the routines they may start now. A routine
     * kept only for reference is never listed. With [showTitles] off the widget says only how far each one is.
     */
    fun body(book: RoutineBook, showTitles: Boolean, max: Int = MAX_LINES): RoutinesBody {
        val under = book.runs.filter { it.closedAt == null && !it.complete }
        val ready = book.bank.filter { it.kind == Routine.Kind.routine && !it.retired && under.none { r -> r.routineId == it.id } }
        val all = under.map { RoutineLine(name(it.title, showTitles), progress(it)) } + ready.map { RoutineLine(name(it.title, showTitles), "") }
        if (all.isEmpty()) return RoutinesBody.Nothing
        return RoutinesBody.Lines(all.take(max), all.size - all.take(max).size)
    }

    private fun name(title: String, show: Boolean) = if (show) title.ifBlank { "Routine" } else null

    fun progress(run: RoutineRun): String {
        val done = run.steps.count { it.doneAt != null }
        return "$done of ${run.steps.size} steps"
    }

    /** What a line says: the title, then how far it is, or ready to start. */
    fun words(line: RoutineLine) = (line.title ?: "Routine") + "  " + line.progress.ifEmpty { "ready to start" }
}

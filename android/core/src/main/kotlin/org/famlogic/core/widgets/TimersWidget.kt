package org.famlogic.core.widgets

import java.time.Instant
import org.famlogic.core.api.models.Timer
import org.famlogic.core.timers.TimerClock

/** What a Timers widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface TimersBody {
    data object SignedOut : TimersBody
    data object NoGroup : TimersBody
    data object Offline : TimersBody
    data object NoAccess : TimersBody
    data object Nothing : TimersBody
    data class Lines(val lines: List<TimerLine>, val more: Int = 0) : TimersBody
}

/**
 * One timer under way. A running one carries [endsAtMs] (a wall-clock instant in milliseconds) so the widget can count
 * down on its own between updates; a paused one carries only the time left. [name] is null when names are hidden.
 */
data class TimerLine(val name: String?, val running: Boolean, val endsAtMs: Long, val leftSecs: Int)

object TimersWidget {
    const val MAX_LINES = 3

    fun empty(body: TimersBody) = when (body) {
        TimersBody.SignedOut -> "Sign in to FamLogic to see your timers."
        TimersBody.NoGroup -> "Open FamLogic and choose a group."
        TimersBody.Offline -> "Cannot reach the server. Check the connection and try again."
        TimersBody.NoAccess -> "You can no longer see timers in this group."
        TimersBody.Nothing -> "No timers running."
        is TimersBody.Lines -> ""
    }

    /** Countdown timers that are running or paused, the one ending soonest first. Stopwatches, finished and cancelled ones are never listed. */
    fun body(timers: List<Timer>, now: Instant, showNames: Boolean, max: Int = MAX_LINES): TimersBody {
        val active = timers.filter { it.kind == Timer.Kind.timer && (it.state == Timer.State.running || it.state == Timer.State.paused) }
            .sortedBy { TimerClock.secsLeft(it, now) }
        if (active.isEmpty()) return TimersBody.Nothing
        val shown = active.take(max).map {
            val left = TimerClock.secsLeft(it, now)
            TimerLine(if (showNames) it.name.ifBlank { "Timer" } else null, it.state == Timer.State.running, now.toEpochMilli() + (left * 1000).toLong(), Math.round(left).toInt())
        }
        return TimersBody.Lines(shown, active.size - shown.size)
    }

    /** The words for a paused line (a running line counts down itself). */
    fun paused(line: TimerLine) = "Paused, " + TimerClock.clock(line.leftSecs.toDouble()) + " left"
}

package org.famlogic.core.widgets

import org.famlogic.core.api.models.TimelineNow
import org.famlogic.core.timelines.TimelineWords

/** What a Daily Timeline widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface TimelineBody {
    data object SignedOut : TimelineBody
    data object NoGroup : TimelineBody
    data object Offline : TimelineBody
    data object NoAccess : TimelineBody
    /** No timeline applies to this person today. */
    data object Nothing : TimelineBody
    /** [now] and [next] are plain lines; with labels hidden they say only that something is planned and when. */
    data class Day(val now: String, val next: String?) : TimelineBody
}

object TimelineWidget {
    fun empty(body: TimelineBody) = when (body) {
        TimelineBody.SignedOut -> "Sign in to FamLogic to see your day."
        TimelineBody.NoGroup -> "Open FamLogic and choose a group."
        TimelineBody.Offline -> "Cannot reach the server. Check the connection and try again."
        TimelineBody.NoAccess -> "You can no longer see this timeline."
        TimelineBody.Nothing -> "No timeline for today."
        is TimelineBody.Day -> ""
    }

    /** What is happening now and what comes next, from the person's own timeline. With [showLabels] off, only that a block is on and when the next one starts. */
    fun body(now: TimelineNow?, showLabels: Boolean): TimelineBody {
        if (now == null || now.timelineId == null) return TimelineBody.Nothing
        val nextAt = now.next?.let { TimelineWords.hhmm(it.start) }
        return if (showLabels) {
            TimelineBody.Day(
                if (now.current != null) "Now: ${now.current.label}" else "Nothing is planned right now.",
                now.next?.let { "Next: ${it.label} at $nextAt" },
            )
        } else {
            TimelineBody.Day(
                if (now.current != null) "Something is planned now." else "Nothing is planned right now.",
                nextAt?.let { "Next one at $it" },
            )
        }
    }
}

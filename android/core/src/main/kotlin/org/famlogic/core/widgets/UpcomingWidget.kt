package org.famlogic.core.widgets

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle
import java.util.Locale
import org.famlogic.core.api.models.CalendarOccurrence

/** What an Upcoming events widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface UpcomingBody {
    /** No sign-in, or the sign-in no longer works. Nothing from the calendar is kept or shown. */
    data object SignedOut : UpcomingBody
    /** The person has no group chosen yet. */
    data object NoGroup : UpcomingBody
    /** The server could not be reached. */
    data object Offline : UpcomingBody
    /** The person may no longer see the calendar. */
    data object NoAccess : UpcomingBody
    data object Nothing : UpcomingBody
    data class Lines(val lines: List<UpcomingLine>) : UpcomingBody
}

/** One event on the widget. [title] is null when the widget is set to hide titles. */
data class UpcomingLine(val whenText: String, val title: String?)

object UpcomingWidget {
    const val MAX_LINES = 5
    const val LOOK_AHEAD_DAYS = 14L

    fun empty(body: UpcomingBody) = when (body) {
        UpcomingBody.SignedOut -> "Sign in to FamLogic to see your events."
        UpcomingBody.NoGroup -> "Open FamLogic and choose a group."
        UpcomingBody.Offline -> "Cannot reach the server. Check the connection and try again."
        UpcomingBody.NoAccess -> "You can no longer see this calendar."
        UpcomingBody.Nothing -> "No events coming up."
        is UpcomingBody.Lines -> ""
    }

    /**
     * The next events, soonest first, as short lines. A derived entry (a birthday the person cannot edit) is kept
     * like any other; an event that has already ended is dropped. With [showTitles] off, only when each event is.
     */
    fun lines(occurrences: List<CalendarOccurrence>, now: OffsetDateTime, zone: ZoneId, hour24: Boolean, showTitles: Boolean, max: Int = MAX_LINES): List<UpcomingLine> =
        occurrences.filter { it.end.isAfter(now) }
            .sortedBy { it.start }
            .take(max)
            .map { UpcomingLine(whenText(it, now, zone, hour24), if (showTitles) it.title.ifBlank { "Event" } else null) }

    fun whenText(o: CalendarOccurrence, now: OffsetDateTime, zone: ZoneId, hour24: Boolean): String {
        val start = o.start.atZoneSameInstant(zone)
        val today = now.atZoneSameInstant(zone).toLocalDate()
        val day = start.toLocalDate()
        val dayWord = when (day) {
            today -> "Today"
            today.plusDays(1) -> "Tomorrow"
            else -> if (day.isBefore(today.plusDays(7))) day.dayOfWeek.getDisplayName(TextStyle.SHORT, Locale.ENGLISH)
            else day.dayOfMonth.toString() + " " + day.month.getDisplayName(TextStyle.SHORT, Locale.ENGLISH)
        }
        if (o.allDay) return dayWord
        val time = start.format(DateTimeFormatter.ofPattern(if (hour24) "HH:mm" else "h:mm a", Locale.ENGLISH))
        return "$dayWord $time"
    }

}

package org.famlogic.core.calendar

import java.time.LocalDate
import java.time.ZoneId
import org.famlogic.core.api.models.CalendarHint

/** Advice about clashes (06Q), worded for the calendar. Hints are advice: they never block or change anything. Same sentences as web/src/calendar/hints.ts. */
object CalendarHintWords {
    private fun leg(h: CalendarHint) = if (h.leg == CalendarHint.Leg.pickup) "pickup" else "drop-off"

    /** One plain sentence for a hint; [nameOf] turns a membership id into a name and [me] into "You". */
    fun text(h: CalendarHint, nameOf: (String) -> String, me: String): String {
        val who = h.member?.let { if (it == me) "You" else nameOf(it) } ?: "Someone"
        val you = who == "You"
        return when (h.kind) {
            CalendarHint.Kind.ride_open -> "${h.title}: nobody is driving the ${leg(h)} yet"
            CalendarHint.Kind.ride_asked -> "${h.title}: ${if (you) "you have" else "$who has"} been asked to drive the ${leg(h)} and ${if (you) "have" else "has"} not answered"
            CalendarHint.Kind.driver_clash -> "${h.title}: $who ${if (you) "are" else "is"} driving the ${leg(h)} close to a drive for ${h.other ?: "another event"}"
            CalendarHint.Kind.driver_busy -> "${h.title}: $who ${if (you) "are" else "is"} driving the ${leg(h)} while ${if (you) "you are" else "they are"} at ${h.other ?: "another event"}"
            CalendarHint.Kind.routine_clash -> "${h.title}: ${h.other ?: "a routine"} is due while ${if (you) "you are" else "$who is"} there"
        }
    }

    /** Hints that fall on a day in the viewer's zone, in time order. */
    fun on(hints: List<CalendarHint>, day: LocalDate, viewer: ZoneId) =
        hints.filter { it.start.atZoneSameInstant(viewer).toLocalDate() == day }.sortedBy { it.start }
}

package org.famlogic.core.tasks

import java.time.DayOfWeek
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.OffsetDateTime
import org.famlogic.core.api.models.ReminderSnooze
import org.famlogic.core.api.models.Task

/**
 * Snooze shortcuts, the same as the web (web/src/snooze/shortcuts.ts, Proposed times): evening is 18:00, the next morning and a week's
 * start are 08:00, the weekend is Saturday 09:00, all in the person's own time zone. Each person keeps their own list in the setting
 * `snooze.shortcuts`, a comma-separated list of the ids below.
 */
object SnoozeShortcuts {
    class Shortcut(val id: String, val label: String, val at: (ZonedDateTime) -> ZonedDateTime)

    const val KEY = "snooze.shortcuts"
    const val DEFAULT = "in1h,evening,tomorrow,weekend"

    private fun ZonedDateTime.atHour(h: Int) = withHour(h).withMinute(0).withSecond(0).withNano(0)
    /** The next given weekday (0 is Sunday, as on the web) at [h], never today. */
    private fun next(now: ZonedDateTime, day: Int, h: Int): ZonedDateTime {
        val gap = ((day - now.dayOfWeek.value % 7 + 7) % 7).let { if (it == 0) 7 else it }
        return now.plusDays(gap.toLong()).atHour(h)
    }

    val ALL: List<Shortcut> = listOf(
        Shortcut("in1h", "In an hour") { it.plusHours(1) },
        Shortcut("in3h", "In three hours") { it.plusHours(3) },
        Shortcut("evening", "This evening") { n -> if (n < n.atHour(18)) n.atHour(18) else n.plusDays(1).atHour(18) },
        Shortcut("tomorrow", "Tomorrow morning") { it.plusDays(1).atHour(8) },
        Shortcut("weekend", "This weekend") { n ->
            when {
                n.dayOfWeek == DayOfWeek.SATURDAY && n < n.atHour(9) -> n.atHour(9)
                n.dayOfWeek == DayOfWeek.SUNDAY -> n.plusDays(6).atHour(9)
                else -> next(n, 6, 9)
            }
        },
        Shortcut("nextweek", "Next week") { next(it, 1, 8) },
    )

    /** The person's list, in their order. Unknown ids are dropped; an empty result falls back to the usual four. */
    fun chosen(value: String?): List<Shortcut> {
        val out = mutableListOf<Shortcut>()
        for (id in (value ?: DEFAULT).split(',').map { it.trim() }) {
            val s = ALL.firstOrNull { it.id == id }
            if (s != null && s !in out) out += s
        }
        return if (out.isEmpty()) chosen(DEFAULT) else out
    }

    fun toValue(list: List<Shortcut>) = list.joinToString(",") { it.id }
}

/** The Snooze panel for one task: my waiting snoozes for it, my shortcut list, and a custom time. */
data class SnoozeState(
    val task: Task,
    val loaded: Boolean = false,
    val mine: List<ReminderSnooze> = emptyList(),
    /** The saved shortcut setting, null when the person never chose. */
    val value: String? = null,
    val custom: String = "",
    /** My saved places, as id and name, and the one chosen to snooze until I get there. */
    val places: List<Pair<String, String>> = emptyList(),
    val placeId: String = "",
    val editing: Boolean = false,
    val picked: List<String> = emptyList(),
    val busy: Boolean = false,
    val error: String = "",
) {
    val list: List<SnoozeShortcuts.Shortcut> get() = SnoozeShortcuts.chosen(value)
}

object SnoozeWords {
    const val ABOUT = "Only your own reminder moves. The due date and everyone else's reminders stay as they are."
    fun until(wakeAt: OffsetDateTime, zone: ZoneId): String =
        "Snoozed until " + wakeAt.atZoneSameInstant(zone).format(DateTimeFormatter.ofPattern("EEE d MMM, h:mm a"))

    /** A snooze that waits for me to arrive somewhere; it still comes back at its time if I have not. */
    fun untilArrival(place: String, wakeAt: OffsetDateTime, zone: ZoneId): String =
        "Comes back when you get to $place, or " + wakeAt.atZoneSameInstant(zone).format(DateTimeFormatter.ofPattern("EEE d MMM, h:mm a")) + " if you have not. It needs your location to be shared."
    const val NO_PLACE = "that place"
}

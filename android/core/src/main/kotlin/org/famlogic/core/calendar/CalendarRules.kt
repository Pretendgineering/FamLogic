package org.famlogic.core.calendar

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter

/** The repeat choices the editor offers, as RFC 5545 rules. Weekly, monthly and yearly follow the start date. */
enum class Repeat(val id: String, val label: String, val rule: String) {
    None("none", "Does not repeat", ""),
    Daily("daily", "Every day", "FREQ=DAILY"),
    Weekly("weekly", "Every week", "FREQ=WEEKLY"),
    Weekdays("weekdays", "Every weekday", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"),
    Monthly("monthly", "Every month", "FREQ=MONTHLY"),
    Yearly("yearly", "Every year", "FREQ=YEARLY");
}

/** What the repeat picker shows: one of the choices, or a rule set elsewhere (kept as it is, never lost). */
sealed interface RepeatChoice {
    val label: String
    val rule: String
    data class Preset(val repeat: Repeat) : RepeatChoice {
        override val label get() = repeat.label
        override val rule get() = repeat.rule
    }
    data class Custom(override val rule: String) : RepeatChoice {
        override val label get() = "A custom repeat ($rule)"
    }

    companion object {
        fun of(rule: String): RepeatChoice = Repeat.entries.firstOrNull { it.rule == rule }?.let(::Preset) ?: if (rule.isEmpty()) Preset(Repeat.None) else Custom(rule)
    }
}

/** The reminder times offered, as minutes before the event starts. */
val reminderChoices = listOf(
    0 to "When it starts", 5 to "5 minutes before", 15 to "15 minutes before", 30 to "30 minutes before",
    60 to "1 hour before", 1440 to "1 day before", 10080 to "1 week before",
)

/** A stored reminder that is not one of the choices, in words, so it is never hidden or lost. */
fun reminderLabel(minutes: Int): String = reminderChoices.firstOrNull { it.first == minutes }?.second ?: when {
    minutes % 1440 == 0 -> "${minutes / 1440} days before"
    minutes % 60 == 0 -> "${minutes / 60} hours before"
    else -> "$minutes minutes before"
}

/** Every reminder to show: the choices, and any stored one that is not among them, sorted. */
fun reminderOptions(stored: List<Int>): List<Int> = (reminderChoices.map { it.first } + stored).distinct().sorted()

fun toggleReminder(list: List<Int>, minutes: Int, on: Boolean): List<Int> = (list.filter { it != minutes } + if (on) listOf(minutes) else emptyList()).sorted()

/**
 * The form holds times as typed text: "2026-12-24 18:00" for a timed event and "2026-12-24" for an all-day one.
 * The server stores wall-clock times in the event's own zone: "2026-12-24T18:00:00" and "2026-12-24".
 */
object WallTime {
    private val dateTime = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")
    private val wallTime = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss")

    /** A stored wall-clock value to what the form shows. */
    fun toInput(wall: String, allDay: Boolean): String = if (allDay) wall.take(10) else wall.take(16).replace('T', ' ')

    /** Typed text back to the stored form; null when it is not a real date or time. */
    fun fromInput(v: String, allDay: Boolean): String? {
        val t = v.trim()
        if (t.isEmpty()) return ""
        return runCatching {
            if (allDay) LocalDate.parse(t).toString() else wallTime.format(LocalDateTime.parse(t.replace('T', ' ').take(16), dateTime))
        }.getOrNull()
    }

    fun parse(v: String, allDay: Boolean): LocalDateTime? = runCatching {
        if (allDay) LocalDate.parse(v.trim()).atStartOfDay() else LocalDateTime.parse(v.trim().replace('T', ' ').take(16), dateTime)
    }.getOrNull()

    fun format(t: LocalDateTime, allDay: Boolean): String = if (allDay) t.toLocalDate().toString() else dateTime.format(t)

    /** An hour after a start, for a default end. */
    fun plusHour(v: String, allDay: Boolean): String = if (allDay) v else parse(v, false)?.plusHours(1)?.let { format(it, false) } ?: ""
}

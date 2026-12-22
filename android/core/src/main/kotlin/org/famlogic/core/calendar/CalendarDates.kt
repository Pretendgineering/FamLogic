package org.famlogic.core.calendar

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.time.temporal.ChronoUnit
import java.time.temporal.TemporalAdjusters
import java.util.Locale
import org.famlogic.core.api.models.CalendarOccurrence

enum class CalView(val id: String, val label: String) {
    Month("month", "Month"), Week("week", "Week"), Day("day", "Day"), Agenda("agenda", "Agenda");

    companion object {
        fun of(id: String?) = entries.firstOrNull { it.id == id } ?: Month
    }
}

data class Cell(val day: LocalDate, val inMonth: Boolean)

/**
 * Date arithmetic for the calendar screens, matching the web (web/src/calendar/dates.ts). Days are calendar dates,
 * never 24-hour steps, so a daylight-saving change cannot shift one. Timed events are placed by the viewer's own
 * clock; all-day events by the date in the event's own zone.
 */
object CalDates {
    fun weekStart(day: LocalDate, firstDay: DayOfWeek): LocalDate = day.with(TemporalAdjusters.previousOrSame(firstDay))

    /** Six weeks covering the month of [day], so the grid keeps one height. */
    fun monthGrid(day: LocalDate, firstDay: DayOfWeek): List<Cell> {
        val start = weekStart(day.withDayOfMonth(1), firstDay)
        return List(42) { i -> start.plusDays(i.toLong()).let { Cell(it, it.month == day.month) } }
    }

    fun weekDays(day: LocalDate, firstDay: DayOfWeek): List<LocalDate> = weekStart(day, firstDay).let { s -> List(7) { s.plusDays(it.toLong()) } }

    /** The days a view shows: the first day, and the day after the last. */
    fun range(view: CalView, day: LocalDate, firstDay: DayOfWeek): Pair<LocalDate, LocalDate> = when (view) {
        CalView.Month -> monthGrid(day, firstDay).let { it.first().day to it.last().day.plusDays(1) }
        CalView.Week -> weekDays(day, firstDay).let { it.first() to it.last().plusDays(1) }
        CalView.Day -> day to day.plusDays(1)
        CalView.Agenda -> day to day.plusDays(31)
    }

    fun move(view: CalView, day: LocalDate, dir: Int): LocalDate = when (view) {
        CalView.Month -> day.plusMonths(dir.toLong())
        CalView.Week -> day.plusDays(7L * dir)
        CalView.Day -> day.plusDays(dir.toLong())
        CalView.Agenda -> day.plusDays(31L * dir)
    }

    /** Local midnight at the start of a day, as the instant the server expects. */
    fun midnight(day: LocalDate, zone: ZoneId): OffsetDateTime = day.atStartOfDay(zone).toOffsetDateTime()

    /** The days an occurrence covers. */
    fun daysOf(o: CalendarOccurrence, viewer: ZoneId): List<LocalDate> {
        if (o.allDay) {
            val zone = runCatching { ZoneId.of(o.zone) }.getOrDefault(ZoneId.of("UTC"))
            val first = o.start.atZoneSameInstant(zone).toLocalDate()
            val n = maxOf(1L, ChronoUnit.DAYS.between(first, o.end.atZoneSameInstant(zone).toLocalDate()))
            return List(n.toInt()) { first.plusDays(it.toLong()) }
        }
        val first = o.start.atZoneSameInstant(viewer).toLocalDate()
        // An event that ends exactly at midnight does not spill into the next day.
        val lastMoment = if (o.end.isAfter(o.start)) o.end.minusNanos(1_000_000) else o.end
        val n = ChronoUnit.DAYS.between(first, lastMoment.atZoneSameInstant(viewer).toLocalDate()) + 1
        return List(maxOf(1L, n).toInt()) { first.plusDays(it.toLong()) }
    }

    /** Occurrences grouped by the day they show on: all-day first, then by start. */
    fun byDay(list: List<CalendarOccurrence>, viewer: ZoneId): Map<LocalDate, List<CalendarOccurrence>> {
        val out = HashMap<LocalDate, MutableList<CalendarOccurrence>>()
        for (o in list) for (d in daysOf(o, viewer)) out.getOrPut(d) { mutableListOf() }.add(o)
        val order = compareBy<CalendarOccurrence>({ !it.allDay }, { it.start.toInstant() }, { it.eventId })
        return out.mapValues { (_, l) -> l.sortedWith(order) }
    }

    fun time(at: OffsetDateTime, viewer: ZoneId, locale: Locale = Locale.getDefault()): String =
        DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale).format(at.atZoneSameInstant(viewer))

    fun dayLabel(day: LocalDate, locale: Locale = Locale.getDefault()): String = DateTimeFormatter.ofPattern("EEEE d MMMM", locale).format(day)
    fun shortDay(day: LocalDate, locale: Locale = Locale.getDefault()): String = DateTimeFormatter.ofPattern("EEE", locale).format(day)
    fun monthLabel(day: LocalDate, locale: Locale = Locale.getDefault()): String = DateTimeFormatter.ofPattern("MMMM yyyy", locale).format(day)

    /** The heading for what a view shows. */
    fun title(view: CalView, day: LocalDate, firstDay: DayOfWeek, locale: Locale = Locale.getDefault()): String = when (view) {
        CalView.Month -> monthLabel(day, locale)
        CalView.Day -> dayLabel(day, locale)
        else -> range(view, day, firstDay).let { (a, b) ->
            val short = DateTimeFormatter.ofPattern("d MMM", locale)
            "${short.format(a)} to ${DateTimeFormatter.ofPattern("d MMM yyyy", locale).format(b.minusDays(1))}"
        }
    }
}

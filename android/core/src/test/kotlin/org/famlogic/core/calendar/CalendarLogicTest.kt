package org.famlogic.core.calendar

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.util.Locale
import org.famlogic.core.api.models.CalendarOccurrence
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

private fun occ(id: String, start: String, end: String, allDay: Boolean, zone: String = "UTC") = CalendarOccurrence(
    eventId = id, calendarId = "c", occurrenceKey = "k", title = "t", notes = "", location = "", zone = zone,
    start = OffsetDateTime.parse(start), end = OffsetDateTime.parse(end), allDay = allDay, recurring = false, moved = false,
)

/** The same cases as the web's dates and rules tests, so both clients agree. */
class CalendarLogicTest {
    private val utc = ZoneId.of("UTC")
    private fun d(s: String) = LocalDate.parse(s)

    @Test fun `adds days and months as calendar dates`() {
        assertEquals(d("2026-03-09"), d("2026-03-08").plusDays(1))
        assertEquals(d("2026-02-28"), CalDates.move(CalView.Month, d("2026-01-31"), 1))
        assertEquals(d("2028-02-29"), CalDates.move(CalView.Month, d("2028-01-31"), 1))
        assertEquals(d("2025-11-15"), CalDates.move(CalView.Month, d("2026-01-15"), -2))
    }

    @Test fun `finds the start of the week for either first day`() {
        assertEquals(d("2026-12-21"), CalDates.weekStart(d("2026-12-23"), DayOfWeek.MONDAY))
        assertEquals(d("2026-12-20"), CalDates.weekStart(d("2026-12-23"), DayOfWeek.SUNDAY))
        assertEquals(7, CalDates.weekDays(d("2026-12-23"), DayOfWeek.MONDAY).size)
        assertEquals(d("2026-12-21"), CalDates.weekStart(d("2026-12-21"), DayOfWeek.MONDAY))
    }

    @Test fun `lays a month out as six whole weeks`() {
        val g = CalDates.monthGrid(d("2026-12-15"), DayOfWeek.MONDAY)
        assertEquals(42, g.size)
        assertEquals(d("2026-11-30"), g[0].day)
        assertEquals(31, g.count { it.inMonth })
        assertEquals(d("2026-11-30") to d("2027-01-11"), CalDates.range(CalView.Month, d("2026-12-15"), DayOfWeek.MONDAY))
    }

    @Test fun `places an all-day event by its own zone and spans its days`() {
        // 24 to 27 December in Auckland (UTC+13): the instants are the evening before in UTC.
        val o = occ("a", "2026-12-23T11:00:00Z", "2026-12-27T11:00:00Z", true, "Pacific/Auckland")
        assertEquals(listOf("2026-12-24", "2026-12-25", "2026-12-26", "2026-12-27").map(::d), CalDates.daysOf(o, utc))
        assertEquals(listOf(d("2026-12-24")), CalDates.daysOf(occ("b", "2026-12-24T00:00:00Z", "2026-12-25T00:00:00Z", true), utc))
    }

    @Test fun `a timed event ending at midnight does not spill into the next day`() {
        assertEquals(listOf(d("2026-12-24")), CalDates.daysOf(occ("a", "2026-12-24T22:00:00Z", "2026-12-25T00:00:00Z", false), utc))
        assertEquals(listOf(d("2026-12-24"), d("2026-12-25")), CalDates.daysOf(occ("a", "2026-12-24T22:00:00Z", "2026-12-25T01:00:00Z", false), utc))
    }

    @Test fun `timed events are placed by the viewer's clock`() {
        // 23:30 UTC on the 24th is already the 25th in Auckland.
        val o = occ("a", "2026-12-24T23:30:00Z", "2026-12-25T00:00:00Z", false)
        assertEquals(listOf(d("2026-12-25")), CalDates.daysOf(o, ZoneId.of("Pacific/Auckland")))
    }

    @Test fun `sorts a day with all-day events first`() {
        val m = CalDates.byDay(
            listOf(
                occ("b", "2026-12-24T09:00:00Z", "2026-12-24T10:00:00Z", false),
                occ("a", "2026-12-24T00:00:00Z", "2026-12-25T00:00:00Z", true),
                occ("c", "2026-12-24T08:00:00Z", "2026-12-24T08:30:00Z", false),
            ),
            utc,
        )
        assertEquals(listOf("a", "c", "b"), m[d("2026-12-24")]!!.map { it.eventId })
    }

    @Test fun `titles and times read the same on every device`() {
        val us = Locale.US
        assertEquals("December 2026", CalDates.title(CalView.Month, d("2026-12-15"), DayOfWeek.MONDAY, us))
        assertEquals("Wednesday 23 December", CalDates.title(CalView.Day, d("2026-12-23"), DayOfWeek.MONDAY, us))
        assertEquals("21 Dec to 27 Dec 2026", CalDates.title(CalView.Week, d("2026-12-23"), DayOfWeek.MONDAY, us))
    }

    @Test fun `maps repeat choices to rules and back`() {
        assertEquals("FREQ=WEEKLY", Repeat.Weekly.rule)
        assertEquals(RepeatChoice.Preset(Repeat.Weekdays), RepeatChoice.of("FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"))
        assertEquals(RepeatChoice.Preset(Repeat.None), RepeatChoice.of(""))
        val custom = RepeatChoice.of("FREQ=MONTHLY;BYDAY=2SA")
        assertEquals(RepeatChoice.Custom("FREQ=MONTHLY;BYDAY=2SA"), custom)
        assertEquals("FREQ=MONTHLY;BYDAY=2SA", custom.rule)
    }

    @Test fun `keeps wall-clock times as typed`() {
        assertEquals("2026-12-25 09:00", WallTime.toInput("2026-12-25T09:00:00", false))
        assertEquals("2026-12-25", WallTime.toInput("2026-12-25", true))
        assertEquals("2026-12-25T09:00:00", WallTime.fromInput("2026-12-25 09:00", false))
        assertEquals("2026-12-25T09:00:00", WallTime.fromInput("2026-12-25T09:00", false))
        assertEquals("", WallTime.fromInput("", false))
        assertNull(WallTime.fromInput("tomorrow", false))
        assertNull(WallTime.fromInput("2026-02-30", true))
    }

    @Test fun `defaults the end an hour after the start across midnight`() {
        assertEquals("2026-12-26 00:30", WallTime.plusHour("2026-12-25 23:30", false))
        assertEquals("2026-12-25", WallTime.plusHour("2026-12-25", true))
    }

    @Test fun `keeps reminders sorted and without repeats`() {
        assertEquals(listOf(15, 60), toggleReminder(listOf(60), 15, true))
        assertEquals(listOf(15, 60), toggleReminder(listOf(15, 60), 15, true))
        assertEquals(listOf(15), toggleReminder(listOf(15, 60), 60, false))
    }

    @Test fun `names a stored reminder that is not a preset in words`() {
        assertEquals("15 minutes before", reminderLabel(15))
        assertEquals("2 days before", reminderLabel(2880))
        assertEquals("2 hours before", reminderLabel(120))
        assertEquals("7 minutes before", reminderLabel(7))
        assertEquals(listOf(0, 5, 7, 15, 30, 60, 1440, 10080), reminderOptions(listOf(7)))
    }
}

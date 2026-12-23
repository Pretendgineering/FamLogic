package org.famlogic.core.widgets

import java.time.OffsetDateTime
import java.time.ZoneId
import org.famlogic.core.api.models.CalendarOccurrence
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class UpcomingWidgetTest {
    private val zone = ZoneId.of("UTC")
    private val now = OffsetDateTime.parse("2026-12-26T10:00:00Z")

    private fun occ(title: String, start: String, end: String = start.replace("T1", "T2"), allDay: Boolean = false, key: String = title) = CalendarOccurrence(
        eventId = key, calendarId = "c1", occurrenceKey = key, title = title, notes = "", location = "", zone = "UTC",
        start = OffsetDateTime.parse(start), end = OffsetDateTime.parse(end), allDay = allDay, recurring = false, moved = false,
    )

    @Test fun soonestFirstAtMostFiveAndEndedOnesDropped() {
        val list = listOf(
            occ("Later", "2026-12-28T15:00:00Z", "2026-12-28T16:00:00Z"),
            occ("Done", "2026-12-26T08:00:00Z", "2026-12-26T09:00:00Z"),
            occ("Soon", "2026-12-26T14:00:00Z", "2026-12-26T15:00:00Z"),
            occ("Tomorrow", "2026-12-27T09:00:00Z", "2026-12-27T10:00:00Z"),
            occ("A", "2026-12-29T09:00:00Z", "2026-12-29T10:00:00Z"),
            occ("B", "2026-12-30T09:00:00Z", "2026-12-30T10:00:00Z"),
            occ("C", "2026-12-31T09:00:00Z", "2026-12-31T10:00:00Z"),
        )
        val l = UpcomingWidget.lines(list, now, zone, hour24 = true, showTitles = true)
        assertEquals(listOf("Soon", "Tomorrow", "Later", "A", "B"), l.map { it.title })
        assertEquals("Today 14:00", l[0].whenText)
        assertEquals("Tomorrow 09:00", l[1].whenText)
        assertEquals("Mon 15:00", l[2].whenText)
    }

    @Test fun hidingTitlesKeepsOnlyTheTimes() {
        val l = UpcomingWidget.lines(listOf(occ("Therapy", "2026-12-26T14:00:00Z", "2026-12-26T15:00:00Z")), now, zone, hour24 = false, showTitles = false)
        assertNull(l.single().title)
        assertEquals("Today 2:00 PM", l.single().whenText)
    }

    @Test fun anAllDayEventHasNoTimeAndALaterOneShowsItsDate() {
        val a = occ("Holiday", "2026-12-27T00:00:00Z", "2026-12-28T00:00:00Z", allDay = true)
        val b = occ("Trip", "2027-01-20T00:00:00Z", "2027-01-21T00:00:00Z", allDay = true)
        assertEquals("Tomorrow", UpcomingWidget.whenText(a, now, zone, true))
        assertEquals("20 Jan", UpcomingWidget.whenText(b, now, zone, true))
    }

    @Test fun theZoneDecidesWhichDayItIs() {
        val late = occ("Late", "2026-12-26T23:30:00Z", "2026-12-27T00:30:00Z")
        assertEquals("Today 23:30", UpcomingWidget.whenText(late, now, zone, true))
        assertEquals("Tomorrow 10:30", UpcomingWidget.whenText(late, now, ZoneId.of("Australia/Sydney"), true))
    }

    @Test fun everyStateHasPlainWords() {
        for (b in listOf(UpcomingBody.SignedOut, UpcomingBody.NoGroup, UpcomingBody.Offline, UpcomingBody.NoAccess, UpcomingBody.Nothing)) {
            assert(UpcomingWidget.empty(b).isNotEmpty())
        }
    }
}

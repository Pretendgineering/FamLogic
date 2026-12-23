package org.famlogic.core.home

import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneOffset
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.Routine
import org.junit.Assert.assertEquals
import org.junit.Test
import java.util.Locale

/** The Home data tiles follow the web's rules: who they show, in what order and how many. */
class TileRulesTest {
    private fun chore(id: String, who: String?, due: String) = ChoreOccurrence(id, "c$id", "Chore $id", "k$id", ChoreOccurrence.Status.open, due, due, due, assignee = who)
    private fun meal(slot: String) = Meal("m$slot", "2026-12-22", slot, "Dish $slot", 4)
    private fun routine(id: String, me: Boolean, retired: Boolean = false, start: String? = null, kind: Routine.Kind = Routine.Kind.routine) =
        Routine(id, "Routine $id", kind, if (me) listOf("me") else listOf("other"), 30, true, false, true, retired, emptyList(), start = start)
    private fun event(title: String, start: String, end: String, allDay: Boolean = false) = CalendarOccurrence(
        "e$title", "cal", "k$title", title, "", "", "UTC", OffsetDateTime.parse(start), OffsetDateTime.parse(end), allDay, false, false,
    )

    @Test fun choresShowOnlyMineSoonestDueFirst() {
        val list = TileRules.choresMine(listOf(chore("1", "me", "2026-12-24T10:00"), chore("2", "you", "2026-12-23T10:00"), chore("3", "me", "2026-12-23T08:00")), "me")
        assertEquals(listOf("3", "1"), list.map { it.id })
    }

    @Test fun tallTilesShowFourRowsAndSmallOnesOne() {
        assertEquals(4, TileRules.rows(2)); assertEquals(1, TileRules.rows(1))
        assertEquals(1, TileRules.eventRows(2, 1)); assertEquals(3, TileRules.eventRows(2, 2)); assertEquals(5, TileRules.eventRows(4, 2))
    }

    @Test fun mealsRunBreakfastLunchDinner() {
        assertEquals(listOf("Breakfast", "Lunch", "Dinner"), TileRules.mealsToday(listOf(meal("Dinner"), meal("Breakfast"), meal("Lunch"))).map { it.slot })
    }

    @Test fun routinesAreMineNotRetiredAndEarliestFirst() {
        val list = TileRules.routinesMine(listOf(routine("a", true, start = "18:00"), routine("b", true, start = "07:30"), routine("c", false), routine("d", true, retired = true), routine("e", true, kind = Routine.Kind.reference)), "me")
        assertEquals(listOf("b", "a"), list.map { it.id })
    }

    @Test fun eventsSkipFinishedOnesAndRunSoonestFirst() {
        val now = OffsetDateTime.parse("2026-12-22T12:00:00Z")
        val list = TileRules.nextUp(listOf(
            event("late", "2026-12-24T09:00:00Z", "2026-12-24T10:00:00Z"),
            event("done", "2026-12-22T08:00:00Z", "2026-12-22T09:00:00Z"),
            event("now", "2026-12-22T11:00:00Z", "2026-12-22T13:00:00Z"),
        ), now, 5)
        assertEquals(listOf("now", "late"), list.map { it.title })
        assertEquals(1, TileRules.nextUp(list, now, 1).size)
    }

    @Test fun whenTextSaysTodayTomorrowOrTheDate() {
        val today = LocalDate.of(2026, 12, 22)
        val z = ZoneOffset.UTC
        val l = Locale.US
        assertEquals("Today", TileRules.whenText(event("a", "2026-12-22T00:00:00Z", "2026-12-23T00:00:00Z", allDay = true), today, z, l))
        assertEquals("Tomorrow", TileRules.whenText(event("b", "2026-12-23T00:00:00Z", "2026-12-24T00:00:00Z", allDay = true), today, z, l))
        assertEquals("Thu 24 Dec", TileRules.whenText(event("c", "2026-12-24T00:00:00Z", "2026-12-25T00:00:00Z", allDay = true), today, z, l))
        assert(TileRules.whenText(event("d", "2026-12-22T15:30:00Z", "2026-12-22T16:00:00Z"), today, z, l).startsWith("Today, "))
    }

    @Test fun starsReadOneStarAndSignedLatest() {
        assertEquals("star", TileRules.starsLabel(1)); assertEquals("stars", TileRules.starsLabel(0))
        assertEquals(StarsNow(0, ""), TileRules.starsNow(0, emptyList()))
    }

    @Test fun lookAheadFollowsTheSettingAndDefaultsToTwoWeeks() {
        assertEquals(14L, TileRules.lookAhead(emptyMap())); assertEquals(30L, TileRules.lookAhead(mapOf("days" to "30"))); assertEquals(14L, TileRules.lookAhead(mapOf("days" to "x")))
    }

    @Test fun countdownCountsWholeDaysAndSleepsAndShowsEachEventOnce() {
        val today = LocalDate.of(2026, 12, 22)
        val trip = event("Trip", "2026-12-27T09:00:00Z", "2026-12-27T10:00:00Z")
        assertEquals(5L, TileRules.daysUntil(trip, today, ZoneOffset.UTC))
        assertEquals("5 days", TileRules.countdownText(5, false)); assertEquals("5 sleeps", TileRules.countdownText(5, true))
        assertEquals("Tomorrow", TileRules.countdownText(1, false)); assertEquals("1 sleep", TileRules.countdownText(1, true))
        assertEquals("Today", TileRules.countdownText(0, false)); assertEquals("Today", TileRules.countdownText(-1, true))
        val now = OffsetDateTime.parse("2026-12-22T12:00:00Z")
        val rows = TileRules.countdownRows(listOf(trip, trip.copy(occurrenceKey = "again", start = trip.start.plusDays(7), end = trip.end.plusDays(7)), event("Old", "2026-12-20T09:00:00Z", "2026-12-20T10:00:00Z"), event("Party", "2026-12-24T18:00:00Z", "2026-12-24T20:00:00Z")), now, 5)
        assertEquals(listOf("Party", "Trip"), rows.map { it.title })
        assertEquals(1, TileRules.countdownRoom(2, 1)); assertEquals(3, TileRules.countdownRoom(2, 2)); assertEquals(5, TileRules.countdownRoom(4, 2))
    }

    @Test fun aMeetingTimeReadsAsADayAndATime() {
        val today = LocalDate.of(2026, 12, 22)
        // Newer Java puts a narrow no-break space before AM and PM; the words are the same.
        fun words(s: String) = TileRules.whenOf(s, today, ZoneOffset.UTC, Locale.US).replace('\u202f', ' ')
        assertEquals("Tomorrow, 10:00 AM", words("2026-12-23T10:00:00"))
        assertEquals("Today, 7:30 PM", words("2026-12-22T19:30:00Z"))
        assertEquals("Sun 27 Dec, 10:00 AM", words("2026-12-27T10:00:00"))
    }

    @Test fun badgesMarkOnlyWhatIsOverdueOrWaitingAndOnlyWhereAllowed() {
        val now = java.time.OffsetDateTime.parse("2026-12-23T10:00:00Z")
        val chore = { due: String -> org.famlogic.core.api.models.ChoreOccurrence("1", "c", "t", "k", org.famlogic.core.api.models.ChoreOccurrence.Status.open, "x", due, "x") }
        assertEquals(1, TileRules.choresLate(listOf(chore("2026-12-22T10:00:00Z"), chore("2026-12-24T10:00:00Z")), now))
        assertEquals(0, TileRules.late(false, 3))
        assertEquals(3, TileRules.late(true, 3))
        assertEquals("2 overdue", TileRules.badgeWords(2, "overdue"))
        val inv = { response: String, required: Boolean, start: String -> org.famlogic.core.api.models.CalendarInvitation("e", "Picnic", start, "UTC", false, required, org.famlogic.core.api.models.CalendarInvitation.Response.valueOf(response)) }
        // Only required, unanswered invitations to events that have not started count.
        assertEquals(1, TileRules.awaitingReply(listOf(inv("awaiting", true, "2026-12-24T10:00:00Z"), inv("awaiting", false, "2026-12-24T10:00:00Z"), inv("attending", true, "2026-12-24T10:00:00Z"), inv("awaiting", true, "2026-12-22T10:00:00Z")), now))
    }
}

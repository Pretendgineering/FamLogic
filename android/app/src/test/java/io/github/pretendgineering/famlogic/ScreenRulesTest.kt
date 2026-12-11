package io.github.pretendgineering.famlogic

import io.github.pretendgineering.famlogic.ScreenRules.Event
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDateTime
import java.time.LocalTime

class ScreenRulesTest {
    private val min = 60_000L
    private val me = "io.github.pretendgineering.famlogic"

    @Test fun countsTimeInFrontNotFamLogic() {
        val ev = listOf(
            Event("games", true, 10 * min), Event("games", false, 40 * min),
            Event(me, true, 40 * min), Event(me, false, 50 * min),
            Event("paint", true, 50 * min),
        )
        val u = ScreenRules.usage(ev, 0, 70 * min, setOf(me))
        assertEquals(30 * min, u["games"])
        assertEquals(20 * min, u["paint"]) // still open: counts until now
        assertNull(u[me])
        assertEquals("paint", ScreenRules.inFront(ev))
    }

    @Test fun anAppOpenSinceBeforeMidnightCountsFromMidnight() {
        val u = ScreenRules.usage(listOf(Event("games", false, 15 * min)), 0, 60 * min, emptySet(), inFrontAtStart = "games")
        assertEquals(15 * min, u["games"])
    }

    @Test fun eventsOutsideTheDayAreIgnored() {
        val u = ScreenRules.usage(listOf(Event("games", true, -5 * min), Event("paint", true, 90 * min)), 0, 60 * min, emptySet())
        assertTrue(u.isEmpty())
    }

    private val s = ScreenRules.Settings(
        school = ScreenRules.bedtime("20:00", "07:00"),
        weekend = ScreenRules.bedtime("21:30", "08:30"),
    )
    // 2026-12-13 is a Sunday.
    private fun at(day: Int, time: String) = LocalDateTime.of(2026, 12, day, LocalTime.parse(time).hour, LocalTime.parse(time).minute)

    @Test fun schoolNightsAreSundayToThursday() {
        assertTrue(ScreenRules.isBedtime(at(13, "20:30"), s)) // Sunday evening
        assertTrue(ScreenRules.isBedtime(at(14, "06:30"), s)) // Monday morning: Sunday's night
        assertFalse(ScreenRules.isBedtime(at(14, "07:00"), s))
        assertFalse(ScreenRules.isBedtime(at(18, "21:00"), s)) // Friday 9pm: a weekend night, from 21:30
        assertTrue(ScreenRules.isBedtime(at(18, "21:45"), s))
        assertTrue(ScreenRules.isBedtime(at(19, "08:00"), s)) // Saturday morning: Friday's weekend night
        assertTrue(ScreenRules.isBedtime(at(14, "07:30").minusDays(1).withHour(6), s)) // Sunday 6am: Saturday's weekend night
        assertFalse(ScreenRules.isBedtime(at(13, "08:45"), s)) // Sunday 8:45 is after the weekend morning
        assertFalse(ScreenRules.isBedtime(at(19, "07:30").plusDays(1).withHour(9), s))
    }

    @Test fun noBedtimeSetMeansNone() {
        assertFalse(ScreenRules.isBedtime(at(13, "23:00"), ScreenRules.Settings()))
        assertNull(ScreenRules.bedtime("20:00", "20:00"))
        assertNull(ScreenRules.bedtime("8pm", "07:00"))
    }

    @Test fun limitsAndExtraTime() {
        val lim = ScreenRules.Settings(dailyMinutes = 60, appMinutes = mapOf("games" to 30))
        val noon = at(15, "12:00")
        assertEquals(ScreenRules.Verdict.Open, ScreenRules.verdict("games", mapOf("games" to 20), noon, lim))
        assertEquals(ScreenRules.Verdict.AppUsed("games"), ScreenRules.verdict("games", mapOf("games" to 30), noon, lim))
        assertEquals(ScreenRules.Verdict.Open, ScreenRules.verdict("paint", mapOf("games" to 30, "paint" to 10), noon, lim))
        assertEquals(ScreenRules.Verdict.DayUsed, ScreenRules.verdict("paint", mapOf("games" to 30, "paint" to 30), noon, lim))
        val more = lim.copy(extraToday = 15)
        assertEquals(ScreenRules.Verdict.Open, ScreenRules.verdict("paint", mapOf("games" to 30, "paint" to 30), noon, more))
        assertEquals(5, ScreenRules.minutesLeft("games", mapOf("games" to 40), more))
        assertNull(ScreenRules.minutesLeft("paint", emptyMap(), ScreenRules.Settings()))
    }

    @Test fun bedtimeWinsAndSaysUntilWhen() {
        val v = ScreenRules.verdict("games", emptyMap(), at(14, "06:00"), s)
        assertEquals(ScreenRules.Verdict.Bedtime(LocalTime.of(7, 0)), v)
    }
}

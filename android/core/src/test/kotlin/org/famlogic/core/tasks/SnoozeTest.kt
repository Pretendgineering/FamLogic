package org.famlogic.core.tasks

import java.time.DayOfWeek
import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The same cases as web/src/snooze/shortcuts.test.ts. */
class SnoozeTest {
    private val zone = ZoneId.of("Europe/London")
    private fun at(y: Int, m: Int, d: Int, h: Int, min: Int = 0) = ZonedDateTime.of(y, m, d, h, min, 0, 0, zone)
    private fun pick(id: String, now: ZonedDateTime) = SnoozeShortcuts.ALL.first { it.id == id }.at(now)

    @Test fun `evening goes to the next day once it has passed`() {
        assertEquals(23, pick("evening", at(2026, 12, 23, 10)).dayOfMonth)
        assertEquals(24, pick("evening", at(2026, 12, 23, 19)).dayOfMonth)
        assertEquals(18, pick("evening", at(2026, 12, 23, 10)).hour)
    }

    @Test fun `the weekend is the coming Saturday and next week is the coming Monday`() {
        val wed = at(2026, 12, 23, 10)
        assertEquals(DayOfWeek.SATURDAY, pick("weekend", wed).dayOfWeek)
        assertEquals(26, pick("weekend", wed).dayOfMonth)
        assertEquals(9, pick("weekend", wed).hour)
        assertEquals(DayOfWeek.MONDAY, pick("nextweek", wed).dayOfWeek)
        assertEquals(28, pick("nextweek", wed).dayOfMonth)
        val sun = pick("weekend", at(2026, 12, 27, 10))
        assertEquals(1 to 2, sun.monthValue to sun.dayOfMonth)
        assertEquals(26, pick("weekend", at(2026, 12, 26, 8)).dayOfMonth)
    }

    @Test fun `every shortcut lands in the future`() {
        val now = at(2026, 12, 26, 23, 59)
        for (s in SnoozeShortcuts.ALL) assertTrue(s.id, s.at(now) > now)
    }

    @Test fun `a saved list is read in order, unknown ids dropped, and empty falls back`() {
        assertEquals("weekend,in3h", SnoozeShortcuts.toValue(SnoozeShortcuts.chosen("weekend,nope,in3h,weekend")))
        assertEquals("in1h,evening,tomorrow,weekend", SnoozeShortcuts.toValue(SnoozeShortcuts.chosen("")))
        assertEquals("in1h,evening,tomorrow,weekend", SnoozeShortcuts.toValue(SnoozeShortcuts.chosen(null)))
    }
}

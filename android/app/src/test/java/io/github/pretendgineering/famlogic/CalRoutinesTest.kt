package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Calendar

/** The day view's routines: on their days, not when paused, an end after midnight runs over,
 *  all-day ones fill the day, and none of them can be edited as events. */
class CalRoutinesTest {
    private val monday = Calendar.getInstance().apply { set(2026, Calendar.DECEMBER, 7, 0, 0, 0); set(Calendar.MILLISECOND, 0) }.timeInMillis
    private fun slot(id: String, starts: String = "", ends: String = "", allDay: Boolean = false, days: List<String> = emptyList(), paused: Boolean = false) =
        RoutineSlot(id, id, paused, starts, ends, allDay, days)

    @Test fun onItsDaysOnly() {
        val got = CalRoutines.forDay(listOf(slot("a", "07:00", "07:30", days = listOf("mon")), slot("b", "07:00", days = listOf("sat")), slot("c", "20:00")), monday, "#123456")
        assertEquals(listOf("routine:a", "routine:c"), got.map { it.id })
        assertTrue(got.all { it.calendar == "Routines" && it.title.startsWith("↻ ") })
        assertEquals(30 * 60_000L, got[1].end - got[1].start) // no end: half an hour
    }

    @Test fun pausedAndTimelessAreLeftOut() =
        assertEquals(0, CalRoutines.forDay(listOf(slot("p", "07:00", paused = true), slot("t")), monday, "").size)

    @Test fun endAfterMidnight() {
        val o = CalRoutines.forDay(listOf(slot("n", "22:00", "01:00")), monday, "").single()
        assertEquals(3 * 3_600_000L, o.end - o.start)
    }

    @Test fun allDay() {
        val o = CalRoutines.forDay(listOf(slot("d", allDay = true)), monday, "").single()
        assertTrue(o.allDay)
        assertEquals(monday, o.start)
    }
}

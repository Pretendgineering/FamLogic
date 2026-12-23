package org.famlogic.core.widgets

import org.famlogic.core.api.models.TimelineBlock
import org.famlogic.core.api.models.TimelineNow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TimelineWidgetTest {
    private fun block(label: String, start: Int) = TimelineBlock(start, start + 60, label)
    private val busy = TimelineNow("UTC", 600, "t1", "Weekdays", block("Homework", 600), block("Dinner", 1050))

    @Test fun nowAndNextWithLabels() {
        val b = TimelineWidget.body(busy, true) as TimelineBody.Day
        assertEquals("Now: Homework", b.now)
        assertEquals("Next: Dinner at 17:30", b.next)
    }

    @Test fun hidingLabelsKeepsOnlyThatSomethingIsOnAndWhenTheNextIs() {
        val b = TimelineWidget.body(busy, false) as TimelineBody.Day
        assertEquals("Something is planned now.", b.now)
        assertEquals("Next one at 17:30", b.next)
        assertTrue(!b.now.contains("Homework") && b.next?.contains("Dinner") == false)
    }

    @Test fun nothingNowAndNothingNext() {
        val free = TimelineNow("UTC", 1300, "t1", "Weekdays", null, null)
        val b = TimelineWidget.body(free, true) as TimelineBody.Day
        assertEquals("Nothing is planned right now.", b.now)
        assertNull(b.next)
    }

    @Test fun noTimelineOrNoAnswerIsNothing() {
        assertEquals(TimelineBody.Nothing, TimelineWidget.body(null, true))
        assertEquals(TimelineBody.Nothing, TimelineWidget.body(TimelineNow("UTC", 100), true))
        assertTrue(TimelineWidget.empty(TimelineBody.Offline).endsWith("try again."))
    }
}

package org.famlogic.core.home

import java.time.LocalDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The same cases as web/src/home/pagerules.test.ts. 2026-12-21 is a Monday. */
class PageRulesTest {
    private fun at(day: Int, h: Int, m: Int = 0) = LocalDateTime.of(2026, 12, day, h, m)
    private val morning = PageRules("automatic", listOf(
        PageRule(1, listOf("mon", "tue", "wed", "thu", "fri"), "06:30", "08:30"),
        PageRule(2, kind = "kind_holiday"),
        PageRule(3, from = "21:00", to = "05:00"),
    ))

    @Test fun `does nothing when off or when there are no rules`() {
        assertNull(PageRulesLogic.pick(null, at(21, 7), null, 4))
        assertNull(PageRulesLogic.pick(morning.copy(mode = "off"), at(21, 7), null, 4))
        assertNull(PageRulesLogic.pick(PageRules("suggest"), at(21, 7), null, 4))
    }

    @Test fun `chooses by weekday and time, the first match winning`() {
        assertEquals(1, PageRulesLogic.pick(morning, at(21, 7), null, 4))
        assertNull(PageRulesLogic.pick(morning, at(21, 8, 30), null, 4))
        assertNull(PageRulesLogic.pick(morning, at(26, 7), null, 4))
    }

    @Test fun `chooses by the kind of day, and not when the kind is unknown`() {
        assertEquals(2, PageRulesLogic.pick(morning, at(26, 12), "kind_holiday", 4))
        assertNull(PageRulesLogic.pick(morning, at(26, 12), null, 4))
        assertNull(PageRulesLogic.pick(morning, at(26, 12), "kind_school", 4))
    }

    @Test fun `handles a window that runs past midnight`() {
        assertEquals(3, PageRulesLogic.pick(morning, at(21, 23), null, 4))
        assertEquals(3, PageRulesLogic.pick(morning, at(22, 2), null, 4))
        assertNull(PageRulesLogic.pick(morning, at(22, 12), null, 4))
    }

    @Test fun `ignores a rule for a page that no longer exists`() {
        assertNull(PageRulesLogic.pick(morning, at(21, 7), null, 1))
    }

    @Test fun `asks for the kind of day only when a rule needs it`() {
        assertTrue(PageRulesLogic.usesKind(morning))
        assertFalse(PageRulesLogic.usesKind(PageRules("suggest", listOf(PageRule(0, listOf("sun"))))))
        assertFalse(PageRulesLogic.usesKind(morning.copy(mode = "off")))
    }

    @Test fun `reads a rule as words and knows when it is incomplete`() {
        assertEquals("Mon, Tue, 06:30 to 08:30", PageRulesLogic.describe(PageRule(0, listOf("mon", "tue"), "06:30", "08:30")))
        assertEquals("School day", PageRulesLogic.describe(PageRule(0, kind = "k"), "School day"))
        assertFalse(PageRulesLogic.isComplete(PageRule(0)))
        assertTrue(PageRulesLogic.isComplete(PageRule(0, kind = "k")))
    }

    @Test fun `a typed time must read as HH MM`() {
        assertEquals("06:30", PageRulesLogic.time("06:30"))
        assertNull(PageRulesLogic.time("6:30"))
        assertNull(PageRulesLogic.time("24:00"))
        assertNull(PageRulesLogic.time("06:"))
    }
}

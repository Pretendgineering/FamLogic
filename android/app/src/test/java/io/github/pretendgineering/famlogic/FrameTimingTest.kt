package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** The picture frame's timer. */
class FrameTimingTest {
    @Test fun labels() {
        assertEquals("20 seconds", FrameTiming.label(20))
        assertEquals("1 minute", FrameTiming.label(60))
        assertEquals("1 hour 30 minutes", FrameTiming.label(5400))
        assertEquals("2 minutes 5 seconds", FrameTiming.label(125))
    }

    @Test fun customMinutes() {
        assertEquals(120, FrameTiming.parseMinutes("2"))
        assertEquals(30, FrameTiming.parseMinutes("0,5"))
        assertEquals(5, FrameTiming.parseMinutes("0.01")) // no shorter than 5 seconds
        assertNull(FrameTiming.parseMinutes("0"))
        assertNull(FrameTiming.parseMinutes("-3"))
        assertNull(FrameTiming.parseMinutes("a while"))
        assertNull(FrameTiming.parseMinutes("2000")) // more than a day
    }

    @Test fun aPhotoKeepsItsTurnAcrossRedraws() {
        // Shown at 1,000 for 20 s: back on screen at 8,000, it stays 13 s more, not a fresh 20.
        assertEquals(13_000, FrameTiming.remainingMs(1_000, 8_000, 20))
        assertEquals(0, FrameTiming.remainingMs(1_000, 60_000, 20)) // its turn is over
        assertEquals(20_000, FrameTiming.remainingMs(10_000, 5_000, 20)) // a clock that went back
        // A shorter time chosen while it's up: the rest of the new, shorter turn.
        assertEquals(4_000, FrameTiming.remainingMs(1_000, 7_000, 10))
    }
}

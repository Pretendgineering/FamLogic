package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Test

/** Turning the phone: readings snap to quarter turns, with a dead band so Home doesn't flicker at 45°. */
class UprightTest {
    @Test fun snapsToQuarterTurns() {
        assertEquals(0, Upright.snap(5, 90))
        assertEquals(0, Upright.snap(355, 90))
        assertEquals(90, Upright.snap(80, 0))
        assertEquals(270, Upright.snap(280, 0))
    }

    @Test fun staysPutBetweenTurns() {
        assertEquals(0, Upright.snap(45, 0)) // halfway: keep what it was
        assertEquals(0, Upright.snap(65, 0)) // a tilt, not a turn
        assertEquals(90, Upright.snap(70, 0)) // turned most of the way: sideways
        assertEquals(90, Upright.snap(25, 90)) // on its way back, not there yet
        assertEquals(0, Upright.snap(20, 90))
        assertEquals(90, Upright.snap(45, 90))
        assertEquals(90, Upright.snap(-1, 90)) // flat on a table: unknown
    }

    @Test fun ignoresUpsideDown() {
        assertEquals(0, Upright.snap(180, 0))
        assertEquals(270, Upright.snap(175, 270))
    }
}

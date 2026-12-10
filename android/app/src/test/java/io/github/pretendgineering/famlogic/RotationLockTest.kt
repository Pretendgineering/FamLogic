package io.github.pretendgineering.famlogic

import org.junit.Assert.*
import org.junit.Test

class RotationLockTest {
    @Test fun unlockingRechecksTheLastKnownHeldOrientation() {
        val c = RotationController(0, false)
        assertFalse(c.observe(90))
        c.setEnabled(true)
        assertEquals(0, c.turn)
        assertEquals(90, c.settle())
    }

    @Test fun initialLockKeepsTheDisplayOrientation() {
        val c = RotationController(270, false)
        assertFalse(c.observe(0))
        assertEquals(270, c.settle())
    }

    @Test fun unlockedCandidateMustSettle() {
        val c = RotationController(0, true)
        assertTrue(c.observe(90))
        assertEquals(0, c.turn)
        assertEquals(90, c.settle())
    }

    @Test fun lockKeepsCurrentTurnAndCancelsPending() {
        val c = RotationController(90, true)
        assertTrue(c.observe(0))
        c.setEnabled(false)
        assertEquals(90, c.settle())
        assertFalse(c.observe(270))
        assertEquals(90, c.settle())
        assertTrue(c.setEnabled(true))
        assertFalse(c.observe(270))
        assertEquals(270, c.settle())
    }

    @Test fun hysteresisAndInterruptionCancelCandidate() {
        val c = RotationController(0, true)
        assertTrue(c.observe(90))
        assertFalse(c.observe(91)) // same candidate must not extend the timer
        assertFalse(c.observe(45)) // leave its acceptance region
        assertEquals(0, c.settle())
        assertTrue(c.observe(90))
        assertEquals(90, c.settle())
        assertFalse(c.observe(45))
        assertEquals(90, c.settle())
    }

    @Test fun unknownOrInvalidSensorEventCancelsCandidate() {
        val c = RotationController(0, true)
        for (reading in listOf(-1, -2, 360)) {
            assertTrue(c.observe(90))
            assertFalse(c.observe(reading))
            assertEquals(0, c.settle())
        }
    }

    @Test fun pauseCancellationDoesNotCommitAnOldCandidate() {
        val c = RotationController(0, true)
        assertTrue(c.observe(90))
        c.cancel()
        assertEquals(0, c.settle())
        assertTrue(c.observe(90))
        assertEquals(90, c.settle())
    }
}

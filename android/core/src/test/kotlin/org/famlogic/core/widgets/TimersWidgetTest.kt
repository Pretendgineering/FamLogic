package org.famlogic.core.widgets

import java.time.Instant
import org.famlogic.core.api.models.Timer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TimersWidgetTest {
    private val now = Instant.parse("2026-12-26T10:00:00Z")

    private fun timer(name: String, state: Timer.State, left: Int, kind: Timer.Kind = Timer.Kind.timer) = Timer(
        id = name, ownerId = "robin", name = name, kind = kind, audience = Timer.Audience.entries.first(), durationSecs = 600, state = state,
        remainingSecs = left, elapsedMs = 0, targets = emptyList(), can = emptyList(),
        startedAt = now.minusSeconds((600 - left).toLong()).toString(), endsAt = now.plusSeconds(left.toLong()).toString(),
    )

    @Test fun runningAndPausedCountdownsSoonestFirstAndTheRestLeftOut() {
        val b = TimersWidget.body(
            listOf(
                timer("Pasta", Timer.State.running, 300), timer("Laundry", Timer.State.paused, 120), timer("Stopwatch", Timer.State.running, 10, Timer.Kind.stopwatch),
                timer("Eggs", Timer.State.done, 0), timer("Cancelled", Timer.State.cancelled, 50),
            ),
            now, showNames = true,
        ) as TimersBody.Lines
        assertEquals(listOf("Laundry", "Pasta"), b.lines.map { it.name })
        assertEquals("Paused, 2:00 left", TimersWidget.paused(b.lines[0]))
        assertTrue(b.lines[1].running)
        assertEquals(now.toEpochMilli() + 300_000, b.lines[1].endsAtMs)
    }

    @Test fun hidingNamesKeepsOnlyTheTime() {
        val l = (TimersWidget.body(listOf(timer("Medication", Timer.State.running, 60)), now, false) as TimersBody.Lines).lines.single()
        assertNull(l.name)
    }

    @Test fun moreThanThreeSaysHowManyAreLeftAndNoneIsNothing() {
        val b = TimersWidget.body((1..5).map { timer("T$it", Timer.State.running, it * 60) }, now, true) as TimersBody.Lines
        assertEquals(3, b.lines.size); assertEquals(2, b.more)
        assertEquals(TimersBody.Nothing, TimersWidget.body(emptyList(), now, true))
        assertTrue(TimersWidget.empty(TimersBody.Offline).endsWith("try again."))
    }
}

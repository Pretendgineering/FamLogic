package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Test

/** The end-of-meeting summary: assigned unsent jobs, stars not given, a clear vote winner (a tie
 *  isn't decided; a decided vote isn't repeated), and what the server said it did. */
class MeetingEndTest {
    private val names = mapOf("s" to "Sam", "p" to "Pip")
    private fun meeting(decided: Boolean = false) = Meeting("m1", "Meeting from December 7, 2026", "2026-12-07", listOf(
        MeetingSlide("Jobs", "", listOf(MeetingJob("Rake leaves", "s", false), MeetingJob("Wash car", "", false), MeetingJob("Old one", "p", true)), emptyList(),
            stars = listOf(MeetingStar("s", 3, "the garden", false), MeetingStar("p", 1, "", true))),
        MeetingSlide("Saturday", "", emptyList(), if (decided) listOf("Decided: Park") else emptyList(), "vote", listOf(MeetingOption("Park", listOf("s", "p")), MeetingOption("Pool", listOf("x")))),
        MeetingSlide("Sunday", "", emptyList(), emptyList(), "vote", listOf(MeetingOption("Bike", listOf("s")), MeetingOption("Walk", listOf("p")))),
    ))

    @Test fun pendingLines() {
        assertEquals(listOf("📋 Rake leaves → Sam's to-dos", "⭐ 3 for Sam (the garden)", "🗳 Saturday: Park", "🗳 Sunday: tied (Bike, Walk): not decided"),
            MeetingEnd.pending(meeting()) { names[it] ?: "?" })
        assertEquals(1, MeetingEnd.unassigned(meeting()))
    }

    @Test fun decidedVoteNotRepeated() =
        assertEquals(false, MeetingEnd.pending(meeting(decided = true)) { names[it] ?: "?" }.any { it.contains("Saturday") })

    @Test fun saidWhatHappened() {
        assertEquals("1 job sent, 1 vote decided. Still waiting: stars wait for a parent.", MeetingEnd.said(MeetingEnded(meeting(), 1, 0, 1, listOf("stars wait for a parent"))))
        assertEquals("Nothing new to apply.", MeetingEnd.said(MeetingEnded(meeting(), 0, 0, 0, emptyList())))
    }
}

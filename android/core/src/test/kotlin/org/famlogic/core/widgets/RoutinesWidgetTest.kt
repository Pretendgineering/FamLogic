package org.famlogic.core.widgets

import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.api.models.RoutineRunStep
import org.famlogic.core.routines.RoutineBook
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RoutinesWidgetTest {
    private fun step(i: Int, done: Boolean) = RoutineRunStep(i, "Step $i", RoutineRunStep.DurationKind.entries.first(), 0, 0, false, false, null, if (done) "2026-12-26T07:00:00Z" else null, null)
    private fun run(routine: String, title: String, done: Int, total: Int, closed: String? = null) = RoutineRun(
        "run-$routine", routine, "robin", RoutineRun.Source.entries.first(), title, "2026-12-26T06:30:00Z", false,
        (1..total).map { step(it, it <= done) }, closedAt = closed,
    )
    private fun routine(id: String, title: String, kind: Routine.Kind = Routine.Kind.routine, retired: Boolean = false) = Routine(
        id, title, kind, listOf("robin"), 60, true, false, true, retired, emptyList(),
    )
    private fun book(runs: List<RoutineRun>, bank: List<Routine>) = RoutineBook(runs, bank, emptyList(), false)

    @Test fun underWayFirstWithHowFarThenReadyToStart() {
        val b = RoutinesWidget.body(book(listOf(run("m", "Morning", 2, 5)), listOf(routine("m", "Morning"), routine("e", "Evening"))), true) as RoutinesBody.Lines
        assertEquals(listOf("Morning  2 of 5 steps", "Evening  ready to start"), b.lines.map(RoutinesWidget::words))
    }

    @Test fun referenceRetiredAndClosedAreNeverListed() {
        val b = RoutinesWidget.body(book(listOf(run("o", "Old", 1, 2, closed = "2026-12-26T08:00:00Z")), listOf(routine("r", "Kitchen map", Routine.Kind.reference), routine("x", "Gone", retired = true))), true)
        assertEquals(RoutinesBody.Nothing, b)
    }

    @Test fun hidingTitlesKeepsOnlyHowFar() {
        val b = RoutinesWidget.body(book(listOf(run("m", "Medication", 1, 3)), emptyList()), false) as RoutinesBody.Lines
        assertNull(b.lines.single().title)
        assertEquals("Routine  1 of 3 steps", RoutinesWidget.words(b.lines.single()))
    }

    @Test fun moreThanFourSaysHowManyAreLeft() {
        val bank = (1..6).map { routine("r$it", "R$it") }
        val b = RoutinesWidget.body(book(emptyList(), bank), true) as RoutinesBody.Lines
        assertEquals(4, b.lines.size)
        assertEquals(2, b.more)
        assertTrue(RoutinesWidget.empty(RoutinesBody.NoAccess).startsWith("You can no longer"))
    }
}

package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Routine
import org.famlogic.core.api.models.RoutineHelp
import org.famlogic.core.api.models.RoutineHelpRequest
import org.famlogic.core.api.models.RoutineRun
import org.famlogic.core.api.models.RoutineRunStep
import org.famlogic.core.routines.NoRoutinesBackend
import org.famlogic.core.routines.RoutineBook
import org.famlogic.core.routines.RoutineLabels
import org.famlogic.core.routines.RoutinesBackend
import org.famlogic.core.routines.RoutinesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.cedarMembers
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun step(pos: Int, text: String, done: Boolean = false) = RoutineRunStep(
    position = pos, text = text, durationKind = RoutineRunStep.DurationKind.suggested, durationSecs = 120, extraSecs = 0, carried = false, missedBefore = false,
    picture = "\uD83E\uDDB7", doneAt = if (done) "2026-12-22T07:05:00Z" else null,
)

class FakeRoutines(var manage: Boolean = false) : RoutinesBackend by NoRoutinesBackend {
    var run = RoutineRun(
        "run1", "rt1", "m-g1", RoutineRun.Source.scheduled, "Morning", "2026-12-22T07:00:00Z", false,
        listOf(step(0, "Brush teeth", true), step(1, "Get dressed")), emoji = "\u2600\uFE0F",
    )
    var help = listOf<RoutineHelp>()
    val log = mutableListOf<String>()
    val bank = listOf(Routine("rt1", "Morning", Routine.Kind.routine, listOf("m-g1"), 60, true, true, true, false, listOf(), emoji = "\u2600\uFE0F"))
    override suspend fun members(groupId: String) = cedarMembers.associate { it.membershipId to it.displayName }
    override suspend fun book(groupId: String, membershipId: String) = RoutineBook(listOf(run), bank, help, manage)
    override suspend fun step(groupId: String, runId: String, position: Int, done: Boolean): RoutineRun {
        log += "${if (done) "done" else "undo"} $position"
        run = run.copy(steps = run.steps.map { if (it.position == position) it.copy(doneAt = if (done) "2026-12-22T07:10:00Z" else null) else it })
        return run
    }
    override suspend fun ask(groupId: String, runId: String, position: Int, kind: RoutineHelpRequest.Kind): RoutineHelp {
        log += "ask $position ${kind.value}"
        val h = RoutineHelp("h1", runId, position, "m-g1", RoutineHelp.Kind.valueOf(kind.name), "2026-12-22T07:10:00Z")
        run = run.copy(help = listOf(h)); return h
    }
    override suspend fun answer(groupId: String, helpId: String, extraSecs: Int): RoutineHelp { log += "answer $helpId $extraSecs"; return help.first() }
    override suspend fun end(groupId: String, runId: String): RoutineRun { log += "end"; return run }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class RoutinesTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeRoutines) = RoutinesModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
    private fun show(m: RoutinesModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { RoutinesPanel(m) } } }

    @Test fun `steps tick and undo and progress is told in plain words`() {
        val b = FakeRoutines()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("You \u00B7 1 of 2 done").assertExists()
        rule.onNodeWithContentDescription("Done: Get dressed").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Undo: Get dressed").performClick()
        rule.waitForIdle()
        assertEquals(listOf("done 1", "undo 1"), b.log)
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "routines-phone.png").path) }
    }

    @Test fun `asking for more time is remembered so it cannot be asked twice`() {
        val b = FakeRoutines()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Ask for more time").performClick()
        rule.waitForIdle()
        assertEquals(listOf("ask 1 more_time"), b.log)
        rule.onNodeWithText("More time asked for").assertExists()
    }

    @Test fun `a grown-up answers a request for more time`() {
        val b = FakeRoutines(manage = true).apply {
            help = listOf(RoutineHelp("h9", "run1", 1, "m-3", RoutineHelp.Kind.more_time, "2026-12-22T07:10:00Z"))
        }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Ada would like more time for Get dressed").assertExists()
        rule.onNodeWithText("Give 2 more minutes").performClick()
        rule.waitForIdle()
        assertEquals(listOf("answer h9 120"), b.log)
    }

    @Test fun `times are told in minutes and a run that ended says why`() {
        assertEquals("2 min", RoutineLabels.duration(120))
        assertEquals("1 h 5 min", RoutineLabels.duration(3900))
        assertEquals("45 sec", RoutineLabels.duration(45))
        val ended = FakeRoutines().run.copy(closedAt = "2026-12-22T08:00:00Z", closeReason = RoutineRun.CloseReason.scheduled_end)
        assertEquals("Time was up, 1 step left", RoutineLabels.runNote(ended))
    }
}

package org.famlogic.feature.timers

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.unit.dp
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ShareTimerRequest
import org.famlogic.core.api.models.Timer
import org.famlogic.core.api.models.TimerLap
import org.famlogic.core.api.models.TimerPreset
import org.famlogic.core.timers.NoTimersBackend
import org.famlogic.core.timers.TimerClock
import org.famlogic.core.timers.TimersBackend
import org.famlogic.core.timers.TimersModel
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

private val now = Instant.parse("2026-12-22T07:00:00Z")

class FakeTimers : TimersBackend by NoTimersBackend {
    var timers = listOf(
        Timer("t1", "m-g1", "Pasta", Timer.Kind.timer, Timer.Audience.`private`, 600, Timer.State.running, 600, 0, emptyList(), listOf(Timer.Can.view, Timer.Can.manage, Timer.Can.share), null, now.minusSeconds(60).toString(), now.plusSeconds(540).toString()),
        Timer("t2", "m-g1", "Garden lap", Timer.Kind.stopwatch, Timer.Audience.group, 0, Timer.State.running, 0, 5000, emptyList(), listOf(Timer.Can.view, Timer.Can.manage), null, now.minusSeconds(10).toString(), null, laps = listOf(TimerLap(1, 3000, 3000))),
        Timer("t3", "m-2", "Jonas homework", Timer.Kind.timer, Timer.Audience.`private`, 1200, Timer.State.paused, 900, 0, emptyList(), listOf(Timer.Can.view)),
    )
    val log = mutableListOf<String>()
    override suspend fun list(groupId: String) = timers
    override suspend fun presets(groupId: String) = listOf(TimerPreset("p1", "Tea", 180))
    override suspend fun members(groupId: String) = cedarMembers.associate { it.membershipId to it.displayName }
    override suspend fun create(groupId: String, name: String, stopwatch: Boolean, secs: Int, shared: Boolean) { log += "create $name $stopwatch $secs $shared" }
    override suspend fun act(groupId: String, timerId: String, action: String) { log += "$action $timerId" }
    override suspend fun lap(groupId: String, timerId: String) { log += "lap $timerId" }
    override suspend fun saveResult(groupId: String, timerId: String) { log += "result $timerId" }
    override suspend fun share(groupId: String, timerId: String, member: String, level: ShareTimerRequest.Level) { log += "share $timerId $member ${level.value}" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class TimersTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeTimers) {
        val m = TimersModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { TimersPanel(m, { now }, ticking = false) } } }
    }

    @Test fun `the clock words count to the instants the server holds`() {
        val b = FakeTimers()
        assertEquals("9:00", TimerClock.clock(TimerClock.secsLeft(b.timers[0], now)))
        assertEquals("0:15.00", TimerClock.stopwatch(TimerClock.elapsed(b.timers[1], now)))
        assertEquals("15:00", TimerClock.clock(TimerClock.secsLeft(b.timers[2], now)))
        assertEquals("1:02:03", TimerClock.clock(3723.0))
    }

    @Test fun `timers show their time, state and owner, and the buttons fit the state`() {
        val b = FakeTimers()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithText("9:00").assertExists()
        rule.onNodeWithText("Running \u00B7 Shown to the group").assertExists()
        rule.onNodeWithText("Lap 1: 0:03.00, at 0:03.00").assertExists()
        rule.onNodeWithText("Paused \u00B7 Jonas's").assertExists()
        rule.onNodeWithText("You can watch this one but not change it.").assertExists()
        rule.onNodeWithContentDescription("Pause Pasta").performClick()
        rule.waitForIdle()
        assertEquals("pause t1", b.log.last())
        rule.onNodeWithContentDescription("Lap Garden lap").performClick()
        rule.waitForIdle()
        assertEquals("lap t2", b.log.last())
    }

    @Test fun `a new timer takes minutes and a preset makes one at once`() {
        val b = FakeTimers()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithText("New timer").performClick()
        rule.onNodeWithContentDescription("Name").performTextInput("Homework")
        rule.onNodeWithContentDescription("Minutes").performTextReplacement("1.5")
        rule.onNodeWithText("Make timer").performClick()
        rule.waitForIdle()
        assertEquals("create Homework false 90 false", b.log.last())
        rule.onNodeWithText("Tea, 3:00").performClick()
        rule.waitForIdle()
        assertEquals("create Tea false 180 false", b.log.last())
    }

    @Test fun `sharing lets someone watch or change`() {
        val b = FakeTimers()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Share Pasta").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Watch and change it").performClick()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("share t1 m-2 manage", b.log.last())
    }
}

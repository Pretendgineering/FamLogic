package org.famlogic.feature.wake

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SaveWakeScheduleRequest
import org.famlogic.core.api.models.WakeDay
import org.famlogic.core.api.models.WakeSchedule
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.wake.DayRow
import org.famlogic.core.wake.NoWakeBackend
import org.famlogic.core.wake.WakeBackend
import org.famlogic.core.wake.WakeClock
import org.famlogic.core.wake.WakeDraft
import org.famlogic.core.wake.WakeModel
import org.famlogic.core.wake.WakeNow
import org.famlogic.core.wake.WakePerson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val weekdayTimes = WakeDay(390, 420, 1170) // nearly 06:30, wake 07:00, bedtime 19:30
fun ada(canEdit: Boolean = true, exceptions: Map<String, WakeDay>? = null, travel: String? = null) = WakeSchedule(
    "w1", "m-ada", "Ada", "\u2B50", "#3366aa", "Europe/London",
    (0..4).associate { it.toString() to weekdayTimes } + mapOf("5" to WakeDay(450, 480, 1170), "6" to WakeDay(450, 480, 1170)), canEdit, travel, exceptions,
)

class FakeWake(var schedules: List<WakeSchedule> = listOf(ada()), var offline: Boolean = false) : WakeBackend by NoWakeBackend {
    val log = mutableListOf<String>()
    override suspend fun list(groupId: String): List<WakeSchedule> {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        return schedules
    }
    override suspend fun people(groupId: String) = listOf(WakePerson("m-ada", "Ada Cedar"), WakePerson("m-bo", "Bo Cedar"))
    override suspend fun save(groupId: String, existingId: String?, request: SaveWakeScheduleRequest) {
        log += "save $existingId ${request.subjectId} ${request.label} ${request.icon} ${request.color} ${request.homeZone} travel=${request.travelZone} days=${request.days.keys.sorted()}"
    }
    override suspend fun override(groupId: String, scheduleId: String, day: String, times: WakeDay) { log += "override $scheduleId $day ${times.nearly}/${times.wake}/${times.bedtime}" }
    override suspend fun retire(groupId: String, scheduleId: String) { log += "retire $scheduleId" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class WakeTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: WakeBackend) = WakeModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }).also { it.open("g1") }

    // 22 December 2026 is a Tuesday. London is on UTC in December.
    private fun at(hhmm: String, day: String = "2026-12-22") = Instant.parse("${day}T${hhmm}:00Z")

    @Test fun theThreeStatesFollowTheServersRule() {
        val s = ada()
        assertEquals(WakeNow.State.stay, WakeClock.now(s, at("06:29"))!!.state)
        assertEquals(WakeNow.State.nearly, WakeClock.now(s, at("06:30"))!!.state)
        assertEquals("Nearly time", WakeClock.now(s, at("06:59"))!!.words)
        assertEquals(WakeNow.State.up, WakeClock.now(s, at("07:00"))!!.state)
        assertEquals("Time to get up", WakeClock.now(s, at("19:29"))!!.words)
        assertEquals(WakeNow.State.stay, WakeClock.now(s, at("19:30"))!!.state)
        assertEquals(1440, WakeClock.now(s, at("22:00"))!!.changeAt)
        assertEquals(420, WakeClock.now(s, at("06:45"))!!.changeAt)
    }

    @Test fun weekendsUseTheirOwnTimes() {
        // Saturday 26 December: nearly 07:30, wake 08:00.
        assertEquals(WakeNow.State.stay, WakeClock.now(ada(), at("07:15", "2026-12-26"))!!.state)
        assertEquals(WakeNow.State.up, WakeClock.now(ada(), at("08:00", "2026-12-26"))!!.state)
    }

    @Test fun aOneDayChangeBeatsTheWeekdayAndNothingElse() {
        val s = ada(exceptions = mapOf("2026-12-22" to WakeDay(300, 360, 1200)))
        assertEquals(WakeNow.State.up, WakeClock.now(s, at("06:00"))!!.state)
        assertEquals(WakeNow.State.nearly, WakeClock.now(s, at("06:45", "2026-12-23"))!!.state) // Wednesday's own times
    }

    @Test fun homeTimeStaysUnlessTravelIsChosen() {
        // 05:45 in London is 06:45 in Paris: stay in bed on home time, nearly time on Paris time.
        assertEquals("Europe/London", WakeClock.now(ada(), at("05:45"))!!.zone)
        val paris = WakeClock.now(ada(travel = "Europe/Paris"), at("05:45"))!!
        assertEquals("Europe/Paris", paris.zone)
        assertEquals(WakeNow.State.nearly, paris.state)
    }

    @Test fun noTimesForTheDayGivesNoCue() {
        val weekdaysOnly = ada().copy(days = (0..4).associate { it.toString() to weekdayTimes })
        assertNull(WakeClock.now(weekdaysOnly, at("08:00", "2026-12-26")))
    }

    @Test fun eachStateHasItsOwnWordsAndLine() {
        val s = ada()
        assertEquals("Nearly time at 06:30.", WakeClock.nextLine(WakeClock.now(s, at("05:00"))!!))
        assertEquals("Time to get up at 07:00.", WakeClock.nextLine(WakeClock.now(s, at("06:45"))!!))
        assertEquals("Bedtime at 19:30.", WakeClock.nextLine(WakeClock.now(s, at("12:00"))!!))
        assertEquals("Stay in bed until the morning.", WakeClock.nextLine(WakeClock.now(s, at("21:00"))!!))
    }

    @Test fun aChildSeesOnlyTheirClockAndNoControls() {
        val m = model(FakeWake(listOf(ada(canEdit = false))))
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { WakePanel(m, "m-ada", { at("06:45") }, ticking = false) } } }
        rule.onNodeWithContentDescription("Ada: Nearly time").assertExists()
        rule.onNodeWithText("Time to get up at 07:00.").assertExists()
        rule.onNodeWithText("06:45").assertExists()
        assertEquals(0, rule.onAllNodesWithText("Edit", substring = true).fetchSemanticsNodes().size)
        assertEquals(0, rule.onAllNodesWithText("Retire", substring = true).fetchSemanticsNodes().size)
    }

    @Test fun whenTheServerCannotBeReachedTheLastClockKeepsRunning() {
        val b = FakeWake(listOf(ada(canEdit = false)))
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { WakePanel(m, "m-ada", { at("06:45") }, ticking = false) } } }
        b.offline = true
        m.reload()
        rule.waitForIdle()
        rule.onNodeWithText("Cannot reach the server.").assertExists()
        rule.onNodeWithText("The clock is running from the last times saved on this device.").assertExists()
        rule.onNodeWithContentDescription("Ada: Nearly time").assertExists()
    }

    @Test fun anAdultCanEditAClockAndTheRulesAreTheServers() {
        assertFalse(DayRow(nearly = "07:00", wake = "07:00").toDay() != null)
        assertFalse(DayRow(nearly = "06:30", wake = "07:00", bedtime = "07:00").toDay() != null)
        assertFalse(DayRow(nearly = "06:30", wake = "07:00", bedtime = "24:00").toDay() != null)
        assertNotNull(DayRow().toDay())
        assertFalse(WakeDraft(subject = "m-ada", label = "Ada", homeZone = "Europe/London", days = List(7) { DayRow(on = false) }).valid)
        assertTrue(WakeDraft(subject = "m-ada", label = "Ada", homeZone = "Europe/London").valid)
        assertFalse(WakeDraft(subject = "", label = "Ada", homeZone = "Europe/London").valid)
    }

    @Test fun makingAClock() {
        val b = FakeWake(emptyList())
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { WakePanel(m, "m-g1", { at("06:45") }, ticking = false) } } }
        rule.onNodeWithText("New clock").performClick()
        rule.onNodeWithText("Bo Cedar").performClick()
        rule.onNodeWithContentDescription("Name on the clock").performTextReplacement("Bo")
        assertEquals("m-bo", m.state.value.draft!!.subject)
        rule.onNodeWithText("Save clock").performClick()
        assertEquals(listOf("save null m-bo Bo \u2B50 #3366aa Europe/London travel=null days=[0, 1, 2, 3, 4, 5, 6]"), b.log)
    }

    @Test fun changingOneDay() {
        val b = FakeWake()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { WakePanel(m, "m-g1", { at("06:45") }, ticking = false) } } }
        rule.onNodeWithText("Change one day for Ada").performClick()
        rule.onNodeWithContentDescription("Time to get up").performTextReplacement("08:00")
        rule.onNodeWithContentDescription("Bedtime").performTextReplacement("20:00")
        rule.onNodeWithText("Save for this day").performClick()
        assertEquals(1, b.log.size)
        assertTrue(b.log[0].matches(Regex("override w1 \\d{4}-\\d{2}-\\d{2} 390/480/1200")))
    }
}

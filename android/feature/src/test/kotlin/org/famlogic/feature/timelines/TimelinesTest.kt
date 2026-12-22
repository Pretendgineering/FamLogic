package org.famlogic.feature.timelines

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SaveTimelineRequest
import org.famlogic.core.api.models.Timeline
import org.famlogic.core.api.models.TimelineBlock
import org.famlogic.core.api.models.TimelineNow
import org.famlogic.core.timelines.BlockRow
import org.famlogic.core.timelines.NoTimelinesBackend
import org.famlogic.core.timelines.TimelineDraft
import org.famlogic.core.timelines.TimelinePerson
import org.famlogic.core.timelines.TimelineWords
import org.famlogic.core.timelines.TimelinesBackend
import org.famlogic.core.timelines.TimelinesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakeTimelines(var offline: Boolean = false) : TimelinesBackend by NoTimelinesBackend {
    val log = mutableListOf<String>()
    var timelines = listOf(
        Timeline("t1", "m-g1", "School day", "Europe/London", Timeline.Audience.group, 1, listOf(TimelineBlock(450, 540, "Get ready"), TimelineBlock(1260, 360, "Sleep")), true),
        Timeline("t2", "m-g2", "Joss's evening", "Europe/London", Timeline.Audience.`private`, 1, listOf(TimelineBlock(1080, 1200, "Homework")), false),
    )
    var follows = mapOf("m-g2" to listOf(0, 1, 2, 3, 4))
    override suspend fun list(groupId: String): List<Timeline> {
        if (offline) throw org.famlogic.core.session.ShellProblem("Cannot reach the server.", offline = true)
        return timelines
    }
    override suspend fun now(groupId: String) = TimelineNow("Europe/London", 460, "t1", "School day", TimelineBlock(450, 540, "Get ready"), TimelineBlock(1260, 360, "Sleep"))
    override suspend fun people(groupId: String) = listOf(TimelinePerson("m-g1", "Mira Cedar"), TimelinePerson("m-g2", "Joss Cedar"))
    override suspend fun save(groupId: String, existing: Timeline?, request: SaveTimelineRequest) {
        log += "save ${existing?.id} ${request.name} shared=${request.shared} now=${request.applyNow} ${request.blocks.map { "${it.label} ${it.start}-${it.end}" }}"
    }
    override suspend fun retire(groupId: String, timelineId: String) { log += "retire $timelineId" }
    override suspend fun assignments(groupId: String, timelineId: String) = follows
    override suspend fun assign(groupId: String, timelineId: String, subject: String, weekdays: List<Int>) { log += "assign $timelineId $subject $weekdays" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class TimelinesTest {
    @get:Rule val rule = createComposeRule()
    private fun model(b: TimelinesBackend) = TimelinesModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "Europe/London" }).also { it.open("g1") }

    @Test fun wordsMatchTheWeb() {
        assertEquals("07:30", TimelineWords.hhmm(450))
        assertEquals("00:05", TimelineWords.hhmm(1445))
        assertEquals(450, TimelineWords.minutes("7:30"))
        assertEquals(-1, TimelineWords.minutes("24:00"))
        assertEquals(-1, TimelineWords.minutes("noon"))
        assertEquals("Weekdays", TimelineWords.daysWords(listOf(4, 3, 2, 1, 0)))
        assertEquals("Weekends", TimelineWords.daysWords(listOf(5, 6)))
        assertEquals("Mon, Wed", TimelineWords.daysWords(listOf(2, 0)))
        assertEquals("Every day", TimelineWords.daysWords((0..6).toList()))
        assertEquals("No days", TimelineWords.daysWords(emptyList()))
        assertEquals("21:00 to 06:00 (next morning)", TimelineWords.spanWords(1260, 360))
        assertEquals("07:30 to 09:00", TimelineWords.spanWords(450, 540))
    }

    @Test fun aTimelineNeedsANameAndBlocksThatStartAndEndAtDifferentTimes() {
        assertFalse(TimelineDraft().valid)
        assertTrue(TimelineDraft(name = "Day", rows = listOf(BlockRow("Wake", "07:00", "08:00"))).valid)
        assertFalse(TimelineDraft(name = "Day", rows = listOf(BlockRow("Wake", "07:00", "07:00"))).valid)
        assertFalse(TimelineDraft(name = "Day", rows = listOf(BlockRow("", "07:00", "08:00"))).valid)
        assertFalse(TimelineDraft(name = "Day", rows = listOf(BlockRow("Wake", "7am", "08:00"))).valid)
        assertTrue(TimelineDraft(name = "Night", rows = listOf(BlockRow("Sleep", "21:00", "06:00"))).valid)
    }

    @Test fun theListShowsWhatIsNowAndEachTimelinesBlocks() {
        val m = model(FakeTimelines())
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { TimelinesPanel(m, "m-g1") } } }
        rule.onNodeWithText("Now: Get ready. Next: Sleep at 21:00.").assertExists()
        rule.onNodeWithText("Get ready: 07:30 to 09:00").assertExists()
        rule.onNodeWithText("Sleep: 21:00 to 06:00 (next morning)").assertExists()
        rule.onNodeWithText("Shown to the group", substring = true).assertExists()
        rule.onNodeWithText("Private", substring = true).assertExists()
        rule.onNodeWithText("Joss Cedar's", substring = true).assertExists()
        rule.onNodeWithText("Edit School day").assertExists()
        assertEquals(0, rule.onAllNodesWithTextCount("Edit Joss's evening")) // not theirs to edit
    }

    @Test fun makingATimeline() {
        val b = FakeTimelines()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { TimelinesPanel(m, "m-g1") } } }
        rule.onNodeWithText("New timeline").performClick()
        rule.onNodeWithContentDescription("Name").performTextReplacement("Weekend")
        rule.onNodeWithContentDescription("Words").performTextReplacement("Pancakes")
        rule.onNodeWithText("Show it to everyone in the group").performClick()
        rule.onNodeWithText("Save timeline").performClick()
        assertEquals(listOf("save null Weekend shared=true now=null [Pancakes 420-480]"), b.log)
    }

    @Test fun whoFollowsATimeline() {
        val b = FakeTimelines()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { TimelinesPanel(m, "m-g1") } } }
        rule.onNodeWithText("Who follows School day").performClick()
        rule.onNodeWithText("Joss Cedar").performClick()
        rule.onNodeWithText("Now following on: Weekdays.").assertExists()
        rule.onNodeWithText("Saturday").performClick()
        rule.onNodeWithText("Save").performClick()
        assertEquals(listOf("assign t1 m-g2 [0, 1, 2, 3, 4, 5]"), b.log)
    }

    @Test fun aFailedLoadSaysSo() {
        val m = model(FakeTimelines(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { androidx.compose.foundation.layout.Column { TimelinesPanel(m, "m-g1") } } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
    }

    private fun androidx.compose.ui.test.junit4.ComposeContentTestRule.onAllNodesWithTextCount(t: String) =
        onAllNodesWithText(t, substring = true).fetchSemanticsNodes().size
}

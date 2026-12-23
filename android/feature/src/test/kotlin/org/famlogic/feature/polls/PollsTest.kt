package org.famlogic.feature.polls

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Poll
import org.famlogic.core.api.models.PollList
import org.famlogic.core.api.models.PollOption
import org.famlogic.core.polls.PollForm
import org.famlogic.core.polls.PollWords
import org.famlogic.core.polls.PollsBackend
import org.famlogic.core.polls.PollsModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val at = OffsetDateTime.parse("2026-12-22T08:00:00Z")

private fun poll(id: String, q: String, mine: List<String> = emptyList(), visible: Boolean = false, multiple: Boolean = false, canClose: Boolean = false, allowAdd: Boolean = false) = Poll(
    id = id, revision = 1, hostKind = "", hostId = "b1", owner = "m1", question = q,
    options = listOf(PollOption("o1", "Pasta", "m1", if (visible) 2 else null), PollOption("o2", "Tacos", "m1", if (visible) 1 else null)),
    multiple = multiple, anonymous = false, results = Poll.Results.after_vote, allowAdd = allowAdd, closed = false, created = at,
    voted = mine.isNotEmpty(), myChoices = mine, resultsVisible = visible, canVote = true, canClose = canClose, voterCount = if (visible) 3 else null, sentTo = emptyList(),
)

class FakePolls : PollsBackend {
    val log = mutableListOf<String>()
    var polls = listOf(poll("p1", "What for dinner?", canClose = true, allowAdd = true))
    var canMake = true
    override suspend fun list(groupId: String, hostId: String, hostKind: String) = PollList(canMake, polls)
    override suspend fun create(groupId: String, hostId: String, hostKind: String, form: PollForm): Poll {
        log += "create ${form.question} ${form.options.filter { it.isNotBlank() }} multiple=${form.multiple}"
        return poll("p2", form.question).also { polls = polls + it }
    }
    override suspend fun vote(groupId: String, pollId: String, choices: List<String>): Poll {
        log += "vote $pollId $choices"
        return poll(pollId, "What for dinner?", mine = choices, visible = true, canClose = true, allowAdd = true).also { polls = listOf(it) }
    }
    override suspend fun addOption(groupId: String, pollId: String, text: String): Poll { log += "add $text"; return polls.first() }
    override suspend fun calendars(groupId: String) = listOf("c1" to "Family")
    override suspend fun send(groupId: String, pollId: String, request: org.famlogic.core.api.models.SendPollRequest): Poll {
        log += "send ${request.destination.value} option=${request.optionId} day=${request.day} slot=${request.slot} cal=${request.calendarId} start=${request.start} end=${request.end}"
        return polls.first().copy(sentTo = listOf(if (request.destination.value == "calendar") "calendar" else "meal"))
    }
    override suspend fun close(groupId: String, pollId: String): Poll { log += "close $pollId"; return polls.first().copy(closed = true, canClose = false, canVote = false, resultsVisible = true) }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class PollsTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakePolls) = PollsModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "b1") }
    private fun show(m: PollsModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { PollsBlock(m) } } }

    @Test fun `results stay hidden until the person votes, then show counts`() {
        val b = FakePolls()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("What for dinner?").assertExists()
        rule.onNodeWithText("Results show after you vote.").assertExists()
        rule.onNodeWithText("Pasta").performClick()
        rule.waitForIdle()
        assertEquals("vote p1 [o1]", b.log.last())
        rule.onNodeWithText("2 · 67%", substring = true).assertExists()
        rule.onNodeWithText("Your vote is in. You can change it until the poll closes.").assertExists()
    }

    @Test fun `a poll is made from a question and two options, and closing is offered only when allowed`() {
        val b = FakePolls()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Close poll").performClick()
        rule.waitForIdle()
        assertEquals("close p1", b.log.last())
        rule.onNodeWithText("Make a poll").performClick()
        rule.onNodeWithText("Make poll").performClick()
        assertEquals(0, b.log.count { it.startsWith("create") })
        rule.onNodeWithContentDescription("Question").performTextReplacement("Movie night?")
        rule.onNodeWithContentDescription("Option 1").performTextReplacement("Comedy")
        rule.onNodeWithContentDescription("Option 2").performTextReplacement("Drama")
        rule.onNodeWithText("Make poll").performClick()
        rule.waitForIdle()
        assertEquals("create Movie night? [Comedy, Drama] multiple=false", b.log.last())
    }

    @Test fun `a closed poll sends its winner on to the meal plan or a calendar`() {
        val b = FakePolls()
        b.polls = listOf(poll("p1", "What for dinner?", visible = true, canClose = true).copy(closed = true))
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Send the result on").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("This meal's servings").assertDoesNotExist()
        rule.onNodeWithText("Send").assertIsNotEnabled()
        rule.onNodeWithContentDescription("Day").performTextReplacement("2026-12-25")
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals("send meal option=o1 day=2026-12-25 slot=Dinner cal=null start=null end=null", b.log.last())
        rule.onNodeWithText("Sent to the meal plan.").assertExists()
        m.startSend(b.polls.first())
        m.editSend { it.copy(to = "calendar", start = "2026-12-25 18:00") }
        rule.waitForIdle()
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals("send calendar option=o1 day=null slot=null cal=c1 start=2026-12-25T18:00:00 end=2026-12-25T18:00:00", b.log.last())
    }

    @Test fun `a poll on a meal can set that meal's servings`() {
        val b = FakePolls()
        b.polls = listOf(poll("p1", "How many?", visible = true, canClose = true).copy(closed = true))
        val m = PollsModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "ml1", "meal") }
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Send the result on").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("This meal's servings").performClick()
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals("send meal_servings option=o1 day=null slot=null cal=null start=null end=null", b.log.last())
    }

    @Test fun `a person who cannot make polls and sees none gets nothing`() {
        val b = FakePolls().also { it.polls = emptyList(); it.canMake = false }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Make a poll").assertDoesNotExist()
    }

    @Test fun `words match the web`() {
        assertEquals(67, PollWords.percent(2, 3))
        assertEquals(0, PollWords.percent(null, 3))
        assertEquals(listOf("o1"), PollWords.nextChoices(false, emptyList(), "o1"))
        assertEquals(emptyList<String>(), PollWords.nextChoices(false, listOf("o1"), "o1"))
        assertEquals(listOf("o1", "o2"), PollWords.nextChoices(true, listOf("o1"), "o2"))
    }
}

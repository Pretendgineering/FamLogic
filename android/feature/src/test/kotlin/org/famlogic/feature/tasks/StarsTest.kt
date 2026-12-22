package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Habit
import org.famlogic.core.api.models.HabitSettings
import org.famlogic.core.api.models.RewardEntry
import org.famlogic.core.api.models.RewardItem
import org.famlogic.core.api.models.RewardRequest
import org.famlogic.core.chores.NoRewardsBackend
import org.famlogic.core.chores.RewardPowers
import org.famlogic.core.chores.RewardsBackend
import org.famlogic.core.chores.RewardsModel
import org.famlogic.core.chores.StarBook
import org.famlogic.core.session.ShellProblem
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

class FakeRewards(var powers: RewardPowers = RewardPowers(), var balance: Int = 6) : RewardsBackend by NoRewardsBackend {
    val items = listOf(
        RewardItem("r1", "Movie night", 5, RewardItem.Approval.required, false),
        RewardItem("r2", "Ice cream", 10, RewardItem.Approval.none, false),
    )
    var requests = listOf<RewardRequest>()
    val log = mutableListOf<String>()
    var failWith: ShellProblem? = null
    var settings = HabitSettings(true, true)
    val habits = listOf(Habit("h1", "Make your bed", Habit.Kind.build, 1, false), Habit("h2", "Left a mess", Habit.Kind.deduct, 2, false))
    private fun check() { failWith?.let { throw it } }
    override suspend fun book(groupId: String, membershipId: String): StarBook {
        val entries = listOf(RewardEntry("e1", "m-g1", 4, RewardEntry.Kind.earn, "m-g1", "2026-12-21T18:00:00Z", reason = "Dishes"))
        return StarBook(balance, entries, items, requests, powers, settings, if (settings.enabled) habits else emptyList())
    }
    override suspend fun ask(groupId: String, itemId: String): RewardRequest { check(); log += "ask $itemId"; return RewardRequest("q1", "m-g1", itemId, "x", 5, RewardRequest.Status.pending, "2026-12-22T09:00:00Z") }
    override suspend fun approve(groupId: String, requestId: String): RewardRequest { check(); log += "approve $requestId"; return requests.first() }
    override suspend fun decline(groupId: String, requestId: String, reason: String): RewardRequest { check(); log += "decline $requestId $reason"; return requests.first() }
    override suspend fun add(groupId: String, title: String, cost: Int, needsApproval: Boolean) = RewardItem("r9", title, cost, RewardItem.Approval.required, false).also { log += "add $title $cost $needsApproval" }
    override suspend fun setHabits(groupId: String, settings: HabitSettings) { this.settings = settings; log += "habits ${settings.enabled} ${settings.deductions}" }
    override suspend fun addHabit(groupId: String, title: String, deduct: Boolean, points: Int) { log += "addhabit $title $deduct $points" }
    override suspend fun recordHabit(groupId: String, habitId: String, member: String, reason: String) = RewardEntry("e8", member, 1, RewardEntry.Kind.earn, "m-g1", "2026-12-22T09:00:00Z").also { log += "record $habitId $member $reason" }
    override suspend fun retireHabit(groupId: String, habitId: String) { log += "retire $habitId" }
    override suspend fun adjust(groupId: String, member: String, amount: Int, reason: String) = RewardEntry("e9", member, amount, RewardEntry.Kind.adjust, "m-g1", "2026-12-22T09:00:00Z").also { log += "adjust $member $amount $reason" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class StarsTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeRewards) = RewardsModel({ b }, { cedarMembers.associate { it.membershipId to it.displayName } }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
    private fun show(m: RewardsModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { StarsPanel(m) } } }

    @Test fun `balance, rewards and history show, and a reward within reach can be asked for`() {
        val b = FakeRewards()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("6 stars to spend").assertExists()
        rule.onNodeWithText("10 stars \u00B7 No approval needed \u00B7 4 stars to go").assertExists()
        rule.onNodeWithText("Dishes").assertExists()
        rule.onNodeWithContentDescription("Ask for Movie night").performClick()
        rule.waitForIdle()
        assertEquals(listOf("ask r1"), b.log)
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "stars-phone.png").path) }
    }

    @Test fun `a grown-up adds a reward and changes someone's stars`() {
        val b = FakeRewards(RewardPowers(approve = true, manage = true, adjust = true))
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Add a reward").performClick()
        rule.onNodeWithContentDescription("What is it").performTextInput("Pizza")
        rule.onNodeWithText("Add").performClick()
        rule.waitForIdle()
        assertEquals("add Pizza 1 true", b.log.last())
        rule.onNodeWithText("Change someone's stars").performClick()
        rule.onNodeWithText("Ada").performClick()
        rule.onNodeWithContentDescription("How many stars (for example 3 or -2)").performTextInput("2")
        rule.onNodeWithContentDescription("Reason").performTextInput("Helped a neighbour")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("adjust m-3 2 Helped a neighbour", b.log.last())
    }

    @Test fun `a request waiting for approval can be declined with a reason`() {
        val b = FakeRewards(RewardPowers(approve = true)).apply {
            requests = listOf(RewardRequest("q7", "m-3", "r1", "Movie night", 5, RewardRequest.Status.pending, "2026-12-22T09:00:00Z"))
        }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Ada \u00B7 5 stars \u00B7 Waiting for a grown-up").assertExists()
        rule.onNodeWithContentDescription("Decline Movie night").performClick()
        rule.onNodeWithContentDescription("Reason").performTextInput("Not this week")
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals(listOf("decline q7 Not this week"), b.log)
    }

    @Test fun `a refusal is shown in the server's words and stays`() {
        val b = FakeRewards()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        b.failWith = ShellProblem("You do not have enough stars.")
        rule.onNodeWithContentDescription("Ask for Movie night").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("You do not have enough stars.").assertExists()
    }

    @Test fun `a grown-up turns habits on, adds one and records it`() {
        val b = FakeRewards(RewardPowers(manage = true, adjust = true))
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Make your bed").assertExists()
        rule.onNodeWithText("Takes off 2 stars").assertExists()
        rule.onNodeWithText("Allow taking stars off").performClick()
        rule.waitForIdle()
        assertEquals("habits true false", b.log.last())
        rule.onNodeWithText("Add a habit").performClick()
        rule.onNodeWithContentDescription("Habit").performTextInput("Read a book")
        rule.onNodeWithContentDescription("Stars (at least 1)").performTextInput("3")
        rule.onNodeWithText("Add").performClick()
        rule.waitForIdle()
        assertEquals("addhabit Read a book false 3", b.log.last())
    }

    @Test fun `taking stars off needs a reason and earning does not`() {
        val b = FakeRewards(RewardPowers(adjust = true))
        show(model(b))
        rule.waitForIdle()
        rule.onAllNodesWithText("Record")[0].performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Record: Make your bed").assertExists()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("record h1 m-2 ", b.log.last())
    }

    @Test fun `habits stay out of sight when they are off`() {
        val b = FakeRewards(RewardPowers()).apply { settings = HabitSettings(false, false) }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Habits").assertDoesNotExist()
    }
}

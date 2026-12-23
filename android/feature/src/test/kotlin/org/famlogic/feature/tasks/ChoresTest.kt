package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChoreCompletion
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.ChoreTrade
import org.famlogic.core.api.models.PendingChoreCredit
import org.famlogic.core.chores.ChoresBackend
import org.famlogic.core.chores.ChoresModel
import org.famlogic.core.chores.NoChoresBackend
import org.famlogic.core.chores.TradeAnswer
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.cedarMembers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

fun occurrence(
    id: String, title: String, status: ChoreOccurrence.Status = ChoreOccurrence.Status.`open`, mode: ChoreOccurrence.Mode = ChoreOccurrence.Mode.shared,
    assignee: String? = null, stars: Int? = null, completion: ChoreCompletion? = null,
) = ChoreOccurrence(
    id = id, choreId = "c-$id", title = title, key = "k-$id", status = status, startsAt = "2026-12-22T08:00:00Z", dueAt = "2026-12-22T18:00:00Z",
    opensAt = "2026-12-22T06:00:00Z", mode = mode, stars = stars, assignee = assignee, completion = completion,
)

class FakeChores : ChoresBackend by NoChoresBackend {
    var open = mutableListOf(
        occurrence("o1", "Dishes", mode = ChoreOccurrence.Mode.shared, stars = 2),
        occurrence("o2", "Feed the cat", mode = ChoreOccurrence.Mode.`open`),
        occurrence("o3", "Take out the bins", mode = ChoreOccurrence.Mode.fixed, assignee = "m-g1"),
    )
    var tradeList = listOf<ChoreTrade>()
    var credits = listOf<PendingChoreCredit>()
    var failWith: ShellProblem? = null
    val log = mutableListOf<String>()

    private fun check() { failWith?.let { throw it } }
    override suspend fun members(groupId: String) = cedarMembers
    override suspend fun occurrences(groupId: String, done: Boolean) = if (done) emptyList() else open.toList()
    override suspend fun trades(groupId: String) = tradeList
    override suspend fun pending(groupId: String) = credits
    override suspend fun complete(groupId: String, occurrenceId: String): ChoreOccurrence { check(); log += "done $occurrenceId"; open.removeAll { it.id == occurrenceId }; return occurrence(occurrenceId, "x") }
    override suspend fun claim(groupId: String, occurrenceId: String): ChoreOccurrence {
        check(); log += "claim $occurrenceId"
        open = open.map { if (it.id == occurrenceId) it.copy(assignee = "m-g1") else it }.toMutableList()
        return occurrence(occurrenceId, "x")
    }
    override suspend fun offer(groupId: String, occurrenceId: String, recipient: String, amount: Int): ChoreTrade { check(); log += "offer $occurrenceId $recipient $amount"; return trade("t1") }
    override suspend fun answer(groupId: String, tradeId: String, answer: TradeAnswer): ChoreTrade { check(); log += "$answer $tradeId"; return trade(tradeId) }
    override suspend fun approveCredit(groupId: String, occurrenceId: String): ChoreOccurrence { check(); log += "approve $occurrenceId"; return occurrence(occurrenceId, "x") }
    override suspend fun makeChore(groupId: String, spec: org.famlogic.core.chores.NewChoreSpec) { check(); madeKinds = "${spec.onlyKinds} ${spec.exceptKinds} ${spec.essential}"; log += "make ${spec.title} ${spec.mode.value} ${spec.members} ${spec.rule} ${spec.start} ${spec.dueAfterMinutes} ${spec.stars} ${spec.requiresApproval}" }
    var canFair = true
    override suspend fun dayKinds(groupId: String) = listOf("d-school" to "School day", "d-away" to "Away")
    var saved: org.famlogic.core.api.models.ChoreSettings? = null
    override suspend fun choreSettings(groupId: String, choreId: String) = org.famlogic.core.api.models.ChoreSettings(
        mode = org.famlogic.core.api.models.ChoreSettings.Mode.individual, members = listOf("m-2"), zone = "Europe/London", start = "2026-12-22T09:00:00", rule = "FREQ=DAILY",
        dueAfterMinutes = 60, stars = 2, requiresApproval = false, onlyKinds = listOf("d-school"),
    )
    override suspend fun saveChoreSettings(groupId: String, choreId: String, settings: org.famlogic.core.api.models.ChoreSettings) { check(); saved = settings; log += "save $choreId" }
    var madeKinds = ""
    override suspend fun canSeeFairness(groupId: String, membershipId: String) = canFair
    override suspend fun setMeasure(groupId: String, measure: String) { log += "measure $measure" }
    override suspend fun fairness(groupId: String, week: String, measure: String): org.famlogic.core.api.models.ChoreFairness {
        log += "fairness $week $measure"
        return org.famlogic.core.api.models.ChoreFairness(week, week, org.famlogic.core.api.models.ChoreFairness.Measure.entries.first { it.value == measure.ifEmpty { "count" } }, listOf(
            org.famlogic.core.api.models.ChoreShare("m-g1", 5, 4, 1, 4, 0, 7),
            org.famlogic.core.api.models.ChoreShare("m-3", 3, 3, 0, 3, 2, 5),
        ))
    }
    override suspend fun declineCredit(groupId: String, occurrenceId: String, reason: String): ChoreOccurrence { check(); log += "decline $occurrenceId $reason"; return occurrence(occurrenceId, "x") }
}

fun trade(id: String, status: ChoreTrade.Status = ChoreTrade.Status.offered, offerer: String = "m-2", recipient: String = "m-g1") = ChoreTrade(
    id = id, occurrenceId = "o9", choreId = "c9", title = "Vacuum", offerer = offerer, recipient = recipient, status = status, needsGuardian = false,
    createdAt = "2026-12-22T07:00:00Z", expiresAt = "2026-12-23T07:00:00Z", responsible = offerer, amount = 3,
)

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class ChoresTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeChores) = ChoresModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
    private fun show(m: ChoresModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ChoresPanel(m) } } }

    @Test fun `ticking a chore finishes it and it leaves the list`() {
        val b = FakeChores()
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Dishes").assertExists()
        rule.onNodeWithContentDescription("Done: Dishes").performClick()
        rule.waitForIdle()
        assertEquals(listOf("done o1"), b.log)
        rule.onNodeWithText("Dishes").assertDoesNotExist()
    }

    @Test fun `an open chore can be claimed and one that is mine can be traded`() {
        val b = FakeChores()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Claim Feed the cat").performClick()
        rule.waitForIdle()
        assertEquals(listOf("claim o2"), b.log)
        rule.onNodeWithContentDescription("Trade Take out the bins").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Jonas").performClick()
        rule.onNodeWithContentDescription("Stars you pay them when it is done (0 for none)").performTextInput("2")
        rule.onNodeWithText("Offer").performClick()
        rule.waitForIdle()
        assertEquals("offer o3 m-2 2", b.log.last())
    }

    @Test fun `a trade offered to me can be accepted`() {
        val b = FakeChores().apply { tradeList = listOf(trade("t1")) }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Jonas offers Vacuum for 3 stars to you").assertExists()
        rule.onNodeWithContentDescription("Accept: Vacuum").performClick()
        rule.waitForIdle()
        assertEquals(listOf("Accept t1"), b.log)
    }

    @Test fun `a grown-up approves or declines stars with a reason`() {
        val b = FakeChores().apply {
            credits = listOf(PendingChoreCredit("o5", "c5", "Laundry", "cp1", listOf("m-3"), starsPending = true, bonusPending = false, at = "2026-12-22T09:00:00Z", stars = 4))
        }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText("Done by Ada \u00B7 4 stars").assertExists()
        rule.onNodeWithContentDescription("Decline Laundry").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Send").assertExists()
        rule.onNodeWithContentDescription("Reason").performTextInput("Not folded")
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals(listOf("decline o5 Not folded"), b.log)
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "chores-phone.png").path) }
    }

    @Test fun `a refusal is shown in the server's words`() {
        val b = FakeChores().apply { failWith = null }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        b.failWith = ShellProblem("You cannot finish that chore.")
        rule.onNodeWithContentDescription("Done: Dishes").performClick()
        rule.waitForIdle()
        assertEquals("You cannot finish that chore.", m.state.value.error)
        rule.onNodeWithText("You cannot finish that chore.").assertExists()
        assertEquals(1, m.state.value.occurrences.count { it.id == "o1" })
    }

    @Test fun `a chore is made with who does it, how often and what it pays`() {
        val b = FakeChores()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("New chore").performClick()
        rule.onNodeWithContentDescription("What needs doing").performTextInput("Water the plants")
        rule.onNodeWithText("One person").performClick()
        rule.onNodeWithContentDescription("Ada").performClick()
        rule.onNodeWithText("Every week").performClick()
        rule.onNodeWithContentDescription("Stars for doing it (0 for none)").performTextInput("3")
        rule.onNodeWithText("Make the chore").performClick()
        rule.waitForIdle()
        assertTrue(b.log.last().startsWith("make Water the plants fixed [m-3] FREQ=WEEKLY "))
        assertTrue(b.log.last().endsWith(" 1440 3 false"))
    }

    @Test fun `a chore can follow kinds of day and be marked essential`() {
        val b = FakeChores()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("New chore").performClick()
        rule.onNodeWithContentDescription("What needs doing").performTextInput("Homework")
        rule.onNodeWithText("Each person").performClick()
        rule.onNodeWithContentDescription("Ada").performClick()
        rule.onNodeWithContentDescription("Only on these kinds of day (none ticked means every day): School day").performClick()
        rule.onNodeWithContentDescription("Not on these kinds of day: Away").performClick()
        rule.onNodeWithContentDescription(org.famlogic.core.chores.ChoreLabels.ESSENTIAL).performClick()
        rule.onNodeWithText("Make the chore").performClick()
        rule.waitForIdle()
        assertEquals("[d-school] [d-away] true", b.madeKinds)
    }

    @Test fun `the Days button changes only the three day fields`() {
        val b = FakeChores()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Days for Dishes").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Days for Dishes").assertExists()
        rule.onNodeWithContentDescription("Not on days that are: Away").performClick()
        rule.onNodeWithContentDescription("Only on days that are (none ticked means every day): School day").performClick()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        val saved = b.saved!!
        assertEquals(emptyList<String>(), saved.onlyKinds)
        assertEquals(listOf("d-away"), saved.exceptKinds)
        assertEquals(false, saved.essential)
        assertEquals(2, saved.stars)
        assertEquals("Europe/London", saved.zone)
        assertEquals(org.famlogic.core.api.models.ChoreSettings.Mode.individual, saved.mode)
    }

    @Test fun `making a chore needs people when it is for named people and one person when fixed`() {
        val c = org.famlogic.core.chores.NewChore(title = "Bins", start = "2026-12-23 09:00", mode = org.famlogic.core.api.models.ChoreSettings.Mode.fixed)
        assertEquals(false, c.valid)
        assertEquals(true, c.copy(who = listOf("m-2")).valid)
        assertEquals(false, c.copy(who = listOf("m-2", "m-3")).valid)
        assertEquals(true, c.copy(mode = org.famlogic.core.api.models.ChoreSettings.Mode.shared).valid)
    }

    @Test fun `fairness is told in plain words and days away are not held against anyone`() {
        val l = org.famlogic.core.chores.FairnessLabels
        assertEquals("4 of 5 done, 1 missed", l.shareLine(org.famlogic.core.api.models.ChoreShare("m-g1", 5, 4, 1, 4, 0, 7)))
        assertEquals("3 of 3 done, 2 days away", l.shareLine(org.famlogic.core.api.models.ChoreShare("m-3", 3, 3, 0, 3, 2, 5)))
        assertEquals("1 minute", l.valueText("minutes", 1))
        assertEquals("5 stars", l.valueText("stars", 5))
        assertEquals(java.time.LocalDate.of(2026, 12, 21), l.mondayOf(java.time.LocalDate.of(2026, 12, 27)))
    }

    @Test fun `a grown-up sees the week and can change what is counted`() {
        val b = FakeChores()
        val scope = CoroutineScope(Dispatchers.Unconfined)
        val m = model(b)
        val f = org.famlogic.core.chores.FairnessModel({ b }, { cedarMembers.associate { it.membershipId to it.displayName } }, scope, { java.time.LocalDate.of(2026, 12, 22) })
        f.open("g1", "m-g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ChoresPanel(m, null, f) } } }
        rule.waitForIdle()
        rule.onNodeWithText("Fairness").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Week of 21 December").assertExists()
        rule.onNodeWithText("Mira \u00B7 4 chores").assertExists()
        rule.onNodeWithText("3 of 3 done, 2 days away").assertExists()
        rule.onNodeWithText("Time spent").performClick()
        rule.waitForIdle()
        assertEquals("fairness 2026-12-21 minutes", b.log.last())
    }

    @Test fun `someone who does not hand out chores does not see fairness`() {
        val b = FakeChores().apply { canFair = false }
        val f = org.famlogic.core.chores.FairnessModel({ b }, { emptyMap() }, CoroutineScope(Dispatchers.Unconfined), { java.time.LocalDate.of(2026, 12, 22) })
        f.open("g1", "m-3")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ChoresPanel(model(b), null, f) } } }
        rule.waitForIdle()
        rule.onNodeWithText("Fairness").assertDoesNotExist()
    }

    @Test fun failedLoadDoesNotSayThereIsNothingToDo() {
        val b = object : ChoresBackend by NoChoresBackend {
            override suspend fun occurrences(groupId: String, done: Boolean): List<ChoreOccurrence> =
                throw org.famlogic.core.session.ShellProblem("No connection to the server.", offline = true)
        }
        val m = ChoresModel({ b }, kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.Unconfined)).also { it.open("g1", "m-g1") }
        rule.setContent { FamTheme(UiPrefs()) { ChoresPanel(m) } }
        rule.onNodeWithText("No connection to the server.", substring = true).assertExists()
        rule.onAllNodesWithText("Nothing to do right now", substring = true).assertCountEquals(0)
    }
}

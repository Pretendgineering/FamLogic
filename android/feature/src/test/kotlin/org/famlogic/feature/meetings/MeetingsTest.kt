package org.famlogic.feature.meetings

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Meeting
import org.famlogic.core.api.models.MeetingItem
import org.famlogic.core.api.models.MeetingItemInput
import org.famlogic.core.api.models.MeetingJob
import org.famlogic.core.api.models.MeetingPlanned
import org.famlogic.core.api.models.MeetingPreview
import org.famlogic.core.api.models.MeetingSettings
import org.famlogic.core.api.models.MeetingStanding
import org.famlogic.core.meetings.MeetingsBackend
import org.famlogic.core.meetings.MeetingsModel
import org.famlogic.core.meetings.NoMeetingsBackend
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import androidx.compose.foundation.layout.padding
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** A meeting kept in memory the way the server keeps it: the same job is made into a task once. */
private fun item(id: String, title: String, text: String = "", notes: String = "", jobs: List<MeetingJob> = emptyList()) =
    MeetingItem(standing = "", carried = false, id = id, title = title, text = text, notes = notes, jobs = jobs)

private fun meeting(title: String, state: Meeting.State, items: List<MeetingItem>, can: List<String>, scheduled: String = "", minutes: String = "") =
    Meeting(id = "mt1", revision = 1, title = title, scheduled = scheduled, state = state, organizer = "m1", chair = "m1", items = items, minutes = minutes, endedAt = "", can = can)

class FakeMeetings(var can: List<String> = listOf("run", "volunteer")) : MeetingsBackend by NoMeetingsBackend {
    val log = mutableListOf<String>()
    var meeting: Meeting? = null
    override suspend fun list(groupId: String) = listOfNotNull(meeting)
    override suspend fun members(groupId: String) = mapOf("m1" to "Mira Cedar", "m2" to "Joss Cedar")
    override suspend fun create(groupId: String, title: String, scheduled: String, topics: List<String>): Meeting {
        log += "create $title $scheduled $topics"
        return meeting(title, Meeting.State.planned, topics.mapIndexed { i, t -> item("i$i", t) }, can, scheduled).also { meeting = it }
    }
    override suspend fun start(groupId: String, meetingId: String) = meeting!!.copy(state = Meeting.State.running).also { meeting = it; log += "start" }
    override suspend fun update(groupId: String, meeting: Meeting, items: List<MeetingItemInput>?, minutes: String?): Meeting {
        log += "update items=${items?.map { it.title + ":" + it.notes + ":" + it.jobs?.map { j -> j.text + "@" + j.assignee } }} minutes=$minutes"
        val next = meeting.copy(
            revision = meeting.revision + 1,
            minutes = minutes ?: meeting.minutes,
            items = items?.map { i -> item(i.id ?: "new", i.title, i.text ?: "", i.notes ?: "", (i.jobs ?: emptyList()).mapIndexed { n, j -> MeetingJob(j.id ?: "j$n", j.text, j.assignee ?: "", j.due ?: "", false) }) } ?: meeting.items,
        )
        this.meeting = next
        return next
    }
    override suspend fun volunteer(groupId: String, meetingId: String, jobId: String, take: Boolean): Meeting {
        log += "volunteer $jobId $take"
        val m = meeting!!
        return m.copy(items = m.items.map { i -> i.copy(jobs = i.jobs.map { if (it.id == jobId) it.copy(assignee = if (take) "m2" else "") else it }) }).also { meeting = it }
    }
    override suspend fun preview(groupId: String, meetingId: String): MeetingPreview {
        val jobs = meeting!!.items.flatMap { i -> i.jobs.map { i.id to it } }
        return MeetingPreview(jobs.filter { it.second.assignee.isNotEmpty() }.map { MeetingPlanned(it.first, it.second.id, it.second.text, it.second.assignee, "", false) },
            jobs.filter { it.second.assignee.isEmpty() }.map { MeetingPlanned(it.first, it.second.id, it.second.text, "", "", false) }, meeting!!.minutes)
    }
    override suspend fun end(groupId: String, meetingId: String, accept: List<String>) = meeting!!.copy(state = Meeting.State.ended).also { meeting = it; log += "end $accept" }
    override suspend fun delete(groupId: String, meetingId: String) { log += "delete"; meeting = null }
    var settings = MeetingSettings(revision = 3, chairChore = "", standing = listOf(MeetingStanding(title = "Calendar check", id = "s1")))
    override suspend fun setChair(groupId: String, meeting: Meeting, chair: String) = meeting.copy(revision = meeting.revision + 1, chair = chair).also { this.meeting = it; log += "chair $chair" }
    override suspend fun settings(groupId: String) = settings
    override suspend fun saveSettings(groupId: String, base: MeetingSettings, chairChore: String, standing: List<MeetingStanding>): MeetingSettings {
        log += "settings rev=${base.revision} chore=$chairChore standing=${standing.map { it.title + ":" + it.id }}"
        return base.copy(revision = base.revision + 1, chairChore = chairChore, standing = standing).also { settings = it }
    }
    override suspend fun choreChoices(groupId: String) = listOf("c1" to "Dishes")
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class MeetingsTest {
    @get:Rule val rule = createComposeRule()

    @Test fun aMeetingIsPlannedRunAndClosedWithOneTaskPerNamedJob() {
        val fake = FakeMeetings()
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { org.famlogic.feature.meetings.MeetingsPanel(model, "m1", listOf("m1" to "Mira Cedar", "m2" to "Joss Cedar")) } } }
        rule.onNodeWithText("No meetings yet. Plan one with a few topics, then click through them together.").assertExists()
        rule.onNodeWithText("Plan a meeting").performClick()
        rule.onNodeWithContentDescription("Title").performTextReplacement("Weekend plans")
        rule.onNodeWithContentDescription("Topics, one on each line").performTextReplacement("Chores\nHoliday")
        rule.onNodeWithText("Plan it").performClick()
        rule.waitForIdle()
        assertEquals("create Weekend plans  [Chores, Holiday]", fake.log.first())
        rule.onNodeWithText("Topic 1 of 2").assertExists()
        rule.onNodeWithText("Start the meeting").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Add a job").performTextReplacement("Wash the car")
        rule.onNodeWithText("Add job").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Wash the car: open").assertExists()
        rule.onNodeWithText("I'll do it").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Wash the car: Joss Cedar").assertExists()
        rule.onNodeWithText("Finish").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Finish the meeting").assertExists()
        rule.onNodeWithText("Wash the car: Joss Cedar").assertExists()
        rule.onNodeWithText("Close the meeting").performClick()
        rule.waitForIdle()
        assertTrue(fake.log.last().startsWith("end [j0"))
        rule.onNodeWithText("Finished").assertExists()
        rule.onNodeWithText("No minutes were written.").assertExists()
    }

    @Test fun someoneWhoCannotRunOnlySeesJobsAndTakesOne() {
        val fake = FakeMeetings(can = listOf("volunteer"))
        fake.meeting = meeting("Dinner chat", Meeting.State.running, listOf(item("i0", "Menu", jobs = listOf(MeetingJob("j0", "Shop", "", "", false)))), fake.can)
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { org.famlogic.feature.meetings.MeetingsPanel(model, "m2") } } }
        rule.onNodeWithText("Dinner chat").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Finish").assertDoesNotExist()
        rule.onNodeWithText("Add job").assertDoesNotExist()
        rule.onNodeWithText("Shop: open").assertExists()
        rule.onNodeWithText("I'll do it").performClick()
        rule.waitForIdle()
        assertEquals("volunteer j0 true", fake.log.last())
    }

    @Test fun aRefusalShowsInPlainWordsAndNothingIsLost() {
        val fake = object : MeetingsBackend by FakeMeetings() {
            override suspend fun create(groupId: String, title: String, scheduled: String, topics: List<String>): Meeting =
                throw org.famlogic.core.session.ShellProblem("You may not plan meetings in this group.")
        }
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { org.famlogic.feature.meetings.MeetingsPanel(model, "m1") } } }
        rule.onNodeWithText("Plan a meeting").performClick()
        rule.onNodeWithContentDescription("Title").performTextReplacement("Nope")
        rule.onNodeWithText("Plan it").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("You may not plan meetings in this group.").assertExists()
        rule.onNodeWithContentDescription("Title").assertExists()
    }

    @Test fun aRunningMeetingPicture() {
        val fake = FakeMeetings()
        fake.meeting = meeting("Weekend plans", Meeting.State.running, listOf(
            item("i0", "Chores", "Who does what before Saturday", "Dishes rota agreed", listOf(MeetingJob("j0", "Wash the car", "m2", "", false), MeetingJob("j1", "Tidy the garage", "", "", false))),
            item("i1", "Holiday")), fake.can)
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        model.openMeeting(fake.meeting!!)
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column(androidx.compose.ui.Modifier.padding(org.famlogic.core.ui.Fam.space(3))) { org.famlogic.feature.meetings.MeetingsPanel(model, "m1", listOf("m1" to "Mira Cedar", "m2" to "Joss Cedar")) } } }
        rule.waitForIdle()
        val out = java.io.File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots"); out.mkdirs()
        rule.onRoot().captureRoboImage(java.io.File(out, "meetings-running-phone.png").path)
    }

    @Test fun theChairShowsAndAPlannerCanChangeIt() {
        val fake = FakeMeetings()
        fake.meeting = meeting("Weekend plans", Meeting.State.planned, listOf(item("i0", "Chores")), fake.can)
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { MeetingsPanel(model, "m1", listOf("m1" to "Mira Cedar", "m2" to "Joss Cedar")) } } }
        rule.onNodeWithText("Weekend plans").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Chair: Mira Cedar").assertExists()
        rule.onNodeWithText("Change the chair").assertExists()
        // The first Joss Cedar choice is the chair list; a second one below picks who does a job.
        rule.onAllNodesWithText("Joss Cedar")[0].performClick()
        rule.waitForIdle()
        assertEquals("chair m2", fake.log.last())
        rule.onNodeWithText("Chair: Joss Cedar").assertExists()
    }

    @Test fun standingTopicsAndTheChairChoreAreSetUpAndKeepTheirIds() {
        val fake = FakeMeetings()
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { MeetingsPanel(model, "m1") } } }
        rule.onNodeWithText("Set up").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Set up meetings").assertExists()
        rule.onNodeWithContentDescription("Topics for every meeting, one on each line").performTextReplacement("Calendar check\nWho needs a lift")
        rule.onNodeWithText("Dishes").performClick()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("settings rev=3 chore=c1 standing=[Calendar check:s1, Who needs a lift:null]", fake.log.last())
        rule.onNodeWithText("Family meetings").assertExists()
    }

    @Test fun standingAndCarriedTopicsAreLabelled() {
        val fake = FakeMeetings()
        fake.meeting = meeting("Weekend plans", Meeting.State.planned, listOf(item("i0", "Calendar check").copy(standing = "s1"), item("i1", "Holiday").copy(carried = true)), fake.can)
        val model = MeetingsModel({ fake }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { androidx.compose.foundation.layout.Column { MeetingsPanel(model, "m1") } } }
        rule.onNodeWithText("Weekend plans").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Every meeting").assertExists()
        rule.onNodeWithText("Next topic").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("From the last meeting").assertExists()
    }
}

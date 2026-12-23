package org.famlogic.feature.tasks

import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.filter
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.api.models.Task
import org.famlogic.core.tasks.Editing
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.tasks.TasksState
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.SchemePref
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeTasks
import org.famlogic.feature.shell.cedarMembers
import org.famlogic.feature.shell.cedarTasks
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class TasksTest {
    @get:Rule val rule = createComposeRule()
    init { java.util.TimeZone.setDefault(java.util.TimeZone.getTimeZone("UTC")) }
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun model(backend: FakeTasks = FakeTasks()) = TasksModel({ backend }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    private fun show(m: TasksModel, prefs: UiPrefs = UiPrefs(), dark: Boolean = false) = rule.setContent {
        FamTheme(prefs, systemDark = dark) {
            val s by m.state.collectAsState()
            TasksScreen(s, m, "Cedar family")
        }
    }

    private fun assertShown(text: String, n: Int) = rule.onAllNodesWithText(text, useUnmergedTree = true).assertCountEquals(n)

    private fun shot(name: String) {
        out.mkdirs()
        rule.onRoot().captureRoboImage(File(out, "$name.png").path)
    }

    @Test fun tabsShowTheirOwnKinds() {
        val m = model()
        show(m)
        rule.waitForIdle()
        assertShown("Book the dentist", 1)
        assertShown("Pack for the lake", 0)
        m.selectTab(TaskTab.Checklists)
        rule.waitForIdle()
        assertShown("Pack for the lake", 1)
        assertShown("Towels", 1)
    }

    @Test fun aTaskAskedForByIdOpensOnItsOwnTab() {
        val m = TasksModel({ FakeTasks() }, CoroutineScope(Dispatchers.Unconfined))
        m.reveal("t4")
        m.open("g1")
        assertEquals(TaskTab.Chores, m.state.value.tab)
        assertEquals("t4", (m.state.value.editing as Editing.Existing).task.id)
        val other = model()
        other.reveal("missing")
        assertEquals(null, other.state.value.editing)
    }

    @Test fun tickingATaskTellsTheServer() {
        val backend = FakeTasks()
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Complete Book the dentist").performClick()
        rule.waitForIdle()
        assertEquals(org.famlogic.core.api.models.Task.Status.done, backend.tasks.first { it.id == "t1" }.status)
    }

    @Test fun quickAddCreatesATask() {
        val backend = FakeTasks()
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Add a task").performTextInput("Buy stamps")
        rule.onAllNodesWithText("Add").filterToClickable().performClick()
        rule.waitForIdle()
        assertEquals(listOf("Buy stamps"), backend.created.map { it.title })
        assertShown("Buy stamps", 1)
    }

    @Test fun deleteAsksFirstAndSaysItIsRecoverable() {
        val backend = FakeTasks()
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        m.askDelete(backend.tasks.first())
        rule.waitForIdle()
        rule.onNodeWithText("goes to the recycle bin, where it can be restored.", substring = true).assertExists()
        assertTrue(backend.deleted.isEmpty())
        rule.onAllNodesWithText("Delete").filterToClickable().performClick()
        rule.waitForIdle()
        assertEquals(listOf("t1"), backend.deleted)
    }

    @Test fun aRefusedChangeShowsPlainWordsAndReloads() {
        val backend = FakeTasks()
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        backend.failWith = ShellProblem("You do not have permission to change this task.")
        rule.onNodeWithContentDescription("Complete Book the dentist").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("You do not have permission to change this task.").assertExists()
    }

    @Test fun editorSavesAndRejectsABadDueTime() {
        val backend = FakeTasks()
        val m = model(backend)
        m.edit(Editing.New)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Title").performTextInput("Plan the picnic")
        rule.onNodeWithText("More options").performClick()
        rule.onNodeWithContentDescription("Due").performTextInput("tomorrow")
        rule.onAllNodesWithText("Save").filterToClickable().performClick()
        rule.waitForIdle()
        assertTrue(backend.created.isEmpty())
        rule.onNodeWithText("Write the due time like 2026-12-24 18:00", substring = true).assertExists()
    }

    @Test fun remindersCanBeLimitedToKindsOfDayAndTheHeldDaysShowWithoutNamingAKind() {
        val backend = FakeTasks()
        backend.kinds = listOf("k1" to "School day", "k2" to "Sick day")
        backend.held = listOf("2026-12-24T09:00:00Z")
        val m = model(backend)
        val t1 = cedarTasks.first { it.id == "t1" }.copy(reminders = listOf(15), onlyKinds = listOf("k1"))
        m.edit(Editing.Existing(t1))
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Held for you because of your kind of day: 2026-12-24.").assertExists()
        rule.onNodeWithContentDescription("Do not remind on Sick day").performClick()
        rule.onNodeWithContentDescription("Remind 60 minutes before").performClick()
        rule.onAllNodesWithText("Save").filterToClickable().performClick()
        rule.waitForIdle()
        val d = backend.edits.single()
        assertEquals(listOf(15, 60), d.reminders)
        assertEquals(listOf("k1"), d.onlyKinds)
        assertEquals(listOf("k2"), d.exceptKinds)
    }

    @Test fun noKindChoicesAreOfferedWhenKindsOfDayCannotBeRead() {
        val m = model(FakeTasks())
        m.edit(Editing.Existing(cedarTasks.first { it.id == "t1" }.copy(reminders = listOf(15))))
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Remind before it is due").assertExists()
        rule.onNodeWithText("Do not remind people on these kinds of day:").assertDoesNotExist()
    }

    private fun targets(mode: UiMode, min: androidx.compose.ui.unit.Dp) {
        show(model(), UiPrefs(mode = mode))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Complete Book the dentist").assertHeightIsAtLeast(min)
    }

    @Test fun targetsAreBigEnoughStandard() = targets(UiMode.Standard, 48.dp)
    @Test fun targetsAreBigEnoughEasy() = targets(UiMode.Easy, 56.dp)

    @Test fun convertShowsThePlanFirstAndThenConverts() {
        val backend = FakeTasks()
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        m.startConvert(backend.tasks.first { it.id == "t1" })
        rule.waitForIdle()
        rule.onNodeWithText("Convert Book the dentist", substring = true).assertExists()
        rule.onAllNodesWithText("Show what would change").filterToClickable().performClick()
        rule.waitForIdle()
        assertShown("It becomes a checklist.", 0) // bullet-prefixed
        rule.onNodeWithText("It becomes a checklist.", substring = true).assertExists()
        assertTrue(backend.converted.isEmpty())
        rule.onAllNodesWithText("Convert").filterToClickable().performClick()
        rule.waitForIdle()
        assertEquals("t1", backend.converted.single()[0])
        assertEquals(org.famlogic.core.api.models.Task.Kind.checklist, backend.converted.single()[1])
        assertTrue(m.state.value.converting == null)
    }

    @Test fun convertWaitsForConfirmationWhenSomethingWouldBeRemoved() {
        val backend = FakeTasks().also { it.plan = it.plan.copy(loses = listOf("Its repeat."), needsConfirmation = true) }
        val m = model(backend)
        show(m)
        rule.waitForIdle()
        m.startConvert(backend.tasks.first { it.id == "t1" })
        m.showPlan()
        rule.waitForIdle()
        rule.onNodeWithText("Its repeat.", substring = true).assertExists()
        m.applyConvert()
        rule.waitForIdle()
        assertTrue(backend.converted.isEmpty())
        rule.onNodeWithContentDescription("I understand this will be removed").performClick()
        rule.waitForIdle()
        m.applyConvert()
        rule.waitForIdle()
        assertEquals(1, backend.converted.size)
    }

    @Test fun editingANeededValueClearsAStalePlan() {
        val backend = FakeTasks()
        val m = model(backend)
        m.startConvert(backend.tasks.first { it.id == "t1" })
        m.showPlan()
        assertTrue(m.state.value.converting?.plan != null)
        m.convertTo(org.famlogic.core.api.models.Task.Kind.chore)
        assertTrue(m.state.value.converting?.plan == null)
    }

    @Test fun myTasksAreLoadedForTheHomeTile() {
        val m = model(FakeTasks())
        m.refreshMine("g1", "m-g1")
        assertEquals(listOf("t1"), m.mine.value.tasks.map { it.id })
        assertTrue(m.mine.value.loaded)
    }

    // Screenshots

    private fun state(tab: TaskTab = TaskTab.Tasks) = TasksState(tab = tab, all = cedarTasks, members = cedarMembers, loading = false)

    private fun still(name: String, s: TasksState, prefs: UiPrefs = UiPrefs(), dark: Boolean = false) {
        val m = TasksModel({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent {
            FamTheme(prefs, systemDark = dark) { TasksScreen(s, m, "Cedar family") }
        }
        rule.waitForIdle()
        shot(name)
    }

    @Test fun shotTasks() = still("tasks-standard-phone", state())
    @Test fun shotTasksEasy() = still("tasks-easy-phone", state(), UiPrefs(mode = UiMode.Easy))
    @Test fun shotTasksDark() = still("tasks-dark-phone", state(), UiPrefs(scheme = SchemePref.Dark), dark = true)
    @Test fun shotChecklists() = still("tasks-checklists-phone", state(TaskTab.Checklists))
    @Test fun shotEmpty() = still("tasks-empty-phone", state(TaskTab.Routines).copy(all = emptyList()))
    @Test fun shotEditor() = still("task-editor-phone", state().copy(editing = Editing.Existing(cedarTasks[0])))
    @Test fun shotDelete() = still("task-delete-phone", state().copy(confirmDelete = cedarTasks[0]))
    @Test fun shotConvert() = still(
        "task-convert-phone",
        state().copy(converting = org.famlogic.core.tasks.ConvertState(cedarTasks[0], org.famlogic.core.api.models.Task.Kind.checklist, plan = org.famlogic.core.api.models.ConvertPlan("single", "checklist", listOf("It becomes a checklist.", "Its due time stays."), listOf("Its priority."), true))),
    )
    @Test fun shotError() = still("tasks-error-phone", state().copy(error = "Cannot reach the server. Check the connection and try again."))

    @Test fun aTaskAddedWithNoConnectionIsShownAsWaitingToSend() {
        val kept = mutableListOf<org.famlogic.core.tasks.TaskChange>()
        val queue = object : org.famlogic.core.tasks.TaskQueue {
            override val offline = true
            override fun add(groupId: String, change: org.famlogic.core.tasks.TaskChange): String { kept += change; return "r1" }
            override fun waiting(groupId: String) = kept.map { "r1" to it }
        }
        val m = TasksModel({ FakeTasks() }, CoroutineScope(Dispatchers.Unconfined), queue = queue).also { it.open("g1") }
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Add a task").performTextInput("Buy stamps")
        rule.onAllNodesWithText("Add").filterToClickable().performClick()
        rule.waitForIdle()
        assertEquals(listOf<org.famlogic.core.tasks.TaskChange>(org.famlogic.core.tasks.TaskChange.Create("Buy stamps", emptyList())), kept)
        assertShown("Buy stamps", 1)
        assertShown("Waiting to send", 1)
    }


    @Test fun `snoozing a task puts only my reminder off until a shortcut's time`() {
        val b = FakeTasks()
        val zone = java.time.ZoneId.of("UTC")
        val m = TasksModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = zone, clock = { java.time.Instant.parse("2026-12-23T10:00:00Z") }).also { it.open("g1") }
        show(m)
        rule.waitForIdle()
        val title = b.tasks.first { it.kind == Task.Kind.single && it.status != Task.Status.done }
        rule.onNodeWithContentDescription("Snooze ${title.title}").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Only your own reminder moves. The due date and everyone else's reminders stay as they are.").assertExists()
        rule.onNodeWithText("This evening").performClick()
        rule.waitForIdle()
        assertEquals(listOf(title.id to java.time.OffsetDateTime.parse("2026-12-23T18:00:00Z")), b.snoozed)
    }

    @Test fun `a task can be snoozed until I get to a saved place, with a day as the longest wait`() {
        val b = FakeTasks().also { it.snoozePlaces = listOf("pl1" to "Home", "pl2" to "School") }
        val m = TasksModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = java.time.ZoneId.of("UTC"), clock = { java.time.Instant.parse("2026-12-23T10:00:00Z") }).also { it.open("g1") }
        show(m)
        rule.waitForIdle()
        val title = b.tasks.first { it.kind == Task.Kind.single && it.status != Task.Status.done }
        rule.onNodeWithContentDescription("Snooze ${title.title}").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("School").performClick()
        rule.onNodeWithText("Snooze until I get there").performClick()
        rule.waitForIdle()
        assertEquals(listOf(title.id to java.time.OffsetDateTime.parse("2026-12-24T10:00:00Z")), b.snoozed)
        assertEquals(listOf<String?>("pl2"), b.snoozedAt)
    }

    @Test fun `a snooze that waits for a place says so and that location must be shared`() {
        val words = org.famlogic.core.tasks.SnoozeWords.untilArrival("School", java.time.OffsetDateTime.parse("2026-12-24T08:00:00Z"), java.time.ZoneId.of("UTC"))
        assertEquals("Comes back when you get to School, or Thu 24 Dec, 8:00 AM if you have not. It needs your location to be shared.", words)
    }

    @Test fun `a waiting snooze can be cancelled and my shortcuts changed`() {
        val b = FakeTasks()
        val title = b.tasks.first { it.kind == Task.Kind.single && it.status != Task.Status.done }
        b.waiting = listOf(org.famlogic.core.api.models.ReminderSnooze("sn1", title.id, java.time.OffsetDateTime.parse("2026-12-24T08:00:00Z")))
        val m = TasksModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = java.time.ZoneId.of("UTC")).also { it.open("g1") }
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Snooze ${title.title}").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Snoozed until Thu 24 Dec, 8:00 AM").assertExists()
        rule.onNodeWithText("Cancel snooze").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Cancel snooze").assertDoesNotExist()
        rule.onNodeWithText("Change my shortcuts").performClick()
        rule.onNodeWithContentDescription("Next week").performClick()
        rule.onNodeWithText("Save my list").performClick()
        rule.waitForIdle()
        assertEquals("in1h,evening,tomorrow,weekend,nextweek", b.shortcuts)
    }
}

private fun androidx.compose.ui.test.SemanticsNodeInteractionCollection.filterToClickable() = this.filter(hasClickAction()).onFirst()

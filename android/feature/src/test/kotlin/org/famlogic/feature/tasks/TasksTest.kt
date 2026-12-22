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
@Config(sdk = [35], qualifiers = "w390dp-h1400dp-xxhdpi")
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
        rule.onNodeWithContentDescription("Due (year-month-day hour:minute)").performTextInput("tomorrow")
        rule.onAllNodesWithText("Save").filterToClickable().performClick()
        rule.waitForIdle()
        assertTrue(backend.created.isEmpty())
        rule.onNodeWithText("Write the due time like 2026-12-24 18:00", substring = true).assertExists()
    }

    private fun targets(mode: UiMode, min: androidx.compose.ui.unit.Dp) {
        show(model(), UiPrefs(mode = mode))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Complete Book the dentist").assertHeightIsAtLeast(min)
    }

    @Test fun targetsAreBigEnoughStandard() = targets(UiMode.Standard, 48.dp)
    @Test fun targetsAreBigEnoughEasy() = targets(UiMode.Easy, 56.dp)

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
    @Test fun shotError() = still("tasks-error-phone", state().copy(error = "Cannot reach the server. Check the connection and try again."))
}

private fun androidx.compose.ui.test.SemanticsNodeInteractionCollection.filterToClickable() = this.filter(hasClickAction()).onFirst()

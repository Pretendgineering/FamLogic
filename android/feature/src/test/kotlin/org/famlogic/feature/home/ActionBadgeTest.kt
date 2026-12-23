package org.famlogic.feature.home

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileData
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.TileLoad
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.group
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class ActionBadgeTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private val late = OffsetDateTime.now().minusDays(1).toString()
    private val chores = TileLoad(true, false, listOf(
        ChoreOccurrence("1", "c1", "Feed the dog", "k1", ChoreOccurrence.Status.open, "x", late, "x"),
        ChoreOccurrence("2", "c2", "Empty the dishwasher", "k2", ChoreOccurrence.Status.open, "x", OffsetDateTime.now().plusDays(1).toString(), "x"),
    ))

    private fun home(data: TileData) {
        val items = listOf(TileItem("a", "chores", 4, 2, 0, 0))
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data) } }
        rule.waitForIdle()
    }

    @Test fun anOverdueChoreRaisesABadgeWithWordsWhenTheGroupAllowsIt() {
        home(TileData(chores = chores, badges = true))
        rule.onNodeWithText("1 overdue").assertExists()
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "action-badge-phone.png").path)
    }

    @Test fun aMutedGroupRaisesNoBadge() {
        home(TileData(chores = chores, badges = false))
        rule.onNodeWithText("1 overdue").assertDoesNotExist()
        rule.onNodeWithText("Feed the dog").assertExists()
    }

    @Test fun anOverdueTaskBadgesOnMyTasksOnlyWhereAllowed() {
        val grid = HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, listOf(TileItem("a", "tasks.mine", 4, 2, 0, 0)))
        val state = HomeState.Ready(grid, managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        val mine = org.famlogic.core.tasks.MineState(true, false, listOf(org.famlogic.feature.shell.cedarTasks[0].copy(id = "m1", title = "Pay the water bill", due = late), org.famlogic.feature.shell.cedarTasks[0].copy(id = "m2", title = "Plan the picnic", due = "")))
        var allowed by androidx.compose.runtime.mutableStateOf(true)
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { HomeView(state, editor, group("g1", "Cedar family"), 0, mine = mine, tiles = TileData(badges = allowed)) } }
        rule.onNodeWithText("1 overdue").assertExists()
        allowed = false
        rule.waitForIdle()
        rule.onNodeWithText("1 overdue").assertDoesNotExist()
    }
}

package org.famlogic.feature.home

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.tasks.MineState
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.cedarTasks
import org.famlogic.feature.shell.group
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h900dp-xxhdpi")
class MineTileTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun home(mine: MineState, h: Int = 2) {
        val grid = HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, listOf(TileItem("a", "tasks.mine", 4, h, 0, 0), TileItem("b", "clock", 2, 1, 0, h)))
        val state = HomeState.Ready(grid, managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { HomeView(state, editor, group("g1", "Cedar family"), 0, mine = mine) } }
        rule.waitForIdle()
    }

    private fun shot(name: String) { out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "$name.png").path) }

    private val six = MineState(true, false, List(6) { i -> cedarTasks[0].copy(id = "m$i", title = "Task number ${i + 1}") })

    @Test fun `a tall tile lists four tasks and how many more`() {
        home(six)
        rule.onNodeWithText("Task number 4").assertExists()
        rule.onNodeWithText("2 more").assertExists()
        shot("home-tasks-tile-phone")
    }

    @Test fun `a short tile gives a count`() {
        home(six, h = 1)
        rule.onNodeWithText("6 open").assertExists()
    }

    @Test fun `an empty tile says so`() {
        home(MineState(true))
        rule.onNodeWithText("Nothing to do right now").assertExists()
    }

    @Test fun `a tile that could not load says so`() {
        home(MineState(true, failed = true))
        rule.onNodeWithText("Could not load tasks.").assertExists()
    }
}

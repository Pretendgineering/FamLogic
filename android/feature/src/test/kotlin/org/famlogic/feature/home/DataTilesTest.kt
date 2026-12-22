package org.famlogic.feature.home

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.ChoreOccurrence
import org.famlogic.core.api.models.Meal
import org.famlogic.core.api.models.Routine
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.StarsNow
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
class DataTilesTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun home(data: TileData, dark: Boolean = false) {
        val items = listOf(
            TileItem("a", "chores", 4, 2, 0, 0), TileItem("b", "rewards", 2, 2, 0, 2), TileItem("c", "meals", 2, 2, 2, 2),
            TileItem("d", "routines", 4, 2, 0, 4), TileItem("e", "calendar", 4, 2, 0, 6),
        )
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = dark) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data) } }
        rule.waitForIdle()
    }

    private val full = TileData(
        chores = TileLoad(true, false, listOf(
            ChoreOccurrence("1", "c1", "Feed the dog", "k1", ChoreOccurrence.Status.open, "x", "x", "x", stars = 2),
            ChoreOccurrence("2", "c2", "Empty the dishwasher", "k2", ChoreOccurrence.Status.open, "x", "x", "x"),
        )),
        stars = TileLoad(true, false, StarsNow(12, "+2 Feed the dog")),
        meals = TileLoad(true, false, listOf(Meal("m1", "2026-12-22", "Dinner", "Pasta bake", 4))),
        routines = TileLoad(true, false, listOf(Routine("r1", "Morning", Routine.Kind.routine, listOf("me"), 30, true, false, true, false, emptyList(), emoji = "S", start = "07:30"))),
        events = TileLoad(true, false, listOf(CalendarOccurrence("e1", "cal", "k", "Soccer practice", "", "", "UTC", OffsetDateTime.now().plusDays(1), OffsetDateTime.now().plusDays(1).plusHours(1), false, false, false))),
    )

    @Test fun everyTileShowsItsNameAndData() {
        home(full)
        rule.onNodeWithText("My chores").assertExists()
        rule.onNodeWithText("Feed the dog").assertExists()
        rule.onNodeWithText("12").assertExists()
        rule.onNodeWithText("stars").assertExists()
        rule.onNodeWithText("Pasta bake").assertExists()
        rule.onNodeWithText("Morning", substring = true).assertExists()
        rule.onNodeWithText("Soccer practice").assertExists()
        rule.onNodeWithText("Tomorrow", substring = true).assertExists()
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "data-tiles-phone.png").path)
    }

    @Test fun darkLooksTheSame() { home(full, dark = true); out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "data-tiles-dark-phone.png").path) }

    @Test fun beforeTheyLoadEveryTileSaysLoading() {
        home(TileData())
        rule.onAllNodesWithText("Loading").assertCountEquals(5)
    }

    @Test fun failedAndEmptyEachSayWhatHappened() {
        home(TileData(chores = TileLoad(true, true, emptyList()), stars = TileLoad(true, false, StarsNow(0, "")), meals = TileLoad(true, true, emptyList()),
            routines = TileLoad(true, false, emptyList()), events = TileLoad(true, true, emptyList())))
        rule.onNodeWithText("Could not load chores.").assertExists()
        rule.onNodeWithText("Could not load the meal plan.").assertExists()
        rule.onNodeWithText("Could not load the calendar.").assertExists()
        rule.onNodeWithText("No stars yet").assertExists()
        rule.onNodeWithText("No routines for you").assertExists()
    }
}




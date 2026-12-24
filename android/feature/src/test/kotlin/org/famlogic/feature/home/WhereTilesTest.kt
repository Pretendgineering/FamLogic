package org.famlogic.feature.home

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileData
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.TileLoad
import org.famlogic.core.home.WhereNow
import org.famlogic.core.home.WherePerson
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
class WhereTilesTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun home(data: TileData) {
        val items = listOf(TileItem("a", "today", 4, 2, 0, 0), TileItem("b", "locations", 4, 2, 0, 2), TileItem("c", "map", 2, 2, 0, 4))
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data) } }
        rule.waitForIdle()
    }

    private fun event(title: String, at: OffsetDateTime, allDay: Boolean = false) =
        CalendarOccurrence("e$title", "cal", "k$title", title, "", "", "UTC", at, at.plusHours(1), allDay, false, false)

    @Test fun todayLocationsAndMapShowWordsOnly() {
        val now = OffsetDateTime.now()
        home(TileData(
            events = TileLoad(true, false, listOf(event("Dentist", now), event("School holiday", now, allDay = true), event("Soccer practice", now.plusDays(2)))),
            where = TileLoad(true, false, WhereNow(2, listOf("School", "Grandma's house"), listOf(
                WherePerson("Birch Cedar", "At School", "Sharing now"),
                WherePerson("Cleo Lake", "Near the Lake Road crossing, to about 1 km", "Updated 12 minutes ago"),
            ))),
        ))
        rule.onNodeWithText("Dentist").assertExists()
        rule.onNodeWithText("School holiday").assertExists()
        rule.onNodeWithText("All day").assertExists()
        rule.onNodeWithText("Soccer practice").assertDoesNotExist()
        rule.onNodeWithText("Birch Cedar").assertExists()
        rule.onNodeWithText("At School · Sharing now").assertExists()
        rule.onNodeWithText("2").assertExists()
        rule.onNodeWithText("people sharing with you").assertExists()
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "where-tiles-phone.png").path)
    }

    @Test fun beforeAndAfterFailureEachTileSaysSo() {
        home(TileData(events = TileLoad(true, true, emptyList()), where = TileLoad(true, true, WhereNow(0, emptyList(), emptyList()))))
        rule.onNodeWithText("Could not load today.").assertExists()
        rule.onNodeWithText("Could not load locations.").assertExists()
        rule.onNodeWithText("Could not load the map.").assertExists()
    }
}

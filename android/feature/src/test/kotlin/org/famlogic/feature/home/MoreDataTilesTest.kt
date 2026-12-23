package org.famlogic.feature.home

import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.MaintenanceDueItem
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.Task
import org.famlogic.core.api.models.TaskItem
import org.famlogic.core.api.models.WakeState
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileData
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.TileLoad
import org.famlogic.core.home.TileRules
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.group
import org.famlogic.feature.shell.task
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val at = OffsetDateTime.parse("2026-12-22T10:00:00Z")
private fun person(id: String, name: String, emoji: String = "", color: String = "", species: String = "", memorial: Boolean = false) =
    Profile(id = id, revision = 1, name = name, preferredName = "", pronouns = "", photo = "", photoRevision = 0, birthday = "", emoji = emoji, color = color, member = "", species = species, memorial = memorial, mine = false, createdAt = at, updatedAt = at)

private fun list(id: String, title: String, vararg lines: Pair<String, Boolean>) =
    task(id, title, Task.Kind.checklist, items = lines.mapIndexed { i, l -> TaskItem("$id-$i", l.first, l.second) })

private fun due(asset: String, title: String, overdue: Boolean = false, soon: Boolean = false, on: String? = null, left: Double? = null, unit: String = "") =
    MaintenanceDueItem("a-$asset", asset, "r-$title", title, unit, overdue, soon, on, left)

class TileRules2Test {
    @Test fun openListsKeepOnlyChecklistsWithLinesLeft() {
        val v = TileRules.openLists(listOf(list("a", "Lake trip", "Towels" to false, "Sunscreen" to true), list("b", "Done list", "x" to true), task("c", "A task")))
        assertEquals(listOf("Lake trip"), v.map { it.title }); assertEquals(1, v.single().open); assertEquals(listOf("Towels"), v.single().lines)
    }

    @Test fun shoppingListIsTheChosenOneElseOneThatLooksLikeShoppingElseTheFirst() {
        val lists = listOf(list("a", "Lake trip", "Towels" to false), list("b", "Groceries", "Milk" to false), list("c", "Weekend", "Bike" to false))
        assertEquals("Weekend", TileRules.shoppingList(lists, "c")!!.title)
        assertEquals("Groceries", TileRules.shoppingList(lists, "")!!.title)
        assertEquals("Lake trip", TileRules.shoppingList(lists.filter { it.title != "Groceries" }, "")!!.title)
        assertEquals(null, TileRules.shoppingList(emptyList(), ""))
        assertEquals(2, TileRules.shoppingRoom(2, 1)); assertEquals(5, TileRules.shoppingRoom(2, 2)); assertEquals(8, TileRules.shoppingRoom(4, 2))
    }

    @Test fun maintenanceRunsOverdueThenSoonThenTheRestAndSaysWhy() {
        val rows = TileRules.sortDue(listOf(due("Car", "Service", on = "2027-02-01"), due("Boiler", "Check", soon = true, on = "2026-12-30"), due("Van", "MOT", overdue = true, on = "2026-12-01")))
        assertEquals(listOf("MOT", "Check", "Service"), rows.map { it.title })
        assertEquals("overdue, was due 2026-12-01", TileRules.dueText(rows[0]))
        assertEquals("due 2026-12-30", TileRules.dueText(rows[1]))
        assertEquals("200 mi left", TileRules.dueText(due("Car", "Oil", left = 200.0, unit = "mi")))
        assertEquals("overdue by 50 mi", TileRules.dueText(due("Car", "Oil", overdue = true, left = -50.0, unit = "mi")))
        assertEquals("overdue", TileRules.dueText(due("Car", "Oil", overdue = true)))
    }

    @Test fun peopleAreLivingPeopleWithABadgeFromTheirIconOrInitial() {
        val all = listOf(person("p1", "mira", emoji = "M!"), person("p2", "Ada"), person("p3", "Biscuit", species = "Dog"), person("p4", "Gran", memorial = true))
        val shown = TileRules.peopleShown(all)
        assertEquals(listOf("mira", "Ada"), shown.map { it.name })
        assertEquals("M!", TileRules.badgeOf(shown[0])); assertEquals("A", TileRules.badgeOf(shown[1]))
        assertEquals(8, TileRules.peopleRoom(2, 1)); assertEquals(6, TileRules.peopleRoom(2, 2)); assertEquals(12, TileRules.peopleRoom(4, 2))
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class MoreDataTilesTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun home(data: TileData, settings: Map<String, Any> = emptyMap(), dark: Boolean = false) {
        val items = listOf(
            TileItem("a", "checklists", 2, 2, 0, 0), TileItem("b", "shopping", 2, 2, 2, 0, settings), TileItem("c", "maintenance", 4, 2, 0, 2),
            TileItem("d", "family_members", 4, 2, 0, 4), TileItem("e", "wake_up_clock", 2, 2, 0, 6),
        )
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs(), systemDark = dark) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data) } }
        rule.waitForIdle()
    }

    private val full = TileData(
        checklists = TileLoad(true, false, listOf(list("a", "Lake trip", "Towels" to false, "Torch" to false), list("b", "Groceries", "Milk" to false, "Bread" to false, "Eggs" to true))),
        maintenance = TileLoad(true, false, TileRules.sortDue(listOf(due("Van", "MOT", overdue = true, on = "2026-12-01"), due("Boiler", "Annual check", soon = true, on = "2026-12-30")))),
        people = TileLoad(true, false, listOf(person("p1", "Mira Cedar", emoji = "M", color = "#3366cc"), person("p2", "Ada Cedar"), person("p3", "Joss Cedar"))),
        wake = TileLoad(true, false, listOf(WakeState("w1", "Joss", "S", "#3366cc", WakeState.State.stay, WakeState.Symbol.moon, "Stay in bed until 7:00", "Europe/London", 400, at.plusHours(2)))),
    )

    @Test fun everyTileShowsItsNameAndData() {
        home(full)
        rule.onNodeWithText("Checklists").assertExists()
        rule.onNodeWithText("Lake trip").assertExists()
        rule.onAllNodesWithText("2 left").assertCountEquals(2)
        rule.onAllNodesWithText("Groceries").assertCountEquals(2)
        rule.onAllNodesWithText("Milk").assertCountEquals(1)
        rule.onNodeWithText("Eggs").assertDoesNotExist()
        rule.onNodeWithText("Van: MOT").assertExists()
        rule.onNodeWithText("overdue, was due 2026-12-01").assertExists()
        rule.onNodeWithContentDescription("Ada Cedar").assertExists()
        rule.onNodeWithText("Ada Cedar").assertExists()
        rule.onNodeWithContentDescription("Joss: Stay in bed until 7:00").assertExists()
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "data-tiles-more-phone.png").path)
    }

    @Test fun theShoppingTileFollowsItsListSetting() {
        home(full, settings = mapOf("list" to "a"))
        rule.onNodeWithText("Towels").assertExists()
        rule.onNodeWithText("Milk").assertDoesNotExist()
    }

    @Test fun darkLooksTheSame() { home(full, dark = true); out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "data-tiles-more-dark-phone.png").path) }

    @Test fun beforeTheyLoadEveryTileSaysLoading() {
        home(TileData())
        rule.onAllNodesWithText("Loading").assertCountEquals(5)
    }

    @Test fun failedAndEmptyEachSayWhatHappened() {
        home(TileData(checklists = TileLoad(true, true, emptyList()), maintenance = TileLoad(true, false, emptyList()), people = TileLoad(true, true, emptyList()), wake = TileLoad(true, false, emptyList())))
        rule.onNodeWithText("Could not load the shopping list.").assertExists()
        rule.onNodeWithText("Could not load checklists.").assertExists()
        rule.onNodeWithText("Could not load people.").assertExists()
        rule.onNodeWithText("Nothing due").assertExists()
        rule.onNodeWithText("No wake-up schedule").assertExists()
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class CountdownAndMeetingTilesTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private fun event(title: String, start: String) = org.famlogic.core.api.models.CalendarOccurrence(
        "e$title", "cal", "k$title", title, "", "", "UTC", OffsetDateTime.parse(start), OffsetDateTime.parse(start).plusHours(1), false, false, false,
    )

    private fun home(data: TileData, unit: String = "days") {
        val items = listOf(TileItem("a", "countdown", 2, 2, 0, 0, mapOf("unit" to unit)), TileItem("b", "next_meeting", 2, 2, 2, 0))
        val state = HomeState.Ready(HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = HomeEditor({ null }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { FamTheme(UiPrefs()) { HomeView(state, editor, group("g1", "Cedar family"), 0, tiles = data) } }
        rule.waitForIdle()
    }

    private val meeting = org.famlogic.core.api.models.Meeting(
        id = "mt1", revision = 1, title = "Weekly family meeting", scheduled = "2099-01-03T10:00:00", state = org.famlogic.core.api.models.Meeting.State.planned,
        organizer = "m1", chair = "m2", minutes = "", endedAt = "", can = emptyList(),
        items = listOf("Chores", "Holiday plans", "Bins", "Pocket money").mapIndexed { i, t -> org.famlogic.core.api.models.MeetingItem(standing = "", carried = false, id = "i$i", title = t, text = "", notes = "", jobs = emptyList()) },
    )

    @Test fun theCountdownCountsDaysOrSleepsAndTheMeetingTileShowsWhenWhoAndWhat() {
        val soon = OffsetDateTime.now().plusDays(3).withHour(12)
        val data = TileData(
            countdown = TileLoad(true, false, listOf(event("Lake trip", soon.toString()), event("Party", soon.plusDays(9).toString()))),
            nextMeeting = TileLoad(true, false, org.famlogic.core.home.NextMeetingNow(meeting, "Ada Cedar")),
        )
        home(data)
        rule.onNodeWithText("Countdown").assertExists()
        rule.onNodeWithText("Lake trip").assertExists()
        rule.onAllNodesWithText("3 days").assertCountEquals(1)
        rule.onNodeWithText("Next family meeting").assertExists()
        rule.onNodeWithText("Weekly family meeting").assertExists()
        rule.onNodeWithText("Chair: Ada Cedar").assertExists()
        rule.onNodeWithText("Holiday plans").assertExists()
        rule.onNodeWithText("Pocket money").assertDoesNotExist()
        rule.onNodeWithText("1 more").assertExists()
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "data-tiles-countdown-meeting-phone.png").path)
    }

    @Test fun sleepsAreCountedWhenTheTileSaysSo() {
        val soon = OffsetDateTime.now().plusDays(3).withHour(12)
        home(TileData(countdown = TileLoad(true, false, listOf(event("Lake trip", soon.toString())))), unit = "sleeps")
        rule.onNodeWithText("3 sleeps").assertExists()
    }

    @Test fun emptyAndFailedSayWhatHappened() {
        home(TileData(countdown = TileLoad(true, false, emptyList()), nextMeeting = TileLoad(true, true, org.famlogic.core.home.NextMeetingNow(null, ""))))
        rule.onNodeWithText("No events to count down to").assertExists()
        rule.onNodeWithText("Could not load family meetings.").assertExists()
    }
}

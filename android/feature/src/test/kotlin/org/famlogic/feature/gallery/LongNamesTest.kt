package org.famlogic.feature.gallery

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Contact
import org.famlogic.core.board.BoardModel
import org.famlogic.core.feed.FeedModel
import org.famlogic.core.recipes.RecipesModel
import org.famlogic.core.profiles.ContactsModel
import org.famlogic.core.profiles.ProfilesModel
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.board.BoardScreen
import org.famlogic.feature.board.FakeBoard
import org.famlogic.feature.feed.FakeFeed
import org.famlogic.feature.feed.FeedScreen
import org.famlogic.feature.recipes.FakeRecipes
import org.famlogic.feature.recipes.RecipesCard
import org.famlogic.feature.profiles.ContactsCard
import org.famlogic.feature.profiles.FakeContacts
import org.famlogic.feature.profiles.FakeProfiles
import org.famlogic.feature.profiles.ProfilesCard
import org.famlogic.feature.shell.FakeTasks
import org.famlogic.feature.shell.task
import org.famlogic.feature.tasks.TasksScreen
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.time.LocalDate

/**
 * The same very long names, unbroken strings and web addresses the web demo stress check uses (tools/ops/demo-stress.py),
 * shown at phone width in Standard and Easy Viewing. Nothing may run past the right edge of the screen.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w360dp-h2400dp-xxhdpi")
class LongNamesTest {
    @get:Rule val rule = createComposeRule()
    private val scope = CoroutineScope(Dispatchers.Unconfined)
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/long-names")

    private val long = "Marguerite-Alexandria-Featherstonehaugh-Smythe-Wolfeschlegelsteinhausenbergerdorff"
    private val sentence = "A very long title that keeps going on and on to see how it wraps in lists, tiles and the calendar"

    /** Every node's right edge must stay inside the screen (a little room for rounding). */
    private fun assertNothingRunsSideways(where: String) {
        val root = rule.onRoot(useUnmergedTree = true).fetchSemanticsNode()
        val width = root.boundsInRoot.right
        fun walk(n: SemanticsNode) {
            val r = n.boundsInRoot
            if (r.width > 0f) assertTrue("$where: a node runs past the right edge (${r.right} of $width)", r.right <= width + 2f)
            n.children.forEach(::walk)
        }
        walk(root)
    }

    private val easy = mutableStateOf(false)

    private fun start(content: @androidx.compose.runtime.Composable () -> Unit) {
        rule.setContent { FamTheme(if (easy.value) UiPrefs(mode = UiMode.Easy) else UiPrefs()) { Column(Modifier.padding(16.dp)) { content() } } }
    }

    /** Look at what is on screen in Standard and in Easy Viewing. */
    private fun look(name: String) {
        for ((id, on) in listOf("standard" to false, "easy" to true)) {
            easy.value = on
            rule.waitForIdle()
            assertNothingRunsSideways("$name $id")
            out.mkdirs()
            rule.onRoot().captureRoboImage(File(out, "$name-$id-phone.png").path)
        }
    }

    @Test fun `tasks with long titles stay on screen`() {
        val m = TasksModel({ FakeTasks(listOf(task("t1", long), task("t2", "$sentence $long"), task("t3", sentence))) }, scope).also { it.open("g1") }
        start { val s by m.state.collectAsState(); TasksScreen(s, m, long) }
        look("long-tasks")
    }

    @Test fun `contacts with long names stay on screen`() {
        val b = FakeContacts()
        b.contacts = b.contacts.map { it.copy(name = "$sentence $long", relationship = long, organization = long) }
        val m = ContactsModel({ b }, scope).also { it.open("g1", "m-g1") }
        start { ContactsCard(m) }
        look("long-contacts")
        m.show(m.state.value.list.first())
        look("long-contact-card")
    }

    @Test fun `profiles with long names stay on screen`() {
        val b = FakeProfiles()
        b.profiles = b.profiles.map { it.copy(name = long, preferredName = long) }
        val m = ProfilesModel({ b }, scope).also { it.open("g1") }
        start { ProfilesCard(m, { LocalDate.of(2026, 12, 22) }, null) }
        look("long-profiles")
    }

    @Test fun `feed posts with a long unbroken line and a long address stay on screen`() {
        val b = FakeFeed()
        b.all.replaceAll { it.copy(text = long.repeat(3) + " https://example.invalid/" + long + "/" + long + " and then " + sentence) }
        val m = FeedModel({ b }, scope, page = 30).also { it.open("g1") }
        start { FeedScreen(m, {}, java.time.ZoneOffset.UTC, { LocalDate.of(2026, 12, 22) }) }
        look("long-feed")
    }

    @Test fun `board notices with long titles and text stay on screen`() {
        val b = FakeBoard()
        b.all.replaceAll { it.copy(title = "$sentence $long".take(118), text = long.repeat(2)) }
        b.boards.replaceAll { it.copy(name = sentence.take(78)) }
        val m = BoardModel({ b }, scope).also { it.open("g1") }
        start { BoardScreen(m, {}) }
        look("long-board")
    }

    @Test fun `recipes with long titles and ingredients stay on screen`() {
        val b = FakeRecipes()
        b.recipes = b.recipes.map { r -> r.copy(title = "$sentence $long".take(118), ingredients = r.ingredients.map { it.copy(name = long) }, steps = listOf(sentence)) }
        val m = RecipesModel({ b }, scope).also { it.open("g1") }
        start { RecipesCard(m) }
        look("long-recipes")
        m.toggle(m.state.value.list.first())
        look("long-recipe-open")
    }

    @Test fun `home tiles with long titles stay on screen`() {
        val at = java.time.OffsetDateTime.parse("2026-12-22T10:00:00Z")
        val later = java.time.OffsetDateTime.now().plusDays(1)
        val data = org.famlogic.core.home.TileData(
            chores = org.famlogic.core.home.TileLoad(true, false, listOf(org.famlogic.core.api.models.ChoreOccurrence("1", "c1", "$sentence $long", "k1", org.famlogic.core.api.models.ChoreOccurrence.Status.open, "x", "2020-01-01T00:00:00Z", "x", stars = 2))),
            meals = org.famlogic.core.home.TileLoad(true, false, listOf(org.famlogic.core.api.models.Meal("m1", "2026-12-22", "Dinner", "$sentence $long", 4))),
            events = org.famlogic.core.home.TileLoad(true, false, listOf(org.famlogic.core.api.models.CalendarOccurrence("e1", "cal", "k", "$sentence $long", "", "", "UTC", later, later.plusHours(1), false, false, false))),
            maintenance = org.famlogic.core.home.TileLoad(true, false, listOf(org.famlogic.core.api.models.MaintenanceDueItem("a1", "$sentence $long", "r1", "$sentence $long", "", true, false, "2026-12-01", null))),
            people = org.famlogic.core.home.TileLoad(true, false, listOf(org.famlogic.core.api.models.Profile(id = "p1", revision = 1, name = "$long $long", preferredName = "", pronouns = "", photo = "", photoRevision = 0, birthday = "", emoji = "", color = "", member = "", species = "", memorial = false, mine = false, createdAt = at, updatedAt = at))),
            badges = true,
        )
        val items = listOf(
            org.famlogic.core.home.TileItem("a", "chores", 4, 2, 0, 0), org.famlogic.core.home.TileItem("b", "meals", 4, 2, 0, 2), org.famlogic.core.home.TileItem("c", "calendar", 4, 2, 0, 4),
            org.famlogic.core.home.TileItem("d", "maintenance", 4, 2, 0, 6), org.famlogic.core.home.TileItem("e", "family_members", 4, 2, 0, 8),
        )
        val state = org.famlogic.core.home.HomeState.Ready(org.famlogic.core.home.HomeGrid(org.famlogic.core.home.Surface.Phone.columns, org.famlogic.core.home.Surface.Phone.pageRows, items), managed = false, saved = true)
        val editor = org.famlogic.core.home.HomeEditor({ null }, scope)
        start { org.famlogic.feature.home.HomeView(state, editor, org.famlogic.feature.shell.group("g1", "Cedar family"), 0, tiles = data) }
        look("long-home-tiles")
    }
}

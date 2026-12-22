package org.famlogic.feature.gallery

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.chores.ChoresModel
import org.famlogic.core.chores.FairnessModel
import org.famlogic.core.chores.RewardsModel
import org.famlogic.core.profiles.CareCardsModel
import org.famlogic.core.profiles.ContactsModel
import org.famlogic.core.profiles.ProfilesModel
import org.famlogic.core.routines.RoutinesModel
import org.famlogic.core.timers.TimersModel
import org.famlogic.core.tools.ToolsModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.profiles.ContactsCard
import org.famlogic.feature.profiles.ProfilesCard
import org.famlogic.feature.shell.cedarMembers
import org.famlogic.feature.tasks.ChoresPanel
import org.famlogic.feature.tasks.RoutinesPanel
import org.famlogic.feature.tasks.StarsPanel
import org.famlogic.feature.timers.TimersPanel
import org.famlogic.feature.tools.ToolsCard
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * One picture of each newer screen in each way a person may see it, for checking the look against the web:
 * Standard on a phone, Easy Viewing on a phone, dark on a phone, and Standard on a tablet.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35])
class GalleryTest {
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/gallery")
    private val scope = CoroutineScope(Dispatchers.Unconfined)
    private val names = cedarMembers.associate { it.membershipId to it.displayName }

    private data class Variant(val id: String, val qualifiers: String, val prefs: UiPrefs, val dark: Boolean)

    private val variants = listOf(
        Variant("standard-phone", "w390dp-h2400dp-xxhdpi", UiPrefs(), false),
        Variant("easy-phone", "w390dp-h2400dp-xxhdpi", UiPrefs(mode = UiMode.Easy), false),
        Variant("dark-phone", "w390dp-h2400dp-xxhdpi", UiPrefs(), true),
        Variant("standard-tablet", "w800dp-h1600dp-xhdpi", UiPrefs(), false),
    )

    private fun gallery(screen: String, content: @Composable () -> Unit) {
        out.mkdirs()
        for (v in variants) {
            RuntimeEnvironment.setQualifiers(v.qualifiers)
            captureRoboImage(File(out, "$screen-${v.id}.png").path) {
                FamTheme(v.prefs, systemDark = v.dark) { Column(Modifier.padding(16.dp)) { content() } }
            }
        }
    }

    @Test fun chores() {
        val m = ChoresModel({ org.famlogic.feature.tasks.FakeChores() }, scope).also { it.open("g1", "m-g1") }
        gallery("chores") { ChoresPanel(m) }
    }

    @Test fun choresOffline() {
        val b = object : org.famlogic.core.chores.ChoresBackend by org.famlogic.core.chores.NoChoresBackend {
            override suspend fun occurrences(groupId: String, done: Boolean): List<org.famlogic.core.api.models.ChoreOccurrence> =
                throw org.famlogic.core.session.ShellProblem("No connection to the server. Check your network and try again.", offline = true)
        }
        val m = ChoresModel({ b }, scope).also { it.open("g1", "m-g1") }
        gallery("chores-offline") { ChoresPanel(m) }
    }

    @Test fun stars() {
        val m = RewardsModel({ org.famlogic.feature.tasks.FakeRewards(org.famlogic.core.chores.RewardPowers(approve = true, manage = true, adjust = true)) }, { names }, scope).also { it.open("g1", "m-g1") }
        gallery("stars") { StarsPanel(m) }
    }

    @Test fun routines() {
        val m = RoutinesModel({ org.famlogic.feature.tasks.FakeRoutines(manage = true) }, scope).also { it.open("g1", "m-g1") }
        gallery("routines") { RoutinesPanel(m) }
    }

    @Test fun profiles() {
        val b = org.famlogic.feature.profiles.FakeProfiles()
        val m = ProfilesModel({ b }, scope).also { it.open("g1") }
        gallery("profiles") { ProfilesCard(m) }
    }

    @Test fun contacts() {
        val b = org.famlogic.feature.profiles.FakeContacts()
        val m = ContactsModel({ b }, scope).also { it.open("g1", "m-g1") }
        gallery("contacts") { ContactsCard(m) }
    }

    @Test fun tools() {
        val b = org.famlogic.feature.tools.FakeTools()
        val m = ToolsModel({ b }, scope).also { it.open("g1", true) }
        gallery("tools") { ToolsCard(m) }
    }

    @Test fun feed() {
        val m = org.famlogic.core.feed.FeedModel({ org.famlogic.feature.feed.FakeFeed() }, scope).also { it.open("g1") }
        val day = java.time.LocalDate.of(2026, 12, 22)
        gallery("feed") { org.famlogic.feature.feed.FeedScreen(m, {}, java.time.ZoneOffset.UTC, { day }) }
    }

    @Test fun meals() {
        val m = org.famlogic.core.meals.MealsModel({ org.famlogic.feature.meals.FakeMeals() }, scope, today = { java.time.LocalDate.of(2026, 12, 23) }).also { it.open("g1") }
        gallery("meals") { org.famlogic.feature.meals.MealsCard(m) }
    }

    @Test fun board() {
        val m = org.famlogic.core.board.BoardModel({ org.famlogic.feature.board.FakeBoard() }, scope).also { it.open("g1") }
        gallery("board") { org.famlogic.feature.board.BoardScreen(m, {}) }
    }

    @Test fun vault() {
        val b = org.famlogic.feature.vault.FakeVault(editor = "m-g1")
        val m = org.famlogic.core.vault.VaultModel({ b }, scope).also { it.open("g1", true) }
        gallery("vault") { org.famlogic.feature.vault.VaultCard(m) }
    }

    @Test fun maintenance() {
        val b = org.famlogic.feature.maintenance.FakeMaintenance()
        val m = org.famlogic.core.maintenance.MaintenanceModel({ b }, scope).also { it.open("g1") }
        m.openAsset(kotlinx.coroutines.runBlocking { b.assets("g1") }.first())
        gallery("maintenance") { org.famlogic.feature.maintenance.MaintenanceCard(m) }
    }

    @Test fun timelines() {
        val b = org.famlogic.feature.timelines.FakeTimelines()
        val m = org.famlogic.core.timelines.TimelinesModel({ b }, scope).also { it.open("g1") }
        gallery("timelines") { org.famlogic.feature.timelines.TimelinesPanel(m, "m-g1") }
    }

    @Test fun wakeClockForAChild() {
        val b = org.famlogic.feature.wake.FakeWake(listOf(org.famlogic.feature.wake.ada(canEdit = false)))
        val m = org.famlogic.core.wake.WakeModel({ b }, scope).also { it.open("g1") }
        gallery("wake-child") { org.famlogic.feature.wake.WakePanel(m, "m-ada", { java.time.Instant.parse("2026-12-22T06:45:00Z") }, ticking = false) }
    }

    @Test fun wakeClockForAnAdult() {
        val b = org.famlogic.feature.wake.FakeWake()
        val m = org.famlogic.core.wake.WakeModel({ b }, scope).also { it.open("g1") }
        gallery("wake-adult") { org.famlogic.feature.wake.WakePanel(m, "m-g1", { java.time.Instant.parse("2026-12-22T12:00:00Z") }, ticking = false) }
    }

    @Test fun recipes() {
        val b = org.famlogic.feature.recipes.FakeRecipes()
        val m = org.famlogic.core.recipes.RecipesModel({ b }, scope).also { it.open("g1") }
        m.toggle(kotlinx.coroutines.runBlocking { b.list("g1") }.first())
        gallery("recipes") { org.famlogic.feature.recipes.RecipesCard(m) }
    }

    @Test fun timers() {
        val b = org.famlogic.feature.timers.FakeTimers()
        val m = TimersModel({ b }, scope).also { it.open("g1", "m-g1") }
        gallery("timers") { TimersPanel(m, { java.time.Instant.parse("2026-12-22T07:00:00Z") }, ticking = false) }
    }

    @Test fun meetings() {
        val fake = org.famlogic.feature.meetings.FakeMeetings()
        val m = org.famlogic.core.meetings.MeetingsModel({ fake }, scope).also { it.open("g1") }
        gallery("meetings") { org.famlogic.feature.meetings.MeetingsPanel(m, "m1", names.toList()) }
    }
}

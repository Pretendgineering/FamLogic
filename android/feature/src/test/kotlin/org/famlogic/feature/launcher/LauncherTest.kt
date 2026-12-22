package org.famlogic.feature.launcher

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.runtime.Composable
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.launcher.Access
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.AppRule
import org.famlogic.core.launcher.BlockFact
import org.famlogic.core.launcher.Bedtime
import org.famlogic.core.launcher.Condition
import org.famlogic.core.launcher.Conditions
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.Facts
import org.famlogic.core.launcher.Grant
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.launcher.MemoryLauncherStore
import org.famlogic.core.launcher.Policy
import org.famlogic.core.launcher.Resp
import org.famlogic.core.launcher.Snapshot
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The Launcher's app list drawn in each way a person may see it, on made-up apps and the Cedar test group's Casey. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35])
class LauncherTest {
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/launcher")
    private val apps = listOf(
        AppInfo("org.famlogic.v1.launcher.foss.dev", "FamLogic"), AppInfo("dialer", "Phone"), AppInfo("homework", "Homework Helper"),
        AppInfo("games", "Puzzle Games"), AppInfo("video", "Video Player"), AppInfo("browser", "Web Browser"), AppInfo("camera", "Camera"), AppInfo("music", "Music"),
    )
    private val policy = Policy(
        apps = listOf(
            AppRule("games", access = Access.ALLOWED, conditions = Conditions("all", listOf(Condition("responsibility", respKind = "routine", respId = "morning"), Condition("timeline_block", label = "Free time")))),
            AppRule("video", access = Access.APPROVAL, dailyMinutes = 30),
            AppRule("browser", access = Access.BLOCKED),
        ),
        bedtime = Bedtime(true, 1230, 420, 30),
        dailyMinutes = 90,
    )
    private val at = Instant.parse("2026-12-26T10:00:00Z")

    private fun model(facts: Facts, now: Instant = at, grants: List<Grant> = emptyList(), level: String = "launch"): LauncherModel {
        val store = MemoryLauncherStore()
        store.save(Snapshot("g1", "d1", "Casey tablet", true, "UTC", level, policy, 1, facts, grants, mapOf("music" to 12), 12, now))
        store.choose("g1", "d1")
        return LauncherModel({ null }, store, CoroutineScope(Dispatchers.Unconfined), { now }).also { it.refresh(apps) }
    }

    private val morningUndone = Facts(BlockFact("Free time"), true, "up", listOf(Resp("routine", "morning", "Morning routine", false)), true)

    private val prefs = DrawerPrefs(favourites = listOf("homework"), recents = listOf("music", "homework"))

    private data class Variant(val id: String, val qualifiers: String, val prefs: UiPrefs, val dark: Boolean)

    private val variants = listOf(
        Variant("standard-phone", "w390dp-h900dp-xxhdpi", UiPrefs(), false),
        Variant("easy-phone", "w390dp-h900dp-xxhdpi", UiPrefs(mode = UiMode.Easy), false),
        Variant("dark-phone", "w390dp-h900dp-xxhdpi", UiPrefs(), true),
        Variant("standard-tablet", "w800dp-h1100dp-xhdpi", UiPrefs(), false),
    )

    private fun shoot(name: String, content: @Composable () -> Unit) {
        out.mkdirs()
        for (v in variants) {
            RuntimeEnvironment.setQualifiers(v.qualifiers)
            captureRoboImage(File(out, "$name-${v.id}.png").path) { FamTheme(v.prefs, systemDark = v.dark) { content() } }
        }
    }

    @Test fun drawerWithClosedApps() {
        val m = model(morningUndone)
        shoot("launcher-apps") { AppDrawer(m, prefs, {}, {}, Modifier.fillMaxSize()) }
    }

    @Test fun everyDoorAgrees() {
        val m = model(morningUndone)
        for (id in listOf("games", "video", "browser")) assertFalse("$id is closed at every door", m.gate(id).allowed)
        assertTrue(m.gate("homework").allowed)
        assertEquals("a game points at the unfinished routine", "morning", m.gate("games").reasons.single().links.single().id)
    }

    @Test fun bedtimeClosesEverythingButFamLogic() {
        val night = Instant.parse("2026-12-26T22:00:00Z")
        val m = model(Facts(), night)
        assertFalse(m.gate("homework").allowed)
        assertTrue(m.gate("org.famlogic.v1.launcher.foss.dev").allowed)
        shoot("launcher-bedtime") { AppDrawer(m, prefs, {}, {}, Modifier.fillMaxSize()) }
    }

    @Test fun windDownIsGentle() {
        val m = model(Facts(), Instant.parse("2026-12-26T20:15:00Z"))
        assertTrue(m.state.value.global.windDown)
        assertTrue("wind-down closes nothing", m.gate("homework").allowed)
    }

    @Test fun deviceThatCanOnlyHideLeavesClosedAppsOut() {
        val m = model(morningUndone, level = "hide")
        shoot("launcher-hide-only") { AppDrawer(m, prefs, {}, {}, Modifier.fillMaxSize()) }
    }

    @Test fun closedExplanation() {
        val m = model(morningUndone)
        val e = org.famlogic.core.launcher.Drawer.entries(apps, prefs, { m.gate(it) }, "launch").first { it.app.id == "games" }
        shoot("launcher-closed") { Closed(e, m) {} }
    }

    @Test fun calm() {
        shoot("launcher-calm") { CalmPage("Bedtime is at 20:30.") {} }
    }
}

package org.famlogic.feature.shell

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.onAllNodesWithText
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.session.InMemorySessionStore
import org.famlogic.core.session.Screen
import org.famlogic.core.session.Section
import org.famlogic.core.session.ShellModel
import org.famlogic.core.ui.FamTheme
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * Runs the real app (the same ShellModel and screens people see) against a real FamLogic server in demo mode, and takes a picture of
 * Home, Chat and Calendar with the data the server gave. Only runs when FAMLOGIC_DEMO_URL is set, so a normal build skips it.
 * The made-up demo password is public (docs/Install.md) and protects nothing.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35])
class RealServerShotsTest {
    @get:Rule val rule = createComposeRule()
    private val url = System.getenv("FAMLOGIC_DEMO_URL")
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/real")

    private fun waitFor(what: String, seconds: Int = 60, cond: () -> Boolean) {
        val end = System.currentTimeMillis() + seconds * 1000L
        while (System.currentTimeMillis() < end) {
            rule.waitForIdle()
            if (cond()) return
            Thread.sleep(200)
        }
        println("SCREEN at timeout: " + rule.onAllNodesWithText("", substring = true).fetchSemanticsNodes().mapNotNull { n -> n.config.firstOrNull { it.key.name == "Text" }?.value?.toString() }.joinToString(" | "))
        throw AssertionError("Timed out waiting for $what")
    }

    private fun shown(text: String) = rule.onAllNodesWithText(text, substring = true).fetchSemanticsNodes().isNotEmpty()

    @Test fun homeChatCalendarWithRealData() {
        assumeTrue(url != null)
        RuntimeEnvironment.setQualifiers("w390dp-h2400dp-xxhdpi")
        val model = ShellModel(InMemoryDeviceSettings(serverUrl = url), { ApiBackend(it, InMemorySessionStore(), deviceName = "Demo phone") }, CoroutineScope(Dispatchers.IO), homeSaveDelayMs = 100_000)
        rule.setContent { FamTheme(model.state.value.prefs, systemDark = false) { ShellRoot(model, systemDark = false) } }
        model.start()
        waitFor("the sign-in screen") { model.state.value.screen is Screen.SignIn }
        model.signIn("Jules", "demo-password-cedar")
        waitFor("Home") { model.state.value.screen is Screen.Main && model.state.value.groups.isNotEmpty() }
        waitFor("Home tiles to load") { model.home.state.value is org.famlogic.core.home.HomeState.Ready }
        out.mkdirs()
        // A first Home offers starters, and the preview already shows the real data.
        waitFor("the starter preview to load") { !shown("Loading") }
        rule.onRoot().captureRoboImage(File(out, "home-starter-preview-phone.png").path)
        model.home.useStarter()
        waitFor("the chosen Home to load") { !shown("Start from") && !shown("Loading") }
        Thread.sleep(2000); rule.waitForIdle()
        rule.onRoot().captureRoboImage(File(out, "home-phone.png").path)
        val failed = listOf("Could not load", "Cannot reach the server").filter { shown(it) }
        println("HOME failures shown: $failed")

        model.go(Section.Chat)
        waitFor("Chat") { shown("Start a conversation") }
        Thread.sleep(3000); rule.waitForIdle()
        rule.onRoot().captureRoboImage(File(out, "chat-phone.png").path)

        model.go(Section.Calendar)
        waitFor("Calendar") { shown("December 2026") }
        Thread.sleep(3000); rule.waitForIdle()
        rule.onRoot().captureRoboImage(File(out, "calendar-month-phone.png").path)
        rule.onNodeWithText("Agenda").performClick()
        waitFor("the agenda to show the demo events") { shown("Soccer practice") }
        rule.onRoot().captureRoboImage(File(out, "calendar-agenda-phone.png").path)
        assertTrue("A tile failed to load: $failed", failed.isEmpty())
    }
}

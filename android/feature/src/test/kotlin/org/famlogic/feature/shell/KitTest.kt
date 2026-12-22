package org.famlogic.feature.shell

import androidx.compose.runtime.collectAsState
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.session.Screen
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.SignInFailed
import org.famlogic.core.session.StartState
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h900dp-xxhdpi")
class KitTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeBackend) = ShellModel(InMemoryDeviceSettings("https://family.example.com"), { b }, CoroutineScope(Dispatchers.Unconfined))

    private fun show(m: ShellModel, saved: MutableList<String>, choose: () -> Unit = {}) = rule.setContent {
        FamTheme(UiPrefs()) {
            val s = m.state.collectAsState().value
            (s.screen as? Screen.Kit)?.let { KitScreen(it, s.busy, s.error, m::makeKit, KitFiles({ t -> saved += t }, choose)) }
        }
    }

    @Test fun `setup on a server with no saved kit goes to the kit step before the app`() {
        val b = FakeBackend().apply { kitIsSaved = false }
        val m = model(b)
        m.start()
        m.setup("setup pw", "mira", "a long enough password", "Cedar family")
        assertTrue(m.state.value.screen is Screen.Kit)
        assertEquals("g1", (m.state.value.screen as Screen.Kit).groupId)
    }

    @Test fun `setup with the kit already saved goes straight in`() {
        val b = FakeBackend()
        val m = model(b)
        m.start()
        m.setup("setup pw", "mira", "a long enough password", "Cedar family")
        assertTrue(m.state.value.screen is Screen.Main)
    }

    @Test fun `making the kit, saving the file and giving it back lets the person in`() {
        val b = FakeBackend().apply { kitIsSaved = false }
        val m = model(b)
        m.start()
        m.setup("setup pw", "mira", "a long enough password", "Cedar family")
        val saved = mutableListOf<String>()
        var chosen = 0
        show(m, saved) { chosen++ }
        rule.waitForIdle()
        rule.onNodeWithText("Save your recovery kit").assertIsDisplayed()
        rule.onNodeWithContentDescription("Kit passphrase (at least 12 characters)").performTextInput("twelve words ok")
        rule.onNodeWithContentDescription("Type the passphrase again").performTextInput("twelve words ok")
        rule.onNodeWithContentDescription("Your account password, to confirm it is you").performTextInput("a long enough password")
        rule.onNodeWithText("Make the kit").performClick()
        rule.waitForIdle()
        assertEquals(listOf(listOf("a long enough password", "g1", "twelve words ok")), b.madeKits)
        rule.onNodeWithText("Save the kit file").performClick()
        assertEquals(listOf("{\"kit\":\"sealed\"}"), saved)
        File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }.let { rule.onRoot().captureRoboImage(File(it, "kit-save-phone.png").path) }
        m.kitFileSaved()
        rule.waitForIdle()
        rule.onNodeWithText("Choose the saved kit file").performClick()
        assertEquals(1, chosen)
        m.confirmKit("{\"kit\":\"sealed\"}")
        rule.waitForIdle()
        assertEquals(listOf("{\"kit\":\"sealed\"}" to "twelve words ok"), b.confirmedKits)
        assertTrue(m.state.value.screen is Screen.Main)
    }

    @Test fun `two passphrases that differ are caught before anything is sent`() {
        val b = FakeBackend().apply { kitIsSaved = false }
        val m = model(b)
        m.start()
        m.setup("setup pw", "mira", "a long enough password", "Cedar family")
        m.makeKit("pw", "one passphrase long", "another passphrase")
        assertEquals("The two passphrases are not the same.", m.state.value.error)
        assertTrue(b.madeKits.isEmpty())
    }

    @Test fun `a refused kit says why and stays on the step`() {
        val b = FakeBackend().apply { kitIsSaved = false; kitError = SignInFailed("The passphrase must be at least 12 characters.") }
        val m = model(b)
        m.start()
        m.setup("setup pw", "mira", "a long enough password", "Cedar family")
        m.makeKit("pw", "short", "short")
        assertEquals("The passphrase must be at least 12 characters.", m.state.value.error)
        assertTrue(m.state.value.screen is Screen.Kit)
    }
}

package org.famlogic.feature.launcher

import androidx.compose.runtime.Composable
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import org.famlogic.core.launcher.DeviceKind
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The device setup steps drawn on the JVM, on a phone and a landscape tablet, for people to look at. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class SetUpScreensTest {
    @get:Rule val rule = createComposeRule()
    private val dir get() = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }

    private fun show(name: String, content: @Composable () -> Unit) {
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { content() } }
        rule.waitForIdle()
        rule.onRoot().captureRoboImage(File(dir, "$name.png").path)
    }

    private fun steps(device: String) {
        show("$device-setup-1-device") { SetUpDevice(onChoose = {}) }
        show("$device-setup-2-home-app") { HomeAppStep(onChoose = {}, onLater = {}) }
        show("$device-setup-3-shared-screen") { SharedScreenStep("https://famlogic.home", onOpen = {}, onBack = {}) }
        show("$device-setup-4-this-device") { ThisDeviceCard(ThisDevice(DeviceKind.Kids, false, {}, {})) }
    }

    @Test @Config(sdk = [35], qualifiers = "w390dp-h1800dp-xxhdpi")
    fun phone() { steps("phone") }

    @Test @Config(sdk = [35], qualifiers = "w1280dp-h1400dp-xhdpi")
    fun landscapeTablet() { steps("tablet") }

    @Test @Config(sdk = [35], qualifiers = "w390dp-h1800dp-xxhdpi")
    fun choosingAKindReportsIt() {
        var got: DeviceKind? = null
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { SetUpDevice(onChoose = { got = it }) } }
        rule.onNodeWithText("Use as a child's tablet").performClick()
        assertEquals(DeviceKind.Kids, got)
    }
}

package org.famlogic.feature.launcher

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.launcher.DeviceInfo
import org.famlogic.core.launcher.DeviceKind
import org.famlogic.core.launcher.LauncherBackend
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.launcher.MemoryLauncherStore
import org.famlogic.core.launcher.Snapshot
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

    private val kidsModel = LauncherModel(
        backend = {
            object : LauncherBackend {
                override suspend fun devices(groupId: String) = emptyList<DeviceInfo>()
                override suspend fun evaluate(groupId: String, deviceId: String, apps: List<String>, usage: Map<String, Int>): Snapshot = throw UnsupportedOperationException()
                override suspend fun ask(groupId: String, deviceId: String, kind: String, app: String, label: String, minutes: Int) {}
                override suspend fun people(groupId: String) = listOf("m1" to "Ada", "m2" to "Sam")
            }
        },
        store = MemoryLauncherStore(), scope = CoroutineScope(Dispatchers.Unconfined),
    )

    /** A rule can set its content once, so one screen switches between the steps and each is drawn in turn. */
    private fun steps(device: String) {
        var step by mutableIntStateOf(0)
        rule.setContent {
            FamTheme(UiPrefs(), systemDark = false) {
                when (step) {
                    0 -> SetUpDevice(onChoose = {})
                    1 -> HomeAppStep(onChoose = {}, onLater = {})
                    2 -> ChooseDevice(kidsModel, "g1", emptyList(), onSkip = {}, onBack = {}, defaultName = "Tablet", step = 3, of = 4)
                    3 -> FinishHandOver(busy = false, error = "Cannot reach the server. Check the connection and try again.", onRetry = {}, onHere = {})
                    else -> ThisDeviceCard(ThisDevice(DeviceKind.Kids, false, {}, {}))
                }
            }
        }
        for ((i, name) in listOf("device", "home-app", "child-tablet", "hand-over", "this-device").withIndex()) {
            step = i
            rule.waitForIdle()
            rule.onRoot().captureRoboImage(File(dir, "$device-setup-${i + 1}-$name.png").path)
        }
    }

    @Test @Config(sdk = [35], qualifiers = "w390dp-h1800dp-xxhdpi")
    fun phone() { steps("phone") }

    @Test @Config(sdk = [35], qualifiers = "w1280dp-h1400dp-xhdpi")
    fun landscapeTablet() { steps("tablet") }

    @Test @Config(sdk = [35], qualifiers = "w390dp-h1800dp-xxhdpi")
    fun choosingAKindReportsIt() {
        var got: DeviceKind? = null
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { SetUpDevice(onChoose = { got = it }) } }
        rule.onNodeWithText("A child's tablet").performClick()
        assertEquals(DeviceKind.Kids, got)
    }
}

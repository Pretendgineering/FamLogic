package io.github.pretendgineering.famlogic.launcher

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ActivityInfo
import android.content.pm.ApplicationInfo
import android.provider.Settings
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.test.core.app.ApplicationProvider
import io.github.pretendgineering.famlogic.*
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import java.net.ServerSocket
import kotlin.concurrent.thread

/** First-time setup, and "This device" in Settings, on an upright tablet, a wide one, and a small upright screen with large text. A made-up family. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w800dp-h1280dp")
class SetupTest {
    @get:Rule val rule = createComposeRule()
    private val context = ApplicationProvider.getApplicationContext<Context>()
    private val pm get() = shadowOf(context.packageManager)
    private val home = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME)

    @Before fun clean() { LauncherDevice.clearMode(context); Prefs(context).clearMembership() }

    /** Which app opens on Home, as Android would say. */
    private fun homeIs(pkg: String) {
        @Suppress("DEPRECATION")
        pm.setResolveInfosForIntent(home, listOf(android.content.pm.ResolveInfo().apply {
            activityInfo = ActivityInfo().apply { packageName = pkg; name = "Home"; applicationInfo = ApplicationInfo().apply { packageName = pkg } }
        }))
    }
    private fun homeList(there: Boolean) {
        shadowOf(context as android.app.Application).checkActivities(true)
        if (!there) return
        val c = ComponentName("android.settings.made.up", "Homes")
        pm.addActivityIfNotPresent(c)
        pm.addIntentFilterForActivity(c, IntentFilter(Settings.ACTION_HOME_SETTINGS).apply { addCategory(Intent.CATEGORY_DEFAULT) })
    }
    private fun started() = shadowOf(context as android.app.Application).nextStartedActivity?.action
    private fun see(text: String) = rule.onNodeWithText(text, substring = true).assertIsDisplayed()
    private fun gone(text: String) = rule.onAllNodes(hasText(text, substring = true)).fetchSemanticsNodes().let { assertTrue(text, it.isEmpty()) }

    private fun asksThenJoins() {
        rule.setContent { LauncherApp() }
        LauncherMode.entries.forEach { see(it.blurb) }
        rule.onNodeWithText("Kids' tablet").performClick()
        see("Set up this tablet")
        rule.onNodeWithText("Connect").assertIsDisplayed().assertIsNotEnabled()
        assertEquals(LauncherMode.Kids, LauncherDevice.mode(context))
        rule.onNodeWithText("Not a tablet? Choose again").assertIsDisplayed().performClick()
        see("What is this device for?")
        assertNull(LauncherDevice.mode(context))
    }
    @Test fun asksWhatItsForBeforeJoining() = asksThenJoins()
    @Config(qualifiers = "w1280dp-h800dp") @Test fun asksWhenWide() = asksThenJoins()
    @Config(qualifiers = "w360dp-h640dp", fontScale = 2f) @Test fun asksOnASmallScreenWithLargeText() = asksThenJoins()

    /** From a made-up server's answer to a display code, through the Home app's page, to the board. */
    @Test fun joiningLeadsToTheHomeAppThenTheBoard() {
        homeIs("other.home")
        LauncherDevice.setMode(context, LauncherMode.Display)
        val server = ServerSocket(0)
        thread(isDaemon = true) {
            runCatching {
                while (true) server.accept().use { c ->
                    val r = c.getInputStream().bufferedReader()
                    val join = "/api/join" in r.readLine().orEmpty()
                    var n = 0
                    while (true) { val h = r.readLine(); if (h.isNullOrEmpty()) break; if (h.startsWith("content-length:", true)) n = h.substringAfter(":").trim().toInt() }
                    repeat(n) { r.read() }
                    val b = (if (join) """{"token":"made-up","member":{"id":"d1","name":"Hall","access":"display"},"server":{"name":"The Bakers"}}""" else "{}").toByteArray()
                    c.getOutputStream().write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: ${b.size}\r\nConnection: close\r\n\r\n".toByteArray() + b)
                }
            }
        }
        try {
            rule.setContent { LauncherApp() }
            rule.onNodeWithText("Server address").performTextInput("http://127.0.0.1:${server.localPort}")
            rule.onNodeWithText("Display code").performTextInput("abcd")
            rule.onNodeWithText("Connect").performClick()
            rule.waitUntil(10_000) { rule.onAllNodes(hasText("This display has joined the family")).fetchSemanticsNodes().isNotEmpty() }
            assertEquals("display", Prefs(context).access)
            rule.mainClock.autoAdvance = false // the board never sits still
            rule.onNodeWithText("Not now").performClick()
            rule.mainClock.advanceTimeBy(500)
            gone("has joined the family"); gone("Connect")
            assertTrue(Prefs(context).joined)
        } finally { server.close() }
    }

    @Test fun eachDeviceIsCalledWhatItIs() {
        assertEquals(listOf("tablet", "display", "TV"), LauncherMode.entries.map { it.noun })
    }

    @Test fun offersTheHomeAppOnceJoined() {
        homeIs("other.home"); homeList(true)
        var done = false
        rule.setContent { TvScale(0) { FinishSetup(LauncherMode.Display) { done = true } } }
        see("This display has joined the family")
        gone("whose tablet")
        rule.onNodeWithText("Choose the Home app").performClick()
        assertEquals(Settings.ACTION_HOME_SETTINGS, started())
        assertFalse(done)
        rule.onNodeWithText("Not now").performClick()
        assertTrue(done)
    }

    @Test fun saysSoWhereHomeCantBeChosen() {
        homeIs("other.home"); homeList(false)
        rule.setContent { TvScale(0) { FinishSetup(LauncherMode.Tv) {} } }
        rule.onNodeWithText("Choose the Home app").performClick()
        see("This TV doesn't let you choose a Home app")
        see(OVERRIDE)
        rule.onNodeWithText("Done").assertIsDisplayed()
    }

    @Test fun aKidsTabletSaysWhatAParentDoesNext() {
        homeIs(context.packageName)
        rule.setContent { TvScale(0) { FinishSetup(LauncherMode.Kids) {} } }
        see(WHERE_KIDS)
        see("FamLogic is this tablet's Home app")
        gone("Choose the Home app")
    }

    @Test fun thisDeviceSaysWhatItIsAndChangesIt() {
        homeIs("other.home"); homeList(true)
        LauncherDevice.setMode(context, LauncherMode.Display)
        var changing = false
        rule.setContent { TvScale(0) { ThisDevice(TvConfig(context), JSONObject(), CREAM_LOOK) { changing = true } } }
        see("Family display"); see("Another app")
        gone("Screen time")
        rule.onNodeWithText("Use FamLogic").performClick()
        assertEquals(Settings.ACTION_HOME_SETTINGS, started())
        rule.onNodeWithText("Change").performClick()
        assertTrue(changing)
    }

    @Test fun changingSaysWhatIsLostFirst() {
        LauncherDevice.setMode(context, LauncherMode.Display)
        rule.setContent { TvScale(0) { ChangeMode(CREAM_LOOK) {} } }
        rule.onNodeWithText("Android TV").performClick()
        see("This device forgets everything")
        see("Parent PIN")
        rule.onNodeWithText("Cancel").performClick()
        see("What is this device for?")
        assertEquals(LauncherMode.Display, LauncherDevice.mode(context))
    }

    /** The app's theme may be light where these pages are dark, which would hide what's typed. */
    @Test fun everyTextBoxUsesTheBoardsColors() {
        val boxes = java.io.File("src/launcher").walkTopDown().filter { it.extension == "kt" }.sumOf { f ->
            f.readText().split("OutlinedTextField(").drop(1).onEach { assertTrue(f.name, "colors = fieldColors(" in it.substringBefore("\n        }")) }.size
        }
        assertTrue(boxes >= 4)
    }
}

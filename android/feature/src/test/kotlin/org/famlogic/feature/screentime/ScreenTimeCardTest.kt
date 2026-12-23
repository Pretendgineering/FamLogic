package org.famlogic.feature.screentime

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.LauncherAppRule
import org.famlogic.core.api.models.LauncherBedtime
import org.famlogic.core.api.models.LauncherDevice
import org.famlogic.core.api.models.LauncherPolicy
import org.famlogic.core.api.models.LauncherPolicyView
import org.famlogic.core.api.models.LauncherRequest
import org.famlogic.core.api.models.LauncherSchool
import org.famlogic.core.screentime.NoScreenTimeBackend
import org.famlogic.core.screentime.ScreenTimeBackend
import org.famlogic.core.screentime.ScreenTimeModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : ScreenTimeBackend by NoScreenTimeBackend {
    val log = mutableListOf<String>()
    var requests = listOf(LauncherRequest("r1", "d1", "m2", "app", "2026-12-22T10:00:00Z", app = "video", label = "Videos", note = "Please"))
    override suspend fun devices(groupId: String) = listOf(LauncherDevice("d1", "Mia's phone", "standard", true, "UTC", "launch", true, "m2"))
    override suspend fun requests(groupId: String) = requests
    override suspend fun members(groupId: String) = mapOf("m1" to "Mira Cedar", "m2" to "Mia Cedar")
    override suspend fun policy(groupId: String, deviceId: String) = LauncherPolicyView(deviceId, 3, LauncherPolicy("allowed", listOf(LauncherAppRule("video", "approval", label = "Videos")), LauncherBedtime(true, 1260, 420, 30), LauncherSchool(false, listOf(0, 1, 2, 3, 4), 510, 900)))
    override suspend fun savePolicy(groupId: String, deviceId: String, version: Long, policy: LauncherPolicy) {
        val conds = policy.apps.mapNotNull { a -> a.conditions?.let { c -> c.mode + ":" + c.items.joinToString("+") { it.kind + ":" + it.respKind } } }
        log += "policy v$version bed=${policy.bedtime.start} apps=${policy.apps.map { it.access }}" + if (conds.isEmpty()) "" else " conditions=$conds"
    }
    override suspend fun answer(groupId: String, requestId: String, approve: Boolean) { log += "answer $approve"; requests = emptyList() }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class ScreenTimeCardTest {
    @get:Rule val rule = createComposeRule()

    private fun show(fake: Fake): ScreenTimeModel {
        val m = ScreenTimeModel({ fake }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { ScreenTimeCard(m, isGroupAdmin = true) } } }
        return m
    }

    @Test fun aGuardianSeesTheRequestAndTheDeviceAndApproves() {
        val fake = Fake()
        show(fake)
        rule.onNodeWithText("Mia Cedar asks to open Videos").assertExists()
        rule.onNodeWithText("Mia's phone for Mia Cedar").assertExists()
        rule.onNodeWithText("Block launches through FamLogic. Closed apps will not open from FamLogic. They can still open from elsewhere on the phone.").assertExists()
        rule.onNodeWithText("Approve for Mia Cedar").performClick()
        rule.waitForIdle()
        assertEquals("answer true", fake.log.last())
        rule.onNodeWithText("Waiting for an answer").assertDoesNotExist()
    }

    @Test fun rulesAreEditedAndSavedOnTheVersionTheyWereReadAt() {
        val fake = Fake()
        show(fake)
        rule.onNodeWithText("Rules for Mia's phone").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Bedtime from").performTextReplacement("22:00")
        rule.onNodeWithText("Blocked: Videos").performClick()
        rule.onNodeWithText("Save rules").performClick()
        rule.waitForIdle()
        assertEquals("policy v3 bed=1320 apps=[blocked]", fake.log.last())
        rule.onNodeWithText("Screen time").assertExists()
    }

    @Test fun aConditionIsAddedToAnAppAndSavedWithIt() {
        val fake = Fake()
        show(fake)
        rule.onNodeWithText("Rules for Mia's phone").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Add a condition to Videos").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Remove condition 1 from Videos").assertExists()
        rule.onNodeWithText("Chores, condition 1 for Videos").performClick()
        rule.onNodeWithText("Any of these is true for Videos").performClick()
        rule.onNodeWithText("Save rules").performClick()
        rule.waitForIdle()
        assertEquals("policy v3 bed=1260 apps=[approval] conditions=[any:responsibility:chore]", fake.log.last())
    }

    @Test fun aBadTimeSaysSoAndSavesNothing() {
        val fake = Fake()
        show(fake)
        rule.onNodeWithText("Rules for Mia's phone").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("School until").performTextReplacement("later")
        rule.onNodeWithText("Save rules").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Enter times like 21:00.").assertExists()
        assertEquals(emptyList<String>(), fake.log)
    }

    @Test fun pictures() {
        val out = java.io.File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }
        show(Fake())
        rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(out, "screentime-standard-phone.png").path)
        rule.onNodeWithText("Rules for Mia's phone").performClick()
        rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(out, "screentime-rules-standard-phone.png").path)
    }
}

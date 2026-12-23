package org.famlogic.feature.home

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.height
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import java.time.LocalTime
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Camera
import org.famlogic.core.api.models.Member
import org.famlogic.core.cameras.CameraTileModel
import org.famlogic.core.cameras.CamerasBackend
import org.famlogic.core.cameras.SnapshotRefusal
import org.famlogic.core.cameras.SnapshotRefused
import org.famlogic.core.home.TileItem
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

private val PNG = java.util.Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")

private fun cam(id: String, name: String, canView: Boolean) = Camera(id, name, OffsetDateTime.parse("2026-12-20T00:00:00Z"), canView, Camera.Status.unknown)

private class FakeCams(var all: List<Camera>) : CamerasBackend {
    var refuse: SnapshotRefusal? = null
    val asked = mutableListOf<String>()
    override suspend fun list(groupId: String) = all
    override suspend fun add(groupId: String, name: String, address: String, username: String, password: String) = error("no")
    override suspend fun remove(groupId: String, cameraId: String) = error("no")
    override suspend fun viewers(groupId: String, cameraId: String): Set<String> = emptySet()
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun grant(groupId: String, cameraId: String, membershipId: String) = error("no")
    override suspend fun revoke(groupId: String, cameraId: String, membershipId: String) = error("no")
    override suspend fun snapshot(groupId: String, cameraId: String): ByteArray { asked += cameraId; refuse?.let { throw SnapshotRefused(it) }; return PNG }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1200dp-xxhdpi")
class CameraTileTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeCams, camera: String): CameraTileModel {
        val m = CameraTileModel({ b }, CoroutineScope(Dispatchers.Unconfined), now = { LocalTime.of(9, 5) })
        m.open("g1")
        val item = TileItem("camera-1", "camera.mine", 2, 2, 0, 0, if (camera.isEmpty()) emptyMap() else mapOf("camera" to camera))
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp).height(300.dp)) { CameraTileView(item, m) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun withNoCameraChosenTheTileSaysHowToChooseOne() {
        show(FakeCams(listOf(cam("c1", "Front door", true))), "")
        rule.onNodeWithText("Choose a camera in the tile's settings").assertExists()
    }

    @Test fun nothingIsReadUntilTheTapThenThePictureShowsWithItsTime() {
        val b = FakeCams(listOf(cam("c1", "Front door", true)))
        show(b, "c1")
        rule.onNodeWithText("Front door").assertExists()
        assertTrue(b.asked.isEmpty())
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        assertEquals(listOf("c1"), b.asked)
        rule.onNodeWithContentDescription("Picture from Front door").assertExists()
        rule.onNodeWithText("Snapshot taken at 9:05 AM. This is not live video.").assertExists()
        rule.onNodeWithText("Refresh picture").assertExists()
    }

    @Test fun aCameraThatIsNotViewableShowsNothingAndSaysSo() {
        val b = FakeCams(listOf(cam("c1", "Front door", false)))
        show(b, "c1")
        rule.onNodeWithText("You cannot see this camera").assertExists()
        assertTrue(b.asked.isEmpty())
    }

    @Test fun whenAccessIsLostTheLastPictureGoes() {
        val b = FakeCams(listOf(cam("c1", "Front door", true)))
        show(b, "c1")
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        b.refuse = SnapshotRefusal.NotAllowed
        rule.onNodeWithText("Refresh picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("You cannot see this camera").assertExists()
        rule.onNodeWithContentDescription("Picture from Front door").assertDoesNotExist()
    }

    @Test fun askingAgainTooSoonSaysWait() {
        val b = FakeCams(listOf(cam("c1", "Front door", true)))
        show(b, "c1")
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        b.refuse = SnapshotRefusal.TooSoon
        rule.onNodeWithText("Refresh picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Wait a moment, then ask again.").assertExists()
    }
}

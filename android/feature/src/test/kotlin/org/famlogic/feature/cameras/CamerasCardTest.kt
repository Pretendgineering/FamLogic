package org.famlogic.feature.cameras

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.LocalTime
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Camera
import org.famlogic.core.api.models.Member
import org.famlogic.core.cameras.CameraWords
import org.famlogic.core.cameras.CamerasBackend
import org.famlogic.core.cameras.CamerasModel
import org.famlogic.core.cameras.SnapshotRefusal
import org.famlogic.core.cameras.SnapshotRefused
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

/** A 1x1 PNG, so a picture decodes. */
private val PNG = java.util.Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")

internal fun cam(id: String, name: String, canView: Boolean, status: Camera.Status = Camera.Status.unknown, host: String? = null) =
    Camera(id = id, name = name, created = OffsetDateTime.parse("2026-12-20T00:00:00Z"), canView = canView, status = status, host = host)

internal class FakeCameras(var all: List<Camera>) : CamerasBackend {
    val log = mutableListOf<String>()
    var refuse: SnapshotRefusal? = null
    var granted = setOf("m2")
    override suspend fun list(groupId: String) = all
    override suspend fun add(groupId: String, name: String, address: String, username: String, password: String) { log += "add $name $address [$username]"; all = all + cam("cam_new", name, true) }
    override suspend fun remove(groupId: String, cameraId: String) { log += "remove $cameraId"; all = all.filter { it.id != cameraId } }
    override suspend fun viewers(groupId: String, cameraId: String) = granted
    override suspend fun members(groupId: String) = listOf(Member("m1", "Ash Cedar", true, false), Member("m2", "Birch Cedar", false, false))
    override suspend fun grant(groupId: String, cameraId: String, membershipId: String) { log += "grant $membershipId" }
    override suspend fun revoke(groupId: String, cameraId: String, membershipId: String) { log += "revoke $membershipId" }
    override suspend fun snapshot(groupId: String, cameraId: String): ByteArray { log += "snapshot $cameraId"; refuse?.let { throw SnapshotRefused(it) }; return PNG }
    var prefs: org.famlogic.core.api.models.CameraAlertPrefs? = null
    var frigate: org.famlogic.core.api.models.CameraFrigate? = null
    override suspend fun alerts(groupId: String) = prefs
    override suspend fun setAlerts(groupId: String, prefs: org.famlogic.core.api.models.CameraAlertPrefs): org.famlogic.core.api.models.CameraAlertPrefs { log += "alerts ${prefs.enabled} ${prefs.labels}"; this.prefs = prefs; return prefs }
    override suspend fun frigate(groupId: String) = frigate
    override suspend fun connectFrigate(groupId: String, address: String, username: String, password: String): org.famlogic.core.api.models.CameraFrigate {
        log += "connect $address [$username]"
        return org.famlogic.core.api.models.CameraFrigate(connected = true, matches = emptyList(), host = "frigate.lan").also { frigate = it }
    }
    override suspend fun matchFrigate(groupId: String, cameraId: String, name: String) { log += "match $cameraId $name" }
    override suspend fun disconnectFrigate(groupId: String) { log += "disconnect"; frigate = org.famlogic.core.api.models.CameraFrigate(connected = false, matches = emptyList()) }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class CamerasCardTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeCameras, admin: Boolean): CamerasModel {
        val m = CamerasModel({ b }, CoroutineScope(Dispatchers.Unconfined), now = { LocalTime.of(9, 5) })
        m.open("g1", admin)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { CamerasCard(m, admin) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun aViewerAsksForAPictureSeesWhenItWasTakenAndHidesIt() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        val m = show(b, admin = false)
        rule.onNodeWithText("Front door").assertExists()
        rule.onNodeWithText("Who can view").assertDoesNotExist()
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Snapshot taken at 9:05 AM. This is not live video.").assertExists()
        rule.onNodeWithContentDescription("Picture from Front door").assertExists()
        rule.onNodeWithText("Refresh picture").assertExists()
        rule.onNodeWithText("Hide").performClick()
        rule.onNodeWithText("Show picture").assertExists()
        assertTrue(m.state.value.pictures.isEmpty())
    }

    @Test fun leavingTheScreenDropsEveryPicture() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        val m = show(b, admin = false)
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        assertEquals(1, m.state.value.pictures.size)
        m.close()
        assertTrue(m.state.value.pictures.isEmpty())
    }

    @Test fun askingAgainTooSoonSaysWaitAndKeepsThePicture() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        show(b, admin = false)
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        b.refuse = SnapshotRefusal.TooSoon
        rule.onNodeWithText("Refresh picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText(CameraWords.TOO_SOON).assertExists()
        rule.onNodeWithContentDescription("Picture from Front door").assertExists()
    }

    @Test fun aCameraThatCannotBeReadOrIsNoLongerYoursSaysSo() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true, Camera.Status.offline)))
        show(b, admin = false)
        rule.onNodeWithText("Offline").assertExists()
        b.refuse = SnapshotRefusal.Unreachable
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText(CameraWords.UNREACHABLE).assertExists()
        b.refuse = SnapshotRefusal.NotAllowed
        rule.onNodeWithText("Show picture").performClick()
        rule.waitForIdle()
        rule.onNodeWithText(CameraWords.NOT_ALLOWED).assertExists()
    }

    @Test fun nothingSharedSaysWhoCanShare() {
        show(FakeCameras(emptyList()), admin = false)
        rule.onNodeWithText(CameraWords.NONE).assertExists()
    }

    @Test fun anAdminAddsGrantsAndRemovesWithoutBeingGivenAViewingGrant() {
        val b = FakeCameras(listOf(cam("c1", "Garage", false, host = "cam.home.example")))
        show(b, admin = true)
        rule.onNodeWithText("cam.home.example").assertExists()
        rule.onNodeWithText("You do not have a viewing grant for this camera.").assertExists()
        rule.onNodeWithText("Show picture").assertDoesNotExist()
        rule.onNodeWithContentDescription("Name").performTextInput("Porch")
        rule.onNodeWithContentDescription("Picture address").performTextInput("http://cam.home.example/snap.jpg")
        rule.onNodeWithText("Add camera").performClick()
        rule.waitForIdle()
        assertEquals(listOf("add Porch http://cam.home.example/snap.jpg []"), b.log)
        rule.onNodeWithText("Porch").assertExists()

        rule.onAllNodesWithText("Who can view")[0].performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Who can view Garage").assertExists()
        rule.onNodeWithContentDescription("Ash Cedar").performClick()
        rule.onNodeWithContentDescription("Birch Cedar").performClick()
        rule.waitForIdle()
        assertEquals(listOf("add Porch http://cam.home.example/snap.jpg []", "grant m1", "revoke m2"), b.log)
        rule.onNodeWithText("Done").performClick()

        rule.onAllNodesWithText("Remove")[0].performClick()
        rule.onNodeWithText("Keep it").performClick()
        rule.onAllNodesWithText("Remove")[0].performClick()
        rule.onNodeWithText("Remove camera").performClick()
        rule.waitForIdle()
        assertEquals("remove c1", b.log.last())
    }

    @Test fun aViewerChoosesWhenToBeToldAndAboutWhat() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        b.prefs = org.famlogic.core.api.models.CameraAlertPrefs(enabled = false, labels = listOf("person"))
        show(b, admin = false)
        rule.onNodeWithText("Tell me about").assertDoesNotExist()
        rule.onNodeWithContentDescription("Alert me when a camera sees something").performClick()
        rule.waitForIdle()
        assertEquals("alerts true [person]", b.log.last())
        rule.onNodeWithContentDescription("Car").performClick()
        rule.waitForIdle()
        assertEquals("alerts true [person, car]", b.log.last())
        rule.onNodeWithContentDescription("Person").performClick()
        rule.waitForIdle()
        assertEquals("alerts true [car]", b.log.last())
        rule.onNodeWithText("Camera alerts from Frigate").assertDoesNotExist()
    }

    @Test fun noAlertsSectionWhenTheServerHasNone() {
        show(FakeCameras(listOf(cam("c1", "Front door", true))), admin = false)
        rule.onNodeWithText("My alerts").assertDoesNotExist()
    }

    @Test fun anAdminConnectsFrigateMatchesACameraAndDisconnects() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        b.frigate = org.famlogic.core.api.models.CameraFrigate(connected = false, matches = emptyList())
        show(b, admin = true)
        rule.onNodeWithContentDescription("Frigate address").performTextInput("http://frigate.lan:5000")
        rule.onNodeWithText("Connect Frigate").performClick()
        rule.waitForIdle()
        assertEquals("connect http://frigate.lan:5000 []", b.log.last())
        rule.onNodeWithText("Connected to frigate.lan. Match each camera to its name in Frigate; a camera with no match sends no alerts.").assertExists()
        rule.onNodeWithContentDescription("Front door: name in Frigate").performTextInput("front_door")
        rule.onNodeWithText("Save match for Front door").performClick()
        rule.waitForIdle()
        assertEquals("match c1 front_door", b.log.last())
        rule.onNodeWithText("Disconnect Frigate").performClick()
        rule.onNodeWithText("Camera alerts stop and the matches are forgotten. The cameras and everyone's viewing grants stay.").assertExists()
        rule.onNodeWithText("Disconnect").performClick()
        rule.waitForIdle()
        assertEquals("disconnect", b.log.last())
    }

    @Test fun frigateControlsAreNotShownToAnyoneButAnAdmin() {
        val b = FakeCameras(listOf(cam("c1", "Front door", true)))
        b.frigate = org.famlogic.core.api.models.CameraFrigate(connected = true, matches = emptyList(), host = "frigate.lan")
        show(b, admin = false)
        rule.onNodeWithText("Camera alerts from Frigate").assertDoesNotExist()
    }
}

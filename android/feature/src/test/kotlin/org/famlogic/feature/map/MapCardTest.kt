package org.famlogic.feature.map

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.LocationBattery
import org.famlogic.core.api.models.LocationPerson
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.api.models.LocationShown
import org.famlogic.core.api.models.LocationViewer
import org.famlogic.core.api.models.MapServices
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Place
import org.famlogic.core.api.models.PlacePoint
import org.famlogic.core.api.models.PlaceRequest
import org.famlogic.core.map.MapBackend
import org.famlogic.core.map.MapModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val HOME = PlacePoint(51.5, -0.12)

private class Fake : MapBackend {
    val log = mutableListOf<String>()
    var places = listOf(Place("p1", "m1", true, "School", "", Place.Color.blue, Place.Shape.circle, HOME, 300, emptyList(), "", true, "x"))
    var set = LocationSettings(false, LocationSettings.Audience.selected, emptyList(), LocationSettings.Precision.approximate, LocationSettings.Mode.indefinite, "", false, "", false)
    override suspend fun members(groupId: String) = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun places(groupId: String) = places
    override suspend fun addPlace(groupId: String, request: PlaceRequest): Place { log += "add ${request.name} r=${request.radiusM}"; return places.first() }
    override suspend fun removePlace(groupId: String, placeId: String) { log += "remove $placeId"; places = places.filter { it.id != placeId } }
    override suspend fun settings(groupId: String) = set
    override suspend fun saveSettings(groupId: String, settings: LocationSettings): LocationSettings { log += "save ${settings.enabled} ${settings.viewers}"; set = settings.copy(sharing = settings.enabled); return set }
    override suspend fun pause(groupId: String, minutes: Int) = set
    override suspend fun resume(groupId: String) = set
    override suspend fun people(groupId: String) = listOf(
        LocationPerson("m2", LocationPerson.State.live, OffsetDateTime.now().toString(), LocationShown(HOME.lat + 0.0004, HOME.lng, 5.0, LocationShown.Precision.exact), null, LocationBattery(64, false)),
    )
    override suspend fun viewers(groupId: String) = if (set.sharing) listOf(LocationViewer("m2", LocationViewer.Precision.approximate)) else emptyList()
    var pictures = false
    override suspend fun services(groupId: String): MapServices? = if (pictures) MapServices(true, "https://t.example/{z}/{x}/{y}.png", "Test attribution", false) else null
    override suspend fun search(groupId: String, text: String) = emptyList<org.famlogic.core.api.models.MapSearchResult>()
    var keep = true
    override suspend fun report(groupId: String, reading: org.famlogic.core.api.models.LocationReading): Boolean { log += "report ${reading.lat > 0} acc=${reading.accuracyM} battery=${reading.batteryPercent}"; return keep }
    override suspend fun zones(groupId: String) = emptyList<org.famlogic.core.api.models.PrivacyZone>()
    override suspend fun addZone(groupId: String, zone: org.famlogic.core.api.models.PrivacyZoneInput) { log += "zone ${zone.name} ${zone.mode.value}" }
    override suspend fun previewZones(groupId: String, lat: Double, lng: Double) = "People would see nothing."
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3000dp-xxhdpi")
class MapCardTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    @Test fun aMapPictureAppearsOnlyWhenTheAdminSwitchedItOn() {
        val asked = mutableListOf<String>()
        val loader = org.famlogic.feature.map.TileLoader { url -> asked += url; null }
        fun show(pictures: Boolean) {
            val b = Fake().apply { this.pictures = pictures }
            val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
            m.open("g1", "m1")
            rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.map.LocalTileLoader provides loader) { FamTheme(UiPrefs()) { MapCard(m) } } }
            rule.waitForIdle()
        }
        show(false)
        rule.onNodeWithContentDescription("Map picture").assertDoesNotExist()
        assertEquals(emptyList<String>(), asked)
    }

    @Test fun withMapPicturesOnEachPictureIsReadFromTheTileAddress() {
        val asked = java.util.Collections.synchronizedList(mutableListOf<String>())
        val loader = org.famlogic.feature.map.TileLoader { url -> asked += url; null }
        val b = Fake().apply { pictures = true }
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.map.LocalTileLoader provides loader) { FamTheme(UiPrefs()) { MapCard(m) } } }
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Map picture").assertExists()
        rule.onNodeWithText("Test attribution").assertExists()
        assertEquals(9, asked.size)
        assert(asked.all { it.startsWith("https://t.example/16/") && it.endsWith(".png") })
    }

    @Test fun whoIsSharingMySharingAndPlaces() {
        val b = Fake()
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        rule.setContent { FamTheme(UiPrefs()) { MapCard(m) } }
        rule.waitForIdle()
        rule.onNodeWithText("Sharing now. At School. Battery 64%").assertExists()
        rule.onNodeWithText("Sharing is off. Nobody can see where you are.").assertExists()
        // Turning sharing on offers who and how closely; nothing is shared until it is saved.
        rule.onNodeWithText("Share my position with this group", substring = true).performClick()
        rule.onAllNodesWithText("Jonas")[1].performClick()
        rule.onNodeWithText("Save sharing choices").performClick()
        rule.waitForIdle()
        assertEquals("save true [m2]", b.log.last())
        rule.onNodeWithText("You are sharing with 1 person, to about 1 km.").assertExists()
        rule.onNodeWithText("Who can see me now").assertExists()
        // A place is added by typed coordinates and removed again.
        rule.onNodeWithText("Add a place").performClick()
        rule.onNodeWithContentDescription("Name").performTextInput("Gran's")
        rule.onNodeWithContentDescription("Latitude").performTextInput("51.5")
        rule.onNodeWithContentDescription("Longitude").performTextInput("-0.12")
        rule.onNodeWithText("Save place").performClick()
        rule.waitForIdle()
        assertEquals("add Gran's r=150", b.log.last())
        out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "map-phone.png").path)
        // A private zone hides me inside it; the preview says what people would see.
        rule.onNodeWithText("Add a private zone").performClick()
        rule.onNodeWithContentDescription("Zone name").performTextInput("Home")
        rule.onNodeWithContentDescription("Zone latitude").performTextInput("51.5")
        rule.onNodeWithContentDescription("Zone longitude").performTextInput("-0.12")
        rule.onNodeWithText("What would people see here").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("People would see nothing.").assertExists()
        rule.onNodeWithText("Add private zone").performClick()
        rule.waitForIdle()
        assertEquals("zone Home hidden", b.log.last())
        rule.onNodeWithText("Remove School").performClick()
        rule.waitForIdle()
        assertEquals("remove p1", b.log.last())
    }

    private class FakePhone(override var allowed: Boolean) : PhoneLocation {
        var asked = 0
        override fun ask() { asked++ }
        override suspend fun fix() = org.famlogic.core.map.PhoneFix(HOME.lat, HOME.lng, 12.0, 80, false)
    }

    @Test fun locationIsAskedForOnlyOnceSharingIsOnAndExplainedFirst() {
        val b = Fake().apply { set = set.copy(enabled = true, sharing = true) }
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        val phone = FakePhone(false)
        rule.mainClock.autoAdvance = false
        rule.setContent { FamTheme(UiPrefs()) { MapCard(m, phone) } }
        rule.mainClock.advanceTimeByFrame()
        rule.onNodeWithText(org.famlogic.core.map.PositionWords.WHY).assertExists()
        assertEquals(0, phone.asked)
        rule.onNodeWithText("Allow location").performClick()
        assertEquals(1, phone.asked)
        assertEquals(emptyList<String>(), b.log.filter { it.startsWith("report") })
    }

    @Test fun anAllowedPhoneSendsItsPositionWhileSharingIsOnAndSaysSo() {
        val b = Fake().apply { set = set.copy(enabled = true, sharing = true) }
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        rule.mainClock.autoAdvance = false
        rule.setContent { FamTheme(UiPrefs()) { MapCard(m, FakePhone(true)) } }
        rule.mainClock.advanceTimeByFrame()
        rule.mainClock.advanceTimeBy(100)
        rule.onNodeWithText("Sharing is on. This phone sends where you are while this screen is open.", substring = true).assertExists()
        assertEquals("report true acc=12.0 battery=80", b.log.last { it.startsWith("report") })
        rule.onNodeWithText("Allow location").assertDoesNotExist()
        rule.onNodeWithText("Send my position now").assertExists()
        // The server keeps nothing while sharing is paused, and the screen says so.
        b.keep = false
        m.report(org.famlogic.core.map.PhoneFix(HOME.lat, HOME.lng))
        rule.mainClock.advanceTimeBy(100)
        assertEquals(org.famlogic.core.map.PositionWords.NOT_KEPT, m.state.value.sentLine)
    }
}

package org.famlogic.core.map

import java.time.Instant
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.LocationPerson
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.api.models.LocationShown
import org.famlogic.core.api.models.LocationViewer
import org.famlogic.core.api.models.MapServices
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Place
import org.famlogic.core.api.models.PlacePoint
import org.famlogic.core.api.models.PlaceRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private val HOME = PlacePoint(51.5, -0.12)
private fun place(id: String, name: String, radius: Int = 300, shared: Boolean = true) =
    Place(id, "m1", shared, name, "", Place.Color.blue, Place.Shape.circle, HOME, radius, emptyList(), "", true, "x")
private fun person(state: LocationPerson.State, at: String = "", lat: Double? = null, precision: LocationShown.Precision = LocationShown.Precision.exact, status: String? = null) =
    LocationPerson("m2", state, at, lat?.let { LocationShown(it, HOME.lng, 1.0, precision) }, status)
private fun settings(enabled: Boolean = false, sharing: Boolean = false) = LocationSettings(
    enabled, LocationSettings.Audience.selected, emptyList(), LocationSettings.Precision.approximate, LocationSettings.Mode.indefinite, "", false, "", sharing,
)

private class Fake : MapBackend {
    val log = mutableListOf<String>()
    var places = listOf(place("p1", "School"))
    var set = settings()
    override suspend fun members(groupId: String) = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun places(groupId: String) = places
    override suspend fun addPlace(groupId: String, request: PlaceRequest): Place { log += "add ${request.name} ${request.centre!!.lat},${request.centre!!.lng} r=${request.radiusM} shared=${request.shared}"; return place("p9", request.name) }
    override suspend fun removePlace(groupId: String, placeId: String) { log += "remove $placeId" }
    override suspend fun settings(groupId: String) = set
    override suspend fun saveSettings(groupId: String, settings: LocationSettings): LocationSettings { log += "save ${settings.enabled} ${settings.audience.value} ${settings.viewers} ${settings.precision.value} ${settings.mode.value} battery=${settings.battery}"; set = settings.copy(sharing = settings.enabled); return set }
    override suspend fun pause(groupId: String, minutes: Int): LocationSettings { log += "pause $minutes"; return set }
    override suspend fun resume(groupId: String): LocationSettings { log += "resume"; return set }
    override suspend fun people(groupId: String) = emptyList<LocationPerson>()
    override suspend fun viewers(groupId: String) = emptyList<LocationViewer>()
    override suspend fun services(groupId: String): MapServices? = null
    override suspend fun search(groupId: String, text: String) = emptyList<org.famlogic.core.api.models.MapSearchResult>()
    var zones = listOf(org.famlogic.core.api.models.PrivacyZone("z1", "Home", 51.5, -0.12, 150, org.famlogic.core.api.models.PrivacyZone.Mode.hidden, "", ""))
    override suspend fun zones(groupId: String) = zones
    override suspend fun addZone(groupId: String, zone: org.famlogic.core.api.models.PrivacyZoneInput) { log += "zone ${zone.name} ${zone.mode.value} r=${zone.radiusM} status=${zone.status} until=${zone.until != null}" }
    override suspend fun removeZone(groupId: String, zoneId: String) { log += "removezone $zoneId" }
    override suspend fun previewZones(groupId: String, lat: Double, lng: Double) = "Nobody would see where you are."
}

class MapTest {
    private val now = Instant.parse("2026-12-22T12:00:00Z")

    @Test fun anOldPositionIsNeverWordedAsNow() {
        assertEquals("Sharing now", MapWords.stateLine(person(LocationPerson.State.live, "2026-12-22T11:59:00Z"), now))
        assertEquals("Updated 30 minutes ago", MapWords.stateLine(person(LocationPerson.State.recent, "2026-12-22T11:30:00Z"), now))
        assertEquals("Last seen 4 hours ago", MapWords.stateLine(person(LocationPerson.State.stale, "2026-12-22T08:00:00Z"), now))
        assertEquals("Paused sharing", MapWords.stateLine(person(LocationPerson.State.paused), now))
        assertEquals("No position yet", MapWords.stateLine(person(LocationPerson.State.unavailable), now))
    }

    @Test fun aPositionIsWordedAsAPlaceOrARoundedPointAndHowClosely() {
        val school = place("p", "School")
        assertEquals("At School", MapWords.whereLine(person(LocationPerson.State.live, lat = HOME.lat + 0.0005), listOf(school)))
        assertEquals(String.format(java.util.Locale.ROOT, "Near %.3f, %.3f, to about 1 km", HOME.lat + 0.1, HOME.lng), MapWords.whereLine(person(LocationPerson.State.live, lat = HOME.lat + 0.1, precision = LocationShown.Precision.approximate), listOf(school)))
        assertEquals("", MapWords.whereLine(person(LocationPerson.State.paused), listOf(school)))
        assertEquals("At school", MapWords.whereLine(person(LocationPerson.State.live, status = "At school"), emptyList()))
        assertEquals("Battery 8%, charging", MapWords.batteryLine(person(LocationPerson.State.live).copy(battery = org.famlogic.core.api.models.LocationBattery(8, true))))
        assertEquals("", MapWords.batteryLine(person(LocationPerson.State.live)))
    }

    @Test fun placesAndTypedCoordinates() {
        assertEquals("Circle, 300 m, shared", MapWords.placeLine(place("p", "School")))
        assertEquals("Circle, 150 m, only you", MapWords.placeLine(place("p", "Park", 150, shared = false)))
        assertEquals(51.5, MapWords.parseCoord("51,5", 90.0)!!, 0.0)
        assertNull(MapWords.parseCoord("95", 90.0))
        assertNull(MapWords.parseCoord("", 90.0))
        assertNull(MapWords.parseCoord("abc", 180.0))
        assertFalse(PlaceDraft("A", lat = "51.5", lng = "-0.1", radius = "10").ready())
        assertTrue(PlaceDraft("A", lat = "51.5", lng = "-0.1", radius = "25").ready())
    }

    @Test fun sharingIsSavedAsChosenAndPausedAndPlacesAreAddedAndRemoved() {
        val b = Fake()
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        assertEquals(listOf("Jonas"), m.others.map { it.displayName })
        assertEquals("Sharing is off. Nobody can see where you are.", MapWords.sharingLine(m.state.value.settings!!, 0))
        m.draft { it.copy(enabled = true, battery = true) }
        m.toggleViewer("m2", true)
        m.saveSharing()
        assertEquals("save true selected [m2] approximate indefinite battery=true", b.log.last())
        assertEquals("Sharing choices saved.", m.state.value.note)
        m.pause(60)
        assertEquals("pause 60", b.log.last())
        m.pause(0)
        assertEquals("resume", b.log.last())
        m.startPlace()
        m.editPlace(PlaceDraft("Gran's", lat = "51,5", lng = "-0.12", radius = "200", shared = true))
        m.savePlace()
        assertEquals("add Gran's 51.5,-0.12 r=200 shared=true", b.log.last())
        assertNull(m.state.value.adding)
        m.removePlace(b.places.first())
        assertEquals("remove p1", b.log.last())
    }

    @Test fun aPrivateZoneIsAddedPreviewedAndRemoved() {
        val b = Fake()
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        assertEquals("Hidden, 150 m", ZoneWords.line(b.zones.first()))
        assertEquals("Words only: At school, 100 m", ZoneWords.line(b.zones.first().copy(mode = org.famlogic.core.api.models.PrivacyZone.Mode.status, status = "At school", radiusM = 100)))
        m.startZone()
        m.editZone(ZoneDraft("Gran's", "51.5", "-0.12", "200", "status", ""))
        assertFalse(m.state.value.zone!!.ready())
        m.editZone(m.state.value.zone!!.copy(status = "Away"))
        m.previewZone()
        assertEquals("Nobody would see where you are.", m.state.value.zonePreview)
        m.saveZone()
        assertEquals("zone Gran's status r=200 status=Away until=false", b.log.last())
        m.removeZone(b.zones.first())
        assertEquals("removezone z1", b.log.last())
        // An end time in the past is refused.
        m.startZone()
        m.editZone(ZoneDraft("Past", "51.5", "-0.12", "200", "hidden", "", "2020-01-01 10:00"))
        m.saveZone()
        assertEquals("Choose an end time in the future, or leave it empty for always.", m.state.value.error)
    }

    @Test fun thisPhonesPositionFillsTheFormsAndAMissingFixIsSaidPlainly() {
        val b = Fake()
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        m.startPlace(); m.startZone()
        m.useHere(PhoneFix(HOME.lat, HOME.lng))
        assertEquals(String.format(java.util.Locale.ROOT, "%.5f", HOME.lat), m.state.value.adding!!.lat)
        assertEquals(m.state.value.adding!!.lng, m.state.value.zone!!.lng)
        m.useHere(null)
        assertEquals(PositionWords.NO_FIX, m.state.value.error)
        m.report(null)
        assertEquals(PositionWords.NO_FIX, m.state.value.sentLine)
        assertEquals("Position sent at 9:05 AM.".replace(" AM", java.time.format.DateTimeFormatter.ofPattern(" a", java.util.Locale.getDefault()).format(java.time.LocalTime.of(9, 5))), PositionWords.sent(java.time.LocalTime.of(9, 5)))
    }

    @Test fun aTimedShareNeedsATimeInTheFuture() {
        val b = Fake()
        val m = MapModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1")
        m.draft { it.copy(enabled = true, mode = LocationSettings.Mode.until) }
        m.typeUntil("2020-01-01 10:00")
        m.saveSharing()
        assertEquals("Choose a time in the future, or share until you turn it off.", m.state.value.error)
        assertTrue(b.log.isEmpty())
        m.typeUntil(OffsetDateTime.now().plusHours(3).toLocalDateTime().toString().replace('T', ' ').take(16))
        m.saveSharing()
        assertTrue(b.log.last().contains("until"))
    }
}

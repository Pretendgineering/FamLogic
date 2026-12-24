package org.famlogic.core.map

import java.time.Instant
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.MapApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.LocationPause
import org.famlogic.core.api.models.LocationPerson
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.api.models.LocationViewer
import org.famlogic.core.api.models.MapServices
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Place
import org.famlogic.core.api.models.PlacePoint
import org.famlogic.core.api.models.PlaceRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What the Map part needs from the server. The server decides who may see whom and what a position is blurred to. */
interface MapBackend {
    suspend fun members(groupId: String): List<Member>
    suspend fun places(groupId: String): List<Place>
    suspend fun addPlace(groupId: String, request: PlaceRequest): Place
    suspend fun removePlace(groupId: String, placeId: String)
    suspend fun settings(groupId: String): LocationSettings
    suspend fun saveSettings(groupId: String, settings: LocationSettings): LocationSettings
    suspend fun pause(groupId: String, minutes: Int): LocationSettings
    suspend fun resume(groupId: String): LocationSettings
    /** Who is sharing with me; empty for someone the server shows nobody to. */
    suspend fun people(groupId: String): List<LocationPerson>
    suspend fun viewers(groupId: String): List<LocationViewer>
    suspend fun services(groupId: String): MapServices?
    suspend fun search(groupId: String, text: String): List<org.famlogic.core.api.models.MapSearchResult>
    /** Sends this phone's position. True when the server kept it (sharing is on and not paused). */
    suspend fun report(groupId: String, reading: org.famlogic.core.api.models.LocationReading): Boolean = false
    /** Only my own private zones; nobody else ever sees this list. */
    suspend fun zones(groupId: String): List<org.famlogic.core.api.models.PrivacyZone> = emptyList()
    suspend fun addZone(groupId: String, zone: org.famlogic.core.api.models.PrivacyZoneInput): Unit = error("no server")
    suspend fun removeZone(groupId: String, zoneId: String): Unit = error("no server")
    /** In plain words, what people would see of me from this point. */
    suspend fun previewZones(groupId: String, lat: Double, lng: Double): String = ""
    /** One day (yyyy-MM-dd, UTC) of someone's history; a [ShellProblem.notFound] when it is not shared with me. */
    suspend fun history(groupId: String, person: String, day: String): List<org.famlogic.core.api.models.LocationHistoryPoint> = emptyList()
    /** Deletes my own history from a day (yyyy-MM-dd) on, or all of it when empty. */
    suspend fun deleteHistory(groupId: String, from: String): Unit = error("no server")
}

object NoMapBackend : MapBackend {
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun places(groupId: String): List<Place> = emptyList()
    override suspend fun addPlace(groupId: String, request: PlaceRequest): Place = error("no server")
    override suspend fun removePlace(groupId: String, placeId: String) = error("no server")
    override suspend fun settings(groupId: String): LocationSettings = error("no server")
    override suspend fun saveSettings(groupId: String, settings: LocationSettings): LocationSettings = error("no server")
    override suspend fun pause(groupId: String, minutes: Int): LocationSettings = error("no server")
    override suspend fun resume(groupId: String): LocationSettings = error("no server")
    override suspend fun people(groupId: String): List<LocationPerson> = emptyList()
    override suspend fun viewers(groupId: String): List<LocationViewer> = emptyList()
    override suspend fun services(groupId: String): MapServices? = null
    override suspend fun search(groupId: String, text: String): List<org.famlogic.core.api.models.MapSearchResult> = emptyList()
}

class ApiMapBackend(private val baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : MapBackend {
    private val api = MapApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun places(groupId: String) = guarded { api.listPlaces(groupId).places }
    override suspend fun addPlace(groupId: String, request: PlaceRequest) = guarded { api.createPlace(groupId, request) }
    override suspend fun removePlace(groupId: String, placeId: String) { guarded { api.archivePlace(groupId, placeId) } }
    override suspend fun settings(groupId: String) = guarded { api.getLocationSharing(groupId) }
    override suspend fun saveSettings(groupId: String, settings: LocationSettings) = guarded { api.setLocationSharing(groupId, settings) }
    override suspend fun pause(groupId: String, minutes: Int) = guarded { api.pauseLocationSharing(groupId, LocationPause(minutes)) }
    override suspend fun resume(groupId: String) = guarded { api.resumeLocationSharing(groupId) }
    override suspend fun people(groupId: String) = try { guarded { api.listLocationPeople(groupId).people } } catch (e: ShellProblem) { if (e.offline || e.signedOut) throw e else emptyList() }
    override suspend fun viewers(groupId: String) = try { guarded { api.listLocationViewers(groupId).viewers } } catch (e: ShellProblem) { if (e.offline || e.signedOut) throw e else emptyList() }
    override suspend fun services(groupId: String) = try { guarded { api.getMapServices(groupId) } } catch (e: ShellProblem) { if (e.offline || e.signedOut) throw e else null }
    override suspend fun search(groupId: String, text: String) = guarded { api.searchMapPlaces(groupId, text).results }
    override suspend fun report(groupId: String, reading: org.famlogic.core.api.models.LocationReading) = guarded { api.reportLocation(groupId, reading).kept }
    override suspend fun zones(groupId: String) = guarded { api.listPrivacyZones(groupId).zones }
    override suspend fun addZone(groupId: String, zone: org.famlogic.core.api.models.PrivacyZoneInput) { guarded { api.createPrivacyZone(groupId, zone) } }
    override suspend fun removeZone(groupId: String, zoneId: String) { guarded { api.removePrivacyZone(groupId, zoneId) } }
    override suspend fun previewZones(groupId: String, lat: Double, lng: Double) = guarded { api.previewPrivacyZones(groupId, lat, lng, org.famlogic.core.api.apis.MapApi.PrecisionPreviewPrivacyZones.exact).text }

    override suspend fun history(groupId: String, person: String, day: String) = guarded { api.getLocationHistory(groupId, person, day).points }
    override suspend fun deleteHistory(groupId: String, from: String) { guarded { api.deleteLocationHistory(groupId, from.ifEmpty { null }) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409, notFound = e.statusCode == 404)
    }
}

/** The same plain words as web/src/map/words.ts. An old position is never worded as where someone is now. */
object MapWords {
    fun precisionWords(p: String) = when (p) { "exact" -> "exactly"; "approximate" -> "to about 1 km"; "city" -> "to about 11 km"; else -> p }

    fun ago(at: String, now: Instant = Instant.now()): String {
        val then = runCatching { OffsetDateTime.parse(at).toInstant() }.getOrNull() ?: return ""
        val s = Math.max(0L, now.epochSecond - then.epochSecond)
        return when {
            s < 90 -> "just now"
            s < 5400 -> "${Math.round(s / 60.0)} minutes ago"
            s < 129600 -> "${Math.round(s / 3600.0)} hours ago"
            else -> "${Math.round(s / 86400.0)} days ago"
        }
    }

    fun stateLine(p: LocationPerson, now: Instant = Instant.now()) = when (p.state) {
        LocationPerson.State.live -> "Sharing now"
        LocationPerson.State.recent -> "Updated ${ago(p.at, now)}"
        LocationPerson.State.stale -> "Last seen ${ago(p.at, now)}"
        LocationPerson.State.paused -> "Paused sharing"
        else -> "No position yet"
    }

    /** A position in words: the nearest saved place it is inside, or the rounded point and how closely. */
    fun whereLine(p: LocationPerson, places: List<Place>): String {
        val pos = p.position ?: return p.status.orEmpty()
        places.firstOrNull { within(it, pos.lat, pos.lng) }?.let { return "At ${it.name}" }
        return "Near ${"%.3f".format(pos.lat)}, ${"%.3f".format(pos.lng)}, ${precisionWords(pos.precision.value)}"
    }

    private fun within(pl: Place, lat: Double, lng: Double): Boolean {
        if (pl.shape == Place.Shape.circle) {
            val r = 6371000.0
            val rad = Math.PI / 180
            val dLat = (lat - pl.centre.lat) * rad
            val dLng = (lng - pl.centre.lng) * rad
            val h = Math.sin(dLat / 2).let { it * it } + Math.cos(pl.centre.lat * rad) * Math.cos(lat * rad) * Math.sin(dLng / 2).let { it * it }
            return 2 * r * Math.asin(Math.sqrt(h)) <= pl.radiusM
        }
        var inside = false
        val c = pl.corners
        var j = c.size - 1
        for (i in c.indices) {
            if ((c[i].lat > lat) != (c[j].lat > lat) && lng < (c[j].lng - c[i].lng) * (lat - c[i].lat) / (c[j].lat - c[i].lat) + c[i].lng) inside = !inside
            j = i
        }
        return inside
    }

    fun placeLine(pl: Place) = (if (pl.shape == Place.Shape.circle) "Circle, ${pl.radiusM} m" else "Area with ${pl.corners.size} corners") + if (pl.shared) ", shared" else ", only you"

    fun batteryLine(p: LocationPerson) = p.battery?.let { "Battery ${it.percent}%${if (it.charging) ", charging" else ""}" } ?: ""

    /** A coordinate as typed; a comma may be the decimal mark. */
    fun parseCoord(v: String, max: Double): Double? = v.trim().replace(',', '.').toDoubleOrNull()?.takeIf { v.isNotBlank() && it.isFinite() && Math.abs(it) <= max }

    /** "2026-12-24 18:00" in the phone's own zone as an instant, or null when unreadable. */
    fun instantOf(text: String, zone: ZoneId = ZoneId.systemDefault()): OffsetDateTime? =
        runCatching { LocalDateTime.parse(text.trim().replace(' ', 'T')).atZone(zone).toOffsetDateTime() }.getOrNull()

    fun untilText(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
        runCatching { OffsetDateTime.parse(iso).atZoneSameInstant(zone).toLocalDateTime().toString().replace('T', ' ').take(16) }.getOrDefault("")

    fun sharingLine(s: LocationSettings, viewers: Int, now: OffsetDateTime = OffsetDateTime.now()): String {
        val paused = runCatching { OffsetDateTime.parse(s.pausedUntil).isAfter(now) }.getOrDefault(false)
        return when {
            s.sharing -> "You are sharing${if (viewers > 0) " with $viewers ${if (viewers == 1) "person" else "people"}" else ""}, ${precisionWords(s.precision.value)}."
            paused -> "Sharing is paused. Nothing is kept until you resume."
            s.enabled -> "Sharing is on but not active right now."
            else -> "Sharing is off. Nobody can see where you are."
        }
    }

    fun paused(s: LocationSettings, now: OffsetDateTime = OffsetDateTime.now()) = runCatching { OffsetDateTime.parse(s.pausedUntil).isAfter(now) }.getOrDefault(false)
}

object ZoneWords {
    val modes = listOf("hidden" to "Nothing at all", "status" to "Only words I choose", "city" to "My city only", "approximate" to "A rough area, about 1 km")
    private val short = mapOf("hidden" to "Hidden", "status" to "Words only", "city" to "City only", "approximate" to "About 1 km")

    fun line(z: org.famlogic.core.api.models.PrivacyZone, zone: ZoneId = ZoneId.systemDefault()): String =
        (short[z.mode.value] ?: z.mode.value) + (if (z.status.isNotEmpty()) ": ${z.status}" else "") + ", ${z.radiusM} m" +
            (if (z.until.isNotEmpty()) ", until ${MapWords.untilText(z.until, zone)}" else "")
}

/** Where this phone is now, as read by the phone's own location service. */
data class PhoneFix(val lat: Double, val lng: Double, val accuracyM: Double? = null, val batteryPercent: Int? = null, val charging: Boolean? = null)

object PositionWords {
    const val WHY = "To share where you are, FamLogic needs to see where this phone is. It reads the location only while this screen is open, and only to share it with the people you chose. You can switch sharing off or pause it at any time."
    const val NOT_KEPT = "Sharing is off or paused, so nothing was kept."
    const val NO_FIX = "This phone could not find where it is. Check that location is turned on in its settings."
    fun sent(at: java.time.LocalTime) = "Position sent at ${java.time.format.DateTimeFormatter.ofPattern("h:mm a", java.util.Locale.getDefault()).format(at)}."
}

/** A private zone being added; the centre is typed and [until] is empty for always. */
data class ZoneDraft(val name: String = "", val lat: String = "", val lng: String = "", val radius: String = "150", val mode: String = "hidden", val status: String = "", val until: String = "") {
    fun ready() = name.isNotBlank() && MapWords.parseCoord(lat, 90.0) != null && MapWords.parseCoord(lng, 180.0) != null && (radius.trim().toIntOrNull() ?: 0) in 25..5000 && (mode != "status" || status.isNotBlank())
}

/** A place being added: typed coordinates, a radius from 25 to 5000 metres, and whether the group sees it. */
data class PlaceDraft(val name: String = "", val query: String = "", val lat: String = "", val lng: String = "", val radius: String = "150", val shared: Boolean = false) {
    fun ready() = name.isNotBlank() && MapWords.parseCoord(lat, 90.0) != null && MapWords.parseCoord(lng, 180.0) != null && (radius.trim().toIntOrNull() ?: 0) in 25..5000
}

data class MapState(
    val loading: Boolean = true,
    val loaded: Boolean = false,
    val members: List<Member> = emptyList(),
    val places: List<Place> = emptyList(),
    val people: List<LocationPerson> = emptyList(),
    val viewers: List<LocationViewer> = emptyList(),
    val settings: LocationSettings? = null,
    /** The sharing choices being edited; saved together. */
    val draft: LocationSettings? = null,
    val untilText: String = "",
    val services: MapServices? = null,
    val adding: PlaceDraft? = null,
    val zones: List<org.famlogic.core.api.models.PrivacyZone> = emptyList(),
    val zone: ZoneDraft? = null,
    val zonePreview: String = "",
    /** Said after this phone sends its position, until the next send. */
    val sentLine: String = "",
    val found: List<org.famlogic.core.api.models.MapSearchResult> = emptyList(),
    val findNote: String = "",
    val busy: String = "",
    val error: String = "",
    val note: String = "",
)

class MapModel(
    private val backend: () -> MapBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(MapState())
    val state: StateFlow<MapState> = _state
    private var groupId: String? = null
    private var me: String = ""

    fun name(id: String) = _state.value.members.firstOrNull { it.membershipId == id }?.displayName ?: "Someone"
    val others: List<Member> get() = _state.value.members.filter { it.membershipId != me }

    fun open(groupId: String, membershipId: String) {
        me = membershipId
        if (this.groupId != groupId) _state.value = MapState()
        this.groupId = groupId
        reload()
    }

    fun clear() { groupId = null; _state.value = MapState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loading = false, loaded = true, error = e.message ?: fallback) }
    }

    fun reload() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(g)
                val places = b.places(g)
                val settings = b.settings(g)
                val people = b.people(g)
                val viewers = b.viewers(g)
                val services = b.services(g)
                val zones = b.zones(g)
                _state.update {
                    val keepDraft = it.draft != null
                    it.copy(
                        loading = false, loaded = true, members = members, places = places, people = people, viewers = viewers, settings = settings, services = services, zones = zones,
                        draft = if (keepDraft) it.draft else settings.copy(viewers = settings.viewers.toList()),
                        untilText = if (keepDraft) it.untilText else MapWords.untilText(settings.until), error = "",
                    )
                }
            } catch (e: ShellProblem) {
                fail(e, "Could not load the map.")
            }
        }
    }

    private fun act(key: String, said: String, fallback: String, call: suspend (MapBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                call(b, g)
                _state.update { it.copy(busy = "", note = said) }
                reloadAfterAction()
            } catch (e: ShellProblem) {
                fail(e, fallback)
            }
        }
    }

    private fun reloadAfterAction() { _state.update { it.copy(draft = null) }; reload() }

    // Sharing choices.
    fun draft(f: (LocationSettings) -> LocationSettings) = _state.update { s -> s.draft?.let { s.copy(draft = f(it), note = "") } ?: s }
    fun typeUntil(v: String) = _state.update { it.copy(untilText = v, error = "") }

    fun toggleViewer(id: String, on: Boolean) = draft { d -> d.copy(viewers = if (on) (d.viewers + id).distinct() else d.viewers - id) }

    fun saveSharing() {
        val d = _state.value.draft ?: return
        var toSave = d
        if (d.enabled && d.mode == LocationSettings.Mode.until) {
            val t = MapWords.instantOf(_state.value.untilText)
            if (t == null || !t.isAfter(OffsetDateTime.now())) {
                _state.update { it.copy(error = "Choose a time in the future, or share until you turn it off.") }
                return
            }
            toSave = d.copy(until = t.toInstant().toString())
        }
        act("save", if (d.enabled) "Sharing choices saved." else "Sharing is off.", "Could not save the sharing choices.") { b, g -> b.saveSettings(g, toSave) }
    }

    fun pause(minutes: Int) = act("pause", if (minutes > 0) "Sharing paused." else "Sharing resumed.", "Could not change sharing.") { b, g -> if (minutes > 0) b.pause(g, minutes) else b.resume(g) }

    // Saved places.
    fun startPlace() = _state.update { it.copy(adding = PlaceDraft(), found = emptyList(), findNote = "") }
    fun cancelPlace() = _state.update { it.copy(adding = null) }
    fun editPlace(d: PlaceDraft) = _state.update { it.copy(adding = d) }

    fun savePlace() {
        val d = _state.value.adding ?: return
        if (!d.ready()) return
        act("place", "Place saved.", "Could not save the place.") { b, g ->
            b.addPlace(g, PlaceRequest(d.name.trim(), PlaceRequest.Shape.circle, centre = PlacePoint(MapWords.parseCoord(d.lat, 90.0)!!, MapWords.parseCoord(d.lng, 180.0)!!), radiusM = d.radius.trim().toInt(), shared = d.shared))
            _state.update { it.copy(adding = null) }
        }
    }

    fun removePlace(p: Place) = act("rm${p.id}", "Place removed.", "Could not remove the place.") { b, g -> b.removePlace(g, p.id) }

    fun find() {
        val g = groupId ?: return
        val d = _state.value.adding ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.search(g, d.query.trim())
                _state.update { it.copy(found = r, findNote = if (r.isEmpty()) "Nothing found." else "") }
            } catch (e: ShellProblem) {
                _state.update { it.copy(findNote = e.message ?: "Could not search.") }
            }
        }
    }

    fun pick(r: org.famlogic.core.api.models.MapSearchResult) = _state.update { s -> s.adding?.let { d -> s.copy(adding = d.copy(name = d.name.ifBlank { r.name.substringBefore(',') }, lat = r.lat.toString(), lng = r.lng.toString()), found = emptyList()) } ?: s }

    // Private zones.
    fun startZone() = _state.update { it.copy(zone = ZoneDraft(), zonePreview = "") }
    fun cancelZone() = _state.update { it.copy(zone = null, zonePreview = "") }
    fun editZone(d: ZoneDraft) = _state.update { it.copy(zone = d, error = "") }

    fun saveZone() {
        val d = _state.value.zone ?: return
        if (!d.ready()) return
        var end: String? = null
        if (d.until.isNotBlank()) {
            val t = MapWords.instantOf(d.until)
            if (t == null || !t.isAfter(OffsetDateTime.now())) {
                _state.update { it.copy(error = "Choose an end time in the future, or leave it empty for always.") }
                return
            }
            end = t.toInstant().toString()
        }
        val mode = org.famlogic.core.api.models.PrivacyZoneInput.Mode.entries.first { it.value == d.mode }
        act("zone", "Private zone added.", "Could not add the private zone.") { b, g ->
            b.addZone(g, org.famlogic.core.api.models.PrivacyZoneInput(d.name.trim(), MapWords.parseCoord(d.lat, 90.0)!!, MapWords.parseCoord(d.lng, 180.0)!!, d.radius.trim().toInt(), mode, d.status.trim().takeIf { d.mode == "status" }, end))
            _state.update { it.copy(zone = null, zonePreview = "") }
        }
    }

    fun removeZone(z: org.famlogic.core.api.models.PrivacyZone) = act("rmz${z.id}", "Private zone removed.", "Could not remove the private zone.") { b, g -> b.removeZone(g, z.id) }

    fun previewZone() {
        val g = groupId ?: return
        val d = _state.value.zone ?: return
        val la = MapWords.parseCoord(d.lat, 90.0)
        val lo = MapWords.parseCoord(d.lng, 180.0)
        if (la == null || lo == null) { _state.update { it.copy(error = "Enter the point as a latitude and a longitude.") }; return }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val text = b.previewZones(g, la, lo)
                _state.update { it.copy(zonePreview = text, error = "") }
            } catch (e: ShellProblem) { fail(e, "That did not work.") }
        }
    }

    // This phone's position. Only sent while sharing is active; nothing here asks for permission.
    fun report(fix: PhoneFix?, now: java.time.LocalTime = java.time.LocalTime.now()) {
        val g = groupId ?: return
        if (fix == null) { _state.update { it.copy(sentLine = PositionWords.NO_FIX) }; return }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val kept = b.report(g, org.famlogic.core.api.models.LocationReading(fix.lat, fix.lng, fix.accuracyM, fix.batteryPercent, fix.charging))
                _state.update { it.copy(sentLine = if (kept) PositionWords.sent(now) else PositionWords.NOT_KEPT) }
                if (kept) reloadPeople()
            } catch (e: ShellProblem) { fail(e, "Could not send your position.") }
        }
    }

    private fun reloadPeople() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try { val people = b.people(g); _state.update { it.copy(people = people) } } catch (_: ShellProblem) {}
        }
    }

    /** "Use where I am now" in the place and zone forms. */
    fun useHere(fix: PhoneFix?) {
        if (fix == null) { _state.update { it.copy(error = PositionWords.NO_FIX) }; return }
        val lat = "%.5f".format(java.util.Locale.ROOT, fix.lat)
        val lng = "%.5f".format(java.util.Locale.ROOT, fix.lng)
        _state.update { s -> s.copy(error = "", adding = s.adding?.copy(lat = lat, lng = lng), zone = s.zone?.copy(lat = lat, lng = lng)) }
    }
}

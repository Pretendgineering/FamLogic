package org.famlogic.core.cameras

import java.time.LocalTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.CamerasApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.infrastructure.ServerException
import org.famlogic.core.api.models.AddCameraRequest
import org.famlogic.core.api.models.Camera
import org.famlogic.core.api.models.CameraAlertPrefs
import org.famlogic.core.api.models.CameraFrigate
import org.famlogic.core.api.models.MatchFrigateRequest
import org.famlogic.core.api.models.SetFrigateRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** Why a picture was not given, so the screen can say the right thing. */
enum class SnapshotRefusal { NotAllowed, TooSoon, Unreachable }

class SnapshotRefused(val why: SnapshotRefusal) : Exception()

/** What the Cameras screen needs from the server. The server decides who sees which camera; the address and login never come back. */
interface CamerasBackend {
    suspend fun list(groupId: String): List<Camera>
    suspend fun add(groupId: String, name: String, address: String, username: String, password: String)
    suspend fun remove(groupId: String, cameraId: String)
    /** Membership ids holding a viewing grant (Group Admin). */
    suspend fun viewers(groupId: String, cameraId: String): Set<String>
    suspend fun members(groupId: String): List<Member>
    suspend fun grant(groupId: String, cameraId: String, membershipId: String)
    suspend fun revoke(groupId: String, cameraId: String, membershipId: String)
    /** One picture read from the camera just now, as image bytes. Throws [SnapshotRefused]. Never written to disk past this call. */
    suspend fun snapshot(groupId: String, cameraId: String): ByteArray
    /** This person's own alert choices, or null when the server has no alerts (the section then does not appear). */
    suspend fun alerts(groupId: String): CameraAlertPrefs? = null
    suspend fun setAlerts(groupId: String, prefs: CameraAlertPrefs): CameraAlertPrefs = prefs
    /** How Frigate is connected (Group Admin), or null when the server has none. */
    suspend fun frigate(groupId: String): CameraFrigate? = null
    suspend fun connectFrigate(groupId: String, address: String, username: String, password: String): CameraFrigate = error("no server")
    /** The camera's name in Frigate; empty clears the match. */
    suspend fun matchFrigate(groupId: String, cameraId: String, name: String) {}
    suspend fun disconnectFrigate(groupId: String) {}
}

object NoCamerasBackend : CamerasBackend {
    override suspend fun list(groupId: String): List<Camera> = emptyList()
    override suspend fun add(groupId: String, name: String, address: String, username: String, password: String) = error("no server")
    override suspend fun remove(groupId: String, cameraId: String) = error("no server")
    override suspend fun viewers(groupId: String, cameraId: String): Set<String> = emptySet()
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun grant(groupId: String, cameraId: String, membershipId: String) = error("no server")
    override suspend fun revoke(groupId: String, cameraId: String, membershipId: String) = error("no server")
    override suspend fun snapshot(groupId: String, cameraId: String): ByteArray = error("no server")
}

class ApiCamerasBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : CamerasBackend {
    private val api = CamerasApi(baseUrl, client)
    private val groups = org.famlogic.core.api.apis.GroupsApi(baseUrl, client)

    override suspend fun list(groupId: String) = guarded { api.listCameras(groupId).cameras }
    override suspend fun add(groupId: String, name: String, address: String, username: String, password: String) {
        guarded { api.addCamera(groupId, AddCameraRequest(name = name.trim(), snapshotUrl = address.trim(), username = username.takeIf { it.isNotEmpty() }, password = password.takeIf { username.isNotEmpty() })) }
    }
    override suspend fun remove(groupId: String, cameraId: String) { guarded { api.deleteCamera(groupId, cameraId) } }
    override suspend fun viewers(groupId: String, cameraId: String) = guarded { api.listCameraViewers(groupId, cameraId).viewers.map { it.membershipId }.toSet() }
    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun grant(groupId: String, cameraId: String, membershipId: String) { guarded { api.grantCameraView(groupId, cameraId, membershipId) } }
    override suspend fun revoke(groupId: String, cameraId: String, membershipId: String) { guarded { api.revokeCameraView(groupId, cameraId, membershipId) } }

    // A server without alerts answers 404 for both reads: the section simply does not appear.
    override suspend fun alerts(groupId: String): CameraAlertPrefs? = try { guarded { api.getCameraAlerts(groupId) } } catch (e: ShellProblem) { if (e.signedOut) throw e else null }
    override suspend fun setAlerts(groupId: String, prefs: CameraAlertPrefs) = guarded { api.setCameraAlerts(groupId, prefs) }
    override suspend fun frigate(groupId: String): CameraFrigate? = try { guarded { api.getFrigate(groupId) } } catch (e: ShellProblem) { if (e.signedOut) throw e else null }
    override suspend fun connectFrigate(groupId: String, address: String, username: String, password: String) =
        guarded { api.setFrigate(groupId, SetFrigateRequest(address = address.trim(), username = username.takeIf { it.isNotEmpty() }, password = password.takeIf { username.isNotEmpty() })) }
    override suspend fun matchFrigate(groupId: String, cameraId: String, name: String) { guarded { api.matchFrigateCamera(groupId, cameraId, MatchFrigateRequest(name.trim())) } }
    override suspend fun disconnectFrigate(groupId: String) { guarded { api.removeFrigate(groupId) } }

    override suspend fun snapshot(groupId: String, cameraId: String): ByteArray {
        try {
            val f = api.getCameraSnapshot(groupId, cameraId)
            // The generated client writes to a temporary file; read it and delete it at once so nothing stays on the phone.
            return try { f.readBytes() } finally { f.delete() }
        } catch (e: java.io.IOException) {
            throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
        } catch (e: ClientException) {
            when (e.statusCode) {
                401 -> throw ShellProblem("You were signed out. Sign in again.", signedOut = true)
                404 -> throw SnapshotRefused(SnapshotRefusal.NotAllowed)
                429 -> throw SnapshotRefused(SnapshotRefusal.TooSoon)
                else -> throw ShellProblem(ApiProblem.message(e))
            }
        } catch (e: ServerException) {
            throw SnapshotRefused(SnapshotRefusal.Unreachable)
        }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** A picture on screen: image bytes and the clock time it was taken. Held in memory only. */
class CameraPicture(val bytes: ByteArray, val takenAt: String)

/** The Add a camera form. */
data class CameraForm(val name: String = "", val address: String = "", val username: String = "", val password: String = "") {
    val valid get() = name.isNotBlank() && address.isNotBlank()
}

/** Who may view one camera, being edited by a Group Admin. */
data class CameraViewing(val camera: Camera, val members: List<Member> = emptyList(), val granted: Set<String> = emptySet(), val loaded: Boolean = false)

data class CamerasState(
    val loaded: Boolean = false,
    val cameras: List<Camera> = emptyList(),
    val pictures: Map<String, CameraPicture> = emptyMap(),
    val notes: Map<String, String> = emptyMap(),
    val busy: String = "",
    val form: CameraForm = CameraForm(),
    val viewing: CameraViewing? = null,
    val removing: Camera? = null,
    val error: String = "",
    /** This person's alert choices; null when the server has none, so the section does not appear. */
    val alerts: CameraAlertPrefs? = null,
    val alertError: String = "",
    /** How Frigate is connected, for a Group Admin; null when not read or not offered. */
    val frigate: CameraFrigate? = null,
    val frigateError: String = "",
    /** What each camera is called in Frigate, as being typed. */
    val matches: Map<String, String> = emptyMap(),
    val frigateForm: FrigateForm = FrigateForm(),
    val disconnecting: Boolean = false,
)

data class FrigateForm(val address: String = "", val username: String = "", val password: String = "") {
    val valid get() = address.isNotBlank()
}

/** Words shared with the web screen (web/src/cameras/Cameras.svelte). */
object CameraWords {
    const val NOT_ALLOWED = "You can no longer see this camera."
    const val TOO_SOON = "Wait a moment, then ask again."
    const val UNREACHABLE = "Could not get a picture from this camera."
    const val NONE_ADMIN = "No cameras yet. Add one below."
    const val NONE = "No cameras are shared with you yet. A Group Admin can share one."
    fun taken(time: String) = "Snapshot taken at $time. This is not live video."
    const val ALERTS_ABOUT = "When a camera you can view sees something, you can be told. The notice names the camera and carries no picture. Only cameras your group admin has matched to Frigate send alerts."
    const val FRIGATE_ABOUT = "Give Frigate's address, such as http://192.168.1.5:5000. The server admin must have listed it first. Nothing is stored from Frigate; the server only asks it for new events. The password stays on the server."
    fun frigateConnected(host: String) = "Connected to $host. Match each camera to its name in Frigate; a camera with no match sends no alerts."
    const val FRIGATE_OFFLINE = "Frigate could not be reached. The server will keep trying."
    const val DISCONNECT_ABOUT = "Camera alerts stop and the matches are forgotten. The cameras and everyone's viewing grants stay."

    /** The kinds of object people most often want alerts for, in the order shown. Frigate may report others. */
    val ALERT_KINDS = listOf("person", "car", "dog", "cat", "package", "bicycle")
    fun kindLabel(kind: String): String = kind.replace('_', ' ').replaceFirstChar { it.uppercase() }
    /** Every kind to show as a tick: the usual ones, then any other the person already picked. */
    fun kindsToShow(picked: List<String>): List<String> = ALERT_KINDS + picked.filter { it !in ALERT_KINDS }
    fun toggleKind(picked: List<String>, kind: String, on: Boolean): List<String> = picked.filter { it != kind }.let { if (on) it + kind else it }
}

/**
 * Pictures from home cameras, on request. A picture is read when asked, shown with the time it was taken and dropped when hidden or
 * when the screen closes; it is never written to disk. Seeing a camera takes a viewing grant for this person and that camera.
 */
class CamerasModel(
    private val backend: () -> CamerasBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val now: () -> LocalTime = { LocalTime.now() },
) {
    private val _state = MutableStateFlow(CamerasState())
    val state: StateFlow<CamerasState> = _state
    private var groupId: String? = null
    private val clock = DateTimeFormatter.ofPattern("h:mm a")

    private var admin = false

    fun open(groupId: String, isGroupAdmin: Boolean = false) {
        if (this.groupId != groupId) _state.value = CamerasState()
        this.groupId = groupId
        admin = isGroupAdmin
        reload()
    }

    /** Leaving the screen drops every picture. */
    fun close() = _state.update { it.copy(pictures = emptyMap(), notes = emptyMap(), viewing = null, removing = null) }

    fun clear() { groupId = null; _state.value = CamerasState() }

    private fun reload() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.list(g)
                // A camera that is no longer yours leaves the screen at once, picture and all.
                _state.update { s -> s.copy(cameras = list, loaded = true, error = "", pictures = s.pictures.filterKeys { id -> list.any { it.id == id && it.canView } }) }
                loadAlerts(b, g, list)
            } catch (e: ShellProblem) {
                fail(e, "Could not load cameras.")
            }
        }
    }

    private suspend fun loadAlerts(b: CamerasBackend, g: String, list: List<Camera>) {
        try {
            val prefs = b.alerts(g)
            val fr = if (admin) b.frigate(g) else null
            val named = fr?.matches?.associate { it.cameraId to it.frigateName }.orEmpty()
            _state.update { it.copy(alerts = prefs, frigate = fr, matches = list.associate { c -> c.id to named[c.id].orEmpty() }) }
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
        }
    }

    /** Saves this person's alert choices; the screen shows what the server kept. */
    fun setAlerts(enabled: Boolean, labels: List<String>) {
        val g = groupId ?: return
        _state.update { it.copy(alertError = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val saved = b.setAlerts(g, CameraAlertPrefs(enabled = enabled, labels = labels))
                _state.update { it.copy(alerts = saved) }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(alertError = e.message ?: "Could not save your alert choices.") }
            }
        }
    }

    fun editFrigate(f: FrigateForm) = _state.update { it.copy(frigateForm = f) }
    fun editMatch(cameraId: String, name: String) = _state.update { it.copy(matches = it.matches + (cameraId to name.take(120))) }

    fun connectFrigate() {
        val g = groupId ?: return
        val f = _state.value.frigateForm
        if (!f.valid) return
        _state.update { it.copy(busy = "frigate", frigateError = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.connectFrigate(g, f.address, f.username, f.password)
                _state.update { it.copy(busy = "", frigateForm = FrigateForm()) }
                reload()
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(busy = "", frigateError = e.message ?: "Could not connect Frigate.") }
            }
        }
    }

    fun saveMatch(cameraId: String) {
        val g = groupId ?: return
        val name = _state.value.matches[cameraId].orEmpty()
        _state.update { it.copy(frigateError = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.matchFrigate(g, cameraId, name)
                reload()
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(frigateError = e.message ?: "Could not save this match.") }
            }
        }
    }

    fun askDisconnect() = _state.update { it.copy(disconnecting = true) }
    fun keepFrigate() = _state.update { it.copy(disconnecting = false) }

    fun confirmDisconnect() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.disconnectFrigate(g)
                _state.update { it.copy(disconnecting = false, matches = emptyMap()) }
                reload()
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(disconnecting = false, frigateError = e.message ?: "Could not disconnect Frigate.") }
            }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    fun show(camera: Camera) {
        val g = groupId ?: return
        _state.update { it.copy(busy = "show:${camera.id}", notes = it.notes - camera.id) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val bytes = b.snapshot(g, camera.id)
                val at = now().format(clock)
                _state.update { it.copy(busy = "", pictures = it.pictures + (camera.id to CameraPicture(bytes, at))) }
            } catch (e: SnapshotRefused) {
                val say = when (e.why) { SnapshotRefusal.NotAllowed -> CameraWords.NOT_ALLOWED; SnapshotRefusal.TooSoon -> CameraWords.TOO_SOON; SnapshotRefusal.Unreachable -> CameraWords.UNREACHABLE }
                _state.update { it.copy(busy = "", pictures = if (e.why == SnapshotRefusal.TooSoon) it.pictures else it.pictures - camera.id, notes = it.notes + (camera.id to say)) }
                if (e.why != SnapshotRefusal.TooSoon) reload()
            } catch (e: ShellProblem) {
                fail(e, CameraWords.UNREACHABLE)
            }
        }
    }

    fun hide(id: String) = _state.update { it.copy(pictures = it.pictures - id) }

    fun editForm(f: CameraForm) = _state.update { it.copy(form = f) }

    fun add() {
        val g = groupId ?: return
        val f = _state.value.form
        if (!f.valid) return
        _state.update { it.copy(busy = "add", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.add(g, f.name, f.address, f.username, f.password)
                _state.update { it.copy(busy = "", form = CameraForm()) }
                reload()
            } catch (e: ShellProblem) {
                fail(e, "Could not add this camera.")
            }
        }
    }

    fun openViewers(camera: Camera) {
        val g = groupId ?: return
        _state.update { it.copy(viewing = CameraViewing(camera), error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val members = b.members(g)
                val granted = b.viewers(g, camera.id)
                _state.update { s -> if (s.viewing?.camera?.id == camera.id) s.copy(viewing = CameraViewing(camera, members, granted, true)) else s }
            } catch (e: ShellProblem) {
                fail(e, "Could not load who can view.")
            }
        }
    }

    fun closeViewers() = _state.update { it.copy(viewing = null) }

    fun setViewer(membershipId: String, on: Boolean) {
        val g = groupId ?: return
        val v = _state.value.viewing ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                if (on) b.grant(g, v.camera.id, membershipId) else b.revoke(g, v.camera.id, membershipId)
                _state.update { s -> s.viewing?.let { cur -> s.copy(viewing = cur.copy(granted = if (on) cur.granted + membershipId else cur.granted - membershipId)) } ?: s }
                reload()
            } catch (e: ShellProblem) {
                fail(e, "Could not change who can view.")
            }
        }
    }

    fun askRemove(camera: Camera) = _state.update { it.copy(removing = camera) }
    fun keep() = _state.update { it.copy(removing = null) }

    fun confirmRemove() {
        val g = groupId ?: return
        val c = _state.value.removing ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.remove(g, c.id)
                _state.update { it.copy(removing = null, pictures = it.pictures - c.id) }
                reload()
            } catch (e: ShellProblem) {
                _state.update { it.copy(removing = null) }
                fail(e, "Could not remove this camera.")
            }
        }
    }
}

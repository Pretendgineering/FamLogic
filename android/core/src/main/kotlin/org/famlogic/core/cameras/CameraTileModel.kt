package org.famlogic.core.cameras

import java.time.LocalTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.session.ShellProblem

data class CameraTileState(
    val loaded: Boolean = false,
    /** Cameras this person may view, as (id, name). Only cameras they hold a viewing grant for. */
    val viewable: List<Pair<String, String>> = emptyList(),
    val pictures: Map<String, CameraPicture> = emptyMap(),
    val notes: Map<String, String> = emptyMap(),
    val busy: Set<String> = emptySet(),
)

/** The Camera tile on Home. Mirrors web/src/home/tiles/CameraTile.svelte: nothing loads until asked, a picture is held in memory only and dropped when the tile goes away. */
class CameraTileModel(
    private val backend: () -> CamerasBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val now: () -> LocalTime = { LocalTime.now() },
) {
    private val _state = MutableStateFlow(CameraTileState())
    val state: StateFlow<CameraTileState> = _state
    private var groupId: String? = null
    private val clock = DateTimeFormatter.ofPattern("h:mm a")
    private val loops = mutableMapOf<String, Job>()

    /** Reads which cameras this person may view. A camera that stops being theirs loses its picture at once. */
    fun open(groupId: String) {
        if (this.groupId != groupId) { stopAll(); _state.value = CameraTileState() }
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val list = b.list(groupId).filter { it.canView }.map { it.id to it.name }
                _state.update { s -> s.copy(loaded = true, viewable = list, pictures = s.pictures.filterKeys { id -> list.any { it.first == id } }) }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(loaded = true, viewable = emptyList(), pictures = emptyMap()) }
            }
        }
    }

    fun mayView(cameraId: String) = _state.value.viewable.any { it.first == cameraId }
    fun nameOf(cameraId: String) = _state.value.viewable.firstOrNull { it.first == cameraId }?.second.orEmpty()

    fun show(cameraId: String) {
        val g = groupId ?: return
        if (cameraId in _state.value.busy) return
        _state.update { it.copy(busy = it.busy + cameraId, notes = it.notes - cameraId) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val bytes = b.snapshot(g, cameraId)
                _state.update { it.copy(busy = it.busy - cameraId, pictures = it.pictures + (cameraId to CameraPicture(bytes, now().format(clock)))) }
            } catch (e: SnapshotRefused) {
                _state.update {
                    when (e.why) {
                        // No longer allowed: the picture goes and the tile says so.
                        SnapshotRefusal.NotAllowed -> it.copy(busy = it.busy - cameraId, pictures = it.pictures - cameraId, viewable = it.viewable.filter { v -> v.first != cameraId })
                        SnapshotRefusal.TooSoon -> it.copy(busy = it.busy - cameraId, notes = it.notes + (cameraId to CameraWords.TOO_SOON))
                        SnapshotRefusal.Unreachable -> it.copy(busy = it.busy - cameraId, pictures = it.pictures - cameraId, notes = it.notes + (cameraId to "The camera could not be reached."))
                    }
                }
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { it.copy(busy = it.busy - cameraId, notes = it.notes + (cameraId to (e.message ?: "The camera could not be reached."))) }
            }
        }
    }

    /**
     * Refresh on its own, only when the tile's settings chose an interval, never faster than every 30 seconds. The screen starts it while the
     * tile is showing and cancels it when the tile or the app goes out of view (see [stopRefresh]).
     */
    fun startRefresh(tileId: String, cameraId: String, everySeconds: Int) {
        stopRefresh(tileId)
        if (everySeconds <= 0 || cameraId.isEmpty()) return
        val seconds = maxOf(30, everySeconds)
        loops[tileId] = scope.launch {
            while (true) {
                if (mayView(cameraId)) show(cameraId)
                delay(seconds * 1000L)
            }
        }
    }

    fun stopRefresh(tileId: String) { loops.remove(tileId)?.cancel() }

    private fun stopAll() { loops.values.forEach { it.cancel() }; loops.clear() }

    /** Dropping the tile drops its picture. */
    fun drop(cameraId: String) = _state.update { it.copy(pictures = it.pictures - cameraId) }

    fun clear() { stopAll(); groupId = null; _state.value = CameraTileState() }
}

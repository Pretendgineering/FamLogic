package org.famlogic.core.map

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneOffset
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.LocationHistoryPoint
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.session.ShellProblem

/** The same words as web/src/map/words.ts and History.svelte. Coordinates are shown at the precision they were shared at. */
object HistoryWords {
    val keepChoices = listOf(7 to "7 days", 30 to "30 days", 90 to "90 days", 365 to "A year", 0 to "Until I delete it")
    const val ABOUT = "Your own detailed history, kept only if you turn history on in your sharing choices. Nobody can replay it unless you gave them the history grant."
    const val NONE = "No points on that day."
    const val NOT_SHARED = "No history is shared with you for that person on that day."

    fun line(p: LocationHistoryPoint): String {
        val t = Instant.parse(p.at).atZone(ZoneOffset.UTC).toLocalTime().toString().take(5)
        val (places, word) = when (p.precision) {
            LocationHistoryPoint.Precision.exact -> 5 to "exact"
            LocationHistoryPoint.Precision.approximate -> 3 to "approximate"
            else -> 1 to "town only"
        }
        return "$t UTC, ${"%.${places}f".format(Locale.ROOT, p.lat)}, ${"%.${places}f".format(Locale.ROOT, p.lng)} ($word)"
    }
}

data class HistoryState(
    val settings: LocationSettings? = null,
    val keep: Int = 30,
    val person: String = "",
    val day: String = LocalDate.now(ZoneOffset.UTC).toString(),
    val lines: List<String>? = null,
    val deleteFrom: String = "",
    val busy: String = "",
    val note: String = "",
    val error: String = "",
)

/** My location history: how long it is kept, replaying a day, and deleting it. Someone else's day opens only if they gave me the grant. */
class HistoryModel(
    private val backend: () -> MapBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val today: () -> LocalDate = { LocalDate.now(ZoneOffset.UTC) },
) {
    private val _state = MutableStateFlow(HistoryState())
    val state: StateFlow<HistoryState> = _state
    private var groupId: String? = null

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = HistoryState(person = membershipId, day = today().toString())
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val s = b.settings(groupId)
                _state.update { it.copy(settings = s, keep = s.historyDays ?: 30, person = it.person.ifEmpty { membershipId }) }
            } catch (e: ShellProblem) { fail(e, "That did not load.") }
        }
    }

    fun clear() { groupId = null; _state.value = HistoryState() }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", error = e.message ?: fallback) }
    }

    fun keep(days: Int) = _state.update { it.copy(keep = days) }
    fun person(id: String) = _state.update { it.copy(person = id, lines = null) }
    fun day(v: String) = _state.update { it.copy(day = v.trim(), lines = null) }
    fun deleteFrom(v: String) = _state.update { it.copy(deleteFrom = v.trim()) }

    private fun act(key: String, done: String, fallback: String, call: suspend (MapBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try { call(b, g); _state.update { it.copy(busy = "", note = done) } } catch (e: ShellProblem) { fail(e, fallback) }
        }
    }

    fun saveKeep() {
        val s = _state.value.settings ?: return
        val days = _state.value.keep
        act("keep", "Saved. Older points are removed each night.", "That did not work.") { b, g ->
            val saved = b.saveSettings(g, s.copy(historyDays = days))
            _state.update { it.copy(settings = saved) }
        }
    }

    fun replay() {
        val g = groupId ?: return
        val s = _state.value
        _state.update { it.copy(lines = null, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val points = b.history(g, s.person, s.day)
                _state.update { it.copy(lines = points.map(HistoryWords::line)) }
            } catch (e: ShellProblem) {
                if (e.notFound) _state.update { it.copy(error = HistoryWords.NOT_SHARED) } else fail(e, "That did not load.")
            }
        }
    }

    fun delete() {
        val from = _state.value.deleteFrom
        act("del", if (from.isNotEmpty()) "Deleted from that day on." else "All of my history is deleted.", "That did not work.") { b, g -> b.deleteHistory(g, from) }
    }
}

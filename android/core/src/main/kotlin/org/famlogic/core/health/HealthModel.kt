package org.famlogic.core.health

import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.HealthApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.AddHealthEntryRequest
import org.famlogic.core.api.models.EditHealthEntryRequest
import org.famlogic.core.api.models.HealthEntry
import org.famlogic.core.calendar.WallTime
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What Health needs from the server. Only the person who kept a record ever gets it back; no role changes that, and the server decides. */
interface HealthBackend {
    suspend fun entries(groupId: String): List<HealthEntry> = emptyList()
    suspend fun addEntry(groupId: String, f: EntryForm) { throw ShellProblem("This cannot be done yet.") }
    suspend fun editEntry(groupId: String, e: HealthEntry, f: EntryForm) { throw ShellProblem("This cannot be done yet.") }
    suspend fun deleteEntry(groupId: String, entryId: String) { throw ShellProblem("This cannot be done yet.") }
}

object NoHealthBackend : HealthBackend

/** The entry form as typed. Times are local wall-clock "yyyy-MM-dd HH:mm" until saved. */
data class EntryForm(
    val kind: HealthEntry.Kind = HealthEntry.Kind.measure,
    val metric: String = "weight",
    val custom: String = "",
    val value: String = "",
    val unit: String = "kg",
    val at: String = "",
    val began: String = "",
    val quality: Int? = null,
    val nap: Boolean = false,
    val note: String = "",
    val estimated: Boolean = false,
)

class ApiHealthBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient, private val zone: () -> ZoneId = { ZoneId.systemDefault() }) : HealthBackend {
    private val api = HealthApi(baseUrl, client)

    private fun iso(local: String): String? = WallTime.parse(local, false)?.atZone(zone())?.toInstant()?.toString()

    override suspend fun entries(groupId: String) = guarded { api.listHealthEntries(groupId, limit = 500).propertyEntries }
    override suspend fun addEntry(groupId: String, f: EntryForm) {
        val at = iso(f.at) ?: throw ShellProblem("Enter when it was, for example 2026-12-24 08:30.")
        val src = if (f.estimated) AddHealthEntryRequest.Source.estimated else AddHealthEntryRequest.Source.manual
        val req = when (f.kind) {
            HealthEntry.Kind.measure -> AddHealthEntryRequest(kind = AddHealthEntryRequest.Kind.measure, changeId = newChangeId(), metric = if (f.metric == "custom") f.custom.trim() else f.metric, value = f.value.trim(), unit = f.unit.trim(), at = at, source = src, note = f.note.trim())
            HealthEntry.Kind.water -> AddHealthEntryRequest(kind = AddHealthEntryRequest.Kind.water, changeId = newChangeId(), value = f.value.trim(), unit = f.unit.trim(), at = at, source = src, note = f.note.trim())
            else -> AddHealthEntryRequest(kind = AddHealthEntryRequest.Kind.sleep, changeId = newChangeId(), at = at, startedAt = iso(f.began) ?: throw ShellProblem("Enter when the sleep began."), quality = f.quality, nap = f.nap, source = src, note = f.note.trim())
        }
        guarded { api.addHealthEntry(groupId, req) }
    }
    override suspend fun editEntry(groupId: String, e: HealthEntry, f: EntryForm) {
        val at = iso(f.at) ?: throw ShellProblem("Enter when it was, for example 2026-12-24 08:30.")
        val src = if (f.estimated) EditHealthEntryRequest.Source.estimated else EditHealthEntryRequest.Source.manual
        val req = when (f.kind) {
            HealthEntry.Kind.measure -> EditHealthEntryRequest(baseRevision = e.revision, changeId = newChangeId(), metric = if (f.metric == "custom") f.custom.trim() else f.metric, value = f.value.trim(), unit = f.unit.trim(), at = at, source = src, note = f.note.trim())
            HealthEntry.Kind.water -> EditHealthEntryRequest(baseRevision = e.revision, changeId = newChangeId(), value = f.value.trim(), unit = f.unit.trim(), at = at, source = src, note = f.note.trim())
            else -> EditHealthEntryRequest(baseRevision = e.revision, changeId = newChangeId(), at = at, startedAt = iso(f.began) ?: throw ShellProblem("Enter when the sleep began."), quality = f.quality, nap = f.nap, source = src, note = f.note.trim())
        }
        guarded { api.editHealthEntry(groupId, e.id, req) }
    }
    override suspend fun deleteEntry(groupId: String, entryId: String) { guarded { api.deleteHealthEntry(groupId, entryId) } }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

enum class EntryFilter(val label: String) { All("Everything"), Measures("Measurements"), Water("Water"), Sleep("Sleep") }

data class HealthState(
    val loaded: Boolean = false,
    val entries: List<HealthEntry> = emptyList(),
    val filter: EntryFilter = EntryFilter.All,
    val editing: HealthEntry? = null,
    /** Null when the form is closed. */
    val form: EntryForm? = null,
    val busy: String = "",
    val error: String = "",
) {
    val shown: List<HealthEntry> get() = when (filter) {
        EntryFilter.All -> entries
        EntryFilter.Measures -> entries.filter { it.kind == HealthEntry.Kind.measure }
        EntryFilter.Water -> entries.filter { it.kind == HealthEntry.Kind.water }
        EntryFilter.Sleep -> entries.filter { it.kind == HealthEntry.Kind.sleep }
    }
}

/** Health: a person's own measurements, water and sleep. Behaviour only; the screen shows [state] and calls these. */
class HealthModel(
    private val backend: () -> HealthBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val clock: () -> Instant = Instant::now,
    private val zone: ZoneId = ZoneId.systemDefault(),
) {
    private val _state = MutableStateFlow(HealthState())
    val state: StateFlow<HealthState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = HealthState()
        this.groupId = groupId
        reload()
    }
    fun clear() { groupId = null; _state.value = HealthState() }
    fun reload() { scope.launch { load() } }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val g = groupId ?: return
        val b = backend() ?: return
        try {
            val list = b.entries(g)
            _state.update { it.copy(loaded = true, entries = list, error = "") }
        } catch (e: ShellProblem) {
            fail(e, "Could not load your entries.")
        }
    }

    fun filter(f: EntryFilter) = _state.update { it.copy(filter = f) }

    private fun nowLocal() = WallTime.format(clock().atZone(zone).toLocalDateTime(), false)

    fun startAdd() = _state.update { it.copy(editing = null, form = EntryForm(at = nowLocal()), error = "") }

    fun startEdit(e: HealthEntry) {
        fun local(iso: String?) = iso?.let { runCatching { WallTime.format(Instant.parse(it).atZone(zone).toLocalDateTime(), false) }.getOrNull() }.orEmpty()
        val known = HealthWords.metrics.any { it.id == e.metric }
        val form = EntryForm(
            kind = e.kind, metric = if (known || e.metric == null) (e.metric ?: "weight") else "custom", custom = if (!known && e.metric != null) e.metric!! else "",
            value = e.value, unit = e.unit, at = local(e.at), began = local(e.startedAt), quality = e.quality, nap = e.nap == true, note = e.note.orEmpty(),
            estimated = e.source == HealthEntry.Source.estimated,
        )
        _state.update { it.copy(editing = e, form = form, error = "") }
    }
    fun close() = _state.update { it.copy(form = null, editing = null, error = "") }
    fun edit(f: EntryForm) = _state.update { it.copy(form = f) }

    /** Picking what the entry is also picks a unit that fits, unless an entry is being changed. */
    fun pickKind(k: HealthEntry.Kind) = _state.update { s ->
        val f = s.form ?: return@update s
        if (s.editing != null) return@update s.copy(form = f.copy(kind = k))
        val unit = when (k) {
            HealthEntry.Kind.water -> HealthWords.waterUnits.first()
            HealthEntry.Kind.measure -> HealthWords.metrics.firstOrNull { it.id == f.metric }?.units?.first().orEmpty()
            else -> ""
        }
        s.copy(form = f.copy(kind = k, unit = unit))
    }
    fun pickMetric(id: String) = _state.update { s ->
        val f = s.form ?: return@update s
        val unit = if (s.editing == null) HealthWords.metrics.firstOrNull { it.id == id }?.units?.first() ?: f.unit else f.unit
        s.copy(form = f.copy(metric = id, unit = unit))
    }

    fun save() {
        val g = groupId ?: return
        val s = _state.value
        val f = s.form ?: return
        if (f.kind != HealthEntry.Kind.sleep && f.value.isBlank()) return
        _state.update { it.copy(busy = "save", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val e = s.editing
                if (e != null) b.editEntry(g, e, f) else b.addEntry(g, f)
                _state.update { it.copy(busy = "", form = null, editing = null) }
                load()
            } catch (x: ShellProblem) {
                fail(x, "Could not save that entry.")
            }
        }
    }

    fun delete(e: HealthEntry) {
        val g = groupId ?: return
        _state.update { it.copy(busy = "d${e.id}", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.deleteEntry(g, e.id)
                _state.update { it.copy(busy = "") }
                load()
            } catch (x: ShellProblem) {
                fail(x, "Could not delete that entry.")
            }
        }
    }
}

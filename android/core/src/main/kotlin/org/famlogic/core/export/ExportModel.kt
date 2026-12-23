package org.famlogic.core.export

import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.famlogic.core.api.apis.ExportApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.ExportPreview
import org.famlogic.core.api.models.ExportRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** What Export My Data needs from the server. The server decides what the person may read; nothing here filters. */
interface ExportBackend {
    suspend fun preview(groupId: String, modules: List<String>, from: String, to: String): ExportPreview
    /** Makes the zip in a temporary file, ready to be saved where the person chooses. */
    suspend fun make(groupId: String, modules: List<String>, from: String, to: String): MadeExport
}

/** The zip, and how many files the server had to leave out (a damaged or missing one is listed in the README instead of stopping the export). */
data class MadeExport(val file: File, val notIncluded: Int = 0)

object NoExportBackend : ExportBackend {
    override suspend fun preview(groupId: String, modules: List<String>, from: String, to: String): ExportPreview = error("no server")
    override suspend fun make(groupId: String, modules: List<String>, from: String, to: String): MadeExport = error("no server")
}

class ApiExportBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : ExportBackend {
    private val api = ExportApi(baseUrl, client)
    private fun request(modules: List<String>, from: String, to: String) = ExportRequest(
        modules.mapNotNull { id -> ExportRequest.Modules.entries.firstOrNull { it.value == id } },
        from.takeIf { it.isNotBlank() }, to.takeIf { it.isNotBlank() },
    )
    override suspend fun preview(groupId: String, modules: List<String>, from: String, to: String) = guarded { api.previewExport(groupId, request(modules, from, to)) }
    /** The generated client drops the response headers, and the count of left-out files is one, so this call goes through the same HTTP client directly. */
    override suspend fun make(groupId: String, modules: List<String>, from: String, to: String): MadeExport = try {
        val body = org.famlogic.core.api.infrastructure.Serializer.moshi.adapter(ExportRequest::class.java).toJson(request(modules, from, to))
            .toRequestBody("application/json".toMediaType())
        val req = okhttp3.Request.Builder().url(baseUrl.trimEnd('/') + "/v1/groups/$groupId/exports").post(body).apply { ApiClient.accessToken?.let { header("Authorization", "Bearer $it") } }.build()
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            client.newCall(req).execute().use { r ->
                if (!r.isSuccessful) {
                    val said = runCatching { org.json.JSONObject(r.body?.string().orEmpty()).optString("error") }.getOrDefault("")
                    throw if (r.code == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(said.ifEmpty { "Could not make the export." }, conflict = r.code == 409)
                }
                val file = File.createTempFile("famlogic-export", ".zip")
                r.body!!.byteStream().use { input -> file.outputStream().use { input.copyTo(it) } }
                MadeExport(file, r.header("X-Export-Not-Included")?.toIntOrNull() ?: 0)
            }
        }
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: java.io.IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The same choices, words and order as web/src/exports/ExportData.svelte. */
object ExportWords {
    val choices = listOf(
        Triple("tasks", "Tasks, checklists, chores and routines", "CSV and JSON"),
        Triple("calendars", "Calendars and events", "iCalendar (.ics), opens in any calendar app"),
        Triple("contacts", "Contacts", "vCard (.vcf), opens in any address book"),
        Triple("albums", "Photo albums", "The original pictures, in a folder for each album"),
        Triple("meetings", "Family meetings", "Topics, notes, jobs and minutes, as Markdown text"),
    )
    const val INTRO = "One download of your own records and the shared records you can read now, in open formats any program can read, with a page that opens offline. " +
        "Other people's private records, passwords, keys and secrets are never in it. It is not a backup of the server."
    /** As the web says it: "1 file could not be put in the export, and everything else was. ..." */
    fun leftOut(n: Int) = "${if (n == 1) "1 file" else "$n files"} could not be put in the export, and everything else was. The README in the export lists what is missing."
    const val FILE_NAME = "famlogic-export.zip"

    fun size(bytes: Long): String = when {
        bytes < 1024 -> "$bytes B"
        bytes < 1024 * 1024 -> "%.1f KB".format(bytes / 1024.0)
        else -> "%.1f MB".format(bytes / 1024.0 / 1024.0)
    }

    /** One line of the preview: "Contacts: 12, 3.4 KB. note". */
    fun line(l: org.famlogic.core.api.models.ExportPreviewIncludedInner) =
        "${l.label}: ${l.count}${l.bytes?.takeIf { it > 0 }?.let { ", ${size(it)}" } ?: ""}${l.note?.takeIf { it.isNotEmpty() }?.let { ". $it" } ?: ""}"
}

data class ExportState(
    val picked: Set<String> = ExportWords.choices.map { it.first }.toSet(),
    val from: String = "",
    val to: String = "",
    val preview: ExportPreview? = null,
    /** "" , "preview" or "make". */
    val busy: String = "",
    val error: String = "",
    /** The zip waiting to be saved; the screen offers it to the file chooser. */
    val ready: File? = null,
    /** Files the server left out of the zip that was just made. */
    val notIncluded: Int = 0,
    val saved: Boolean = false,
)

class ExportModel(
    private val backend: () -> ExportBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ExportState())
    val state: StateFlow<ExportState> = _state
    private var groupId: String? = null

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = ExportState()
        this.groupId = groupId
    }

    fun clear() { groupId = null; _state.value = ExportState() }

    // Any change to what is chosen makes an earlier look or save out of date.
    private fun changed(f: (ExportState) -> ExportState) = _state.update { f(it).copy(preview = null, saved = false, ready = null, notIncluded = 0, error = "") }

    fun toggle(id: String) = changed { it.copy(picked = if (id in it.picked) it.picked - id else it.picked + id) }
    fun typeFrom(v: String) = changed { it.copy(from = v) }
    fun typeTo(v: String) = changed { it.copy(to = v) }

    fun canAsk(s: ExportState = _state.value) = s.picked.isNotEmpty() && s.busy.isEmpty()

    private fun modules(s: ExportState) = ExportWords.choices.map { it.first }.filter { it in s.picked }

    fun look() {
        val g = groupId ?: return
        val s = _state.value
        if (!canAsk(s)) return
        _state.update { it.copy(busy = "preview", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val p = b.preview(g, modules(s), s.from, s.to)
                _state.update { it.copy(preview = p, saved = false, busy = "") }
            } catch (e: ShellProblem) {
                fail(e)
            }
        }
    }

    /** Makes the zip; the screen then offers [ExportState.ready] to the file chooser. */
    fun make() {
        val g = groupId ?: return
        val s = _state.value
        if (!canAsk(s)) return
        _state.update { it.copy(busy = "make", error = "", saved = false) }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val made = b.make(g, modules(s), s.from, s.to)
                _state.update { it.copy(ready = made.file, notIncluded = made.notIncluded, busy = "") }
            } catch (e: ShellProblem) {
                fail(e)
            }
        }
    }

    /** The person saved the zip, or [ok] is false when it could not be written there. */
    fun finished(ok: Boolean) {
        val f = _state.value.ready
        _state.update { it.copy(ready = null, saved = ok, error = if (ok) "" else "Could not save the export there. Choose another place.") }
        runCatching { f?.delete() }
    }

    /** The person closed the file chooser without saving. */
    fun dismissed() = finished(true).also { _state.update { it.copy(saved = false, error = "") } }

    private fun fail(e: ShellProblem) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", error = e.message ?: "Could not make the export.") }
    }
}

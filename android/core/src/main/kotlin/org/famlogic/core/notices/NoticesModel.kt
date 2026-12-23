package org.famlogic.core.notices

import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.SettingsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.MySetting
import org.famlogic.core.api.models.SetMySettingRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** A person's own settings in one group. Always the signed-in person's own membership. */
interface SettingsBackend {
    suspend fun list(groupId: String): List<MySetting>
    suspend fun set(groupId: String, key: String, value: Any): MySetting = error("no server")
    suspend fun reset(groupId: String, key: String): MySetting = error("no server")
    /** The person's own homes that have a known time zone. */
    suspend fun homes(groupId: String): List<HomeZone> = emptyList()
}

data class HomeZone(val name: String, val zone: String)

object NoSettingsBackend : SettingsBackend {
    override suspend fun list(groupId: String): List<MySetting> = emptyList()
}

class ApiSettingsBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : SettingsBackend {
    private val api = SettingsApi(baseUrl, client)
    private val map = org.famlogic.core.api.apis.MapApi(baseUrl, client)
    override suspend fun list(groupId: String) = guarded { api.listMySettings(groupId).settings }
    override suspend fun set(groupId: String, key: String, value: Any) = guarded { api.setMySetting(groupId, key, SetMySettingRequest(value)) }
    override suspend fun reset(groupId: String, key: String) = guarded { api.resetMySetting(groupId, key) }
    override suspend fun homes(groupId: String) = try {
        guarded { map.listPlaces(groupId).places.filter { it.home == true && !it.timeZone.isNullOrEmpty() }.map { HomeZone(it.name, it.timeZone!!) } }
    } catch (e: ShellProblem) { if (e.signedOut || e.offline) throw e else emptyList() }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

/** The same words as web/src/notifications/Notifications.svelte. */
object NoticeWords {
    val modes = listOf(
        Triple("all", "All activity", "Everything this group sends."),
        Triple("important", "Important only", "Messages to you, mentions, jobs for you and alerts marked important. The rest only add to the count."),
        Triple("silent", "Silent", "The count goes up, with no sound or alert."),
        Triple("muted", "Muted", "No alerts and no count until you open the group."),
    )
    val previews = listOf(
        Triple("full", "Everything", "The sender and what it says."),
        Triple("sender", "Who it is from", "The sender only."),
        Triple("hidden", "Nothing", "Only that something happened in this group."),
    )
    /** Label to length in milliseconds. */
    val mutes = listOf("1 hour" to 3_600_000L, "8 hours" to 8 * 3_600_000L, "1 day" to 86_400_000L, "1 week" to 7 * 86_400_000L)
    const val WHICH_ZONE = "You have homes in different time zones. Which should quiet hours use?"
    const val URGENT = "Urgent notices, such as an SOS, always come through, even when a group is muted, silent or in quiet hours."
    fun own(group: String) = "These choices are for $group only and are yours alone. Each group has its own; switch groups to change another."
    fun lock(group: String) = "A Group Admin set this for everyone in $group."
    const val LOCK_REMINDER = "A Group Admin set this for the group."

    private val clock = Regex("([01]\\d|2[0-3]):[0-5]\\d")
    fun clockOk(t: String) = clock.matches(t.trim())

    /** When a mute ends, if it still runs. */
    fun muteEnd(until: Any?, now: Instant = Instant.now(), zone: ZoneId = ZoneId.systemDefault()): String? {
        val t = (until as? String)?.takeIf { it.isNotEmpty() }?.let { runCatching { Instant.parse(it) }.getOrNull() } ?: return null
        if (!t.isAfter(now)) return null
        return DateTimeFormatter.ofPattern("EEE h:mm a", Locale.getDefault()).format(t.atZone(zone))
    }
}

data class NoticesState(
    val loading: Boolean = true,
    val settings: Map<String, MySetting> = emptyMap(),
    val busy: Boolean = false,
    val error: String = "",
    val quietStart: String = "",
    val quietEnd: String = "",
    val zone: String = "",
    /** Set when the person has homes in different time zones and must say which quiet hours should use. */
    val homeChoices: List<HomeZone>? = null,
)

class NoticesModel(
    private val backend: () -> SettingsBackend?,
    private val scope: CoroutineScope,
    private val deviceZone: () -> String = { ZoneId.systemDefault().id },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(NoticesState())
    val state: StateFlow<NoticesState> = _state
    private var groupId: String? = null

    fun device() = deviceZone()
    fun value(key: String): Any? = _state.value.settings[key]?.value
    fun text(key: String) = value(key) as? String ?: ""
    fun on(key: String) = value(key) == true
    fun locked(key: String) = _state.value.settings[key]?.locked == true

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = NoticesState()
        this.groupId = groupId
        reload()
    }

    fun clear() { groupId = null; _state.value = NoticesState() }

    fun reload() {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val all = b.list(g).associateBy { it.key }
                _state.update { it.copy(loading = false, settings = all, error = "", quietStart = text(all, "notice.quiet.start"), quietEnd = text(all, "notice.quiet.end"), zone = text(all, "notice.timezone")) }
            } catch (e: ShellProblem) { fail(e, "Could not load your notification settings.") }
        }
    }

    private fun text(all: Map<String, MySetting>, k: String) = all[k]?.value as? String ?: ""

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loading = false, busy = false, error = e.message ?: fallback) }
    }

    private suspend fun apply(call: suspend (SettingsBackend, String) -> MySetting, fallback: String): Boolean {
        val g = groupId ?: return false
        val b = backend() ?: return false
        return try {
            val next = call(b, g)
            _state.update { it.copy(settings = it.settings + (next.key to next), error = "") }
            true
        } catch (e: ShellProblem) {
            if (e.signedOut) onSignedOut()
            _state.update { it.copy(error = e.message ?: fallback) }
            reload()
            false
        }
    }

    private fun run(block: suspend () -> Unit) {
        _state.update { it.copy(busy = true) }
        scope.launch { try { block() } finally { _state.update { it.copy(busy = false) } } }
    }

    fun put(key: String, value: Any) = run { apply({ b, g -> b.set(g, key, value) }, "Could not save this setting.") }
    fun reset(key: String) = run { apply({ b, g -> b.reset(g, key) }, "Could not save this setting.") }

    fun muteFor(ms: Long, now: Instant = Instant.now()) = put("notice.mute_until", now.plusMillis(ms).toString())

    /** Quiet hours run on a clock, so the first time they are switched on the zone is set to this device's. */
    fun quiet(on: Boolean) = run {
        val zone = _state.value.settings["notice.timezone"]
        if (on && zone?.source == MySetting.Source.default) {
            val g = groupId ?: return@run
            val homes = try { backend()?.homes(g) ?: emptyList() } catch (e: ShellProblem) { if (e.signedOut) onSignedOut(); emptyList() }
            val zones = homes.map { it.zone }.distinct()
            if (zones.size > 1) { _state.update { it.copy(homeChoices = homes) }; return@run }
            val pick = zones.firstOrNull() ?: device()
            if (pick.isNotEmpty()) apply({ b, gid -> b.set(gid, "notice.timezone", pick) }, "Could not save this setting.")
        }
        apply({ b, g -> b.set(g, "notice.quiet.enabled", on) }, "Could not save this setting.")
    }

    /** The answer to "which time zone should quiet hours use?". */
    fun chooseZone(zone: String) = run {
        _state.update { it.copy(homeChoices = null) }
        if (zone.isNotEmpty()) apply({ b, g -> b.set(g, "notice.timezone", zone) }, "Could not save this setting.")
        apply({ b, g -> b.set(g, "notice.quiet.enabled", true) }, "Could not save this setting.")
    }

    fun editQuiet(start: String, end: String) = _state.update { it.copy(quietStart = start.take(5), quietEnd = end.take(5)) }
    fun editZone(zone: String) = _state.update { it.copy(zone = zone.take(60)) }

    fun quietReady(): Boolean { val s = _state.value; return NoticeWords.clockOk(s.quietStart) && NoticeWords.clockOk(s.quietEnd) }

    fun saveQuietTimes() {
        val s = _state.value
        if (!quietReady()) { _state.update { it.copy(error = "Enter the times as hours and minutes, such as 21:30.") }; return }
        run {
            if (s.quietStart.trim() != text("notice.quiet.start")) apply({ b, g -> b.set(g, "notice.quiet.start", s.quietStart.trim()) }, "Could not save this setting.")
            if (s.quietEnd.trim() != text("notice.quiet.end")) apply({ b, g -> b.set(g, "notice.quiet.end", s.quietEnd.trim()) }, "Could not save this setting.")
        }
    }

    fun saveZone() { val z = _state.value.zone.trim(); if (z.isNotEmpty()) put("notice.timezone", z) }
    fun useDeviceZone() { put("notice.timezone", device()); _state.update { it.copy(zone = device()) } }
}

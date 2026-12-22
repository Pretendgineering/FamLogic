package org.famlogic.core.calendar

import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.AppPassword
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarFeed
import org.famlogic.core.api.models.CalendarSource
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

enum class ConnectPage(val label: String) { Apps("Calendar apps"), Feeds("Feeds"), Follow("Follow a calendar") }

data class ConnectState(
    val page: ConnectPage = ConnectPage.Apps,
    val apps: List<AppPassword> = emptyList(),
    val feeds: List<CalendarFeed> = emptyList(),
    val calendars: List<Calendar> = emptyList(),
    val freshApp: NewAppPassword? = null,
    val freshFeed: NewFeed? = null,
    val name: String = "",
    val which: String = "",
    val url: String = "",
    val zone: String = "",
    val busy: Boolean = false,
    val loading: Boolean = true,
    val error: String = "",
    val done: String = "",
)

/** Connect other calendars: apps that read and change my calendars, private feed links, and outside calendars followed by link. */
class ConnectModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    calendars: List<Calendar>,
    private val onChanged: () -> Unit,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ConnectState(calendars = calendars))
    val state: StateFlow<ConnectState> = _state
    // One change id per attempt, so a retry after a dropped connection never follows twice.
    private var changeId = newChangeId()

    init { scope.launch { load() } }

    private suspend fun load() {
        val b = backend() ?: return
        try {
            val apps = b.appPasswords()
            val feeds = b.feeds(groupId)
            _state.update { it.copy(apps = apps, feeds = feeds, loading = false) }
        } catch (e: ShellProblem) {
            fail(e, "Could not load this.")
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loading = false, busy = false, error = e.message ?: fallback) }
    }

    fun page(p: ConnectPage) = _state.update { it.copy(page = p, error = "", done = "", name = "", url = "", zone = "", which = "") }
    fun name(t: String) = _state.update { it.copy(name = t.take(80)) }
    fun which(id: String) = _state.update { it.copy(which = id) }
    fun url(t: String) = _state.update { it.copy(url = t.take(500)) }
    fun zone(t: String) = _state.update { it.copy(zone = t.take(60)) }
    fun dismissFresh() = _state.update { it.copy(freshApp = null, freshFeed = null) }

    private fun act(block: suspend (CalendarBackend) -> Unit) {
        _state.update { it.copy(busy = true, error = "", done = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b)
                _state.update { it.copy(busy = false) }
            } catch (e: ShellProblem) {
                fail(e, "Could not do that.")
            }
        }
    }

    fun makeApp() {
        val n = _state.value.name.trim()
        if (n.isEmpty()) return
        act { b ->
            val fresh = b.makeAppPassword(n)
            _state.update { it.copy(freshApp = fresh, name = "") }
            load()
        }
    }

    fun stopApp(a: AppPassword) = act { b -> b.stopAppPassword(a.id); load() }

    fun makeFeed() {
        val s = _state.value
        val n = s.name.trim()
        if (n.isEmpty()) return
        act { b ->
            val fresh = b.makeFeed(groupId, n, s.which.ifEmpty { null })
            _state.update { it.copy(freshFeed = fresh, name = "", which = "") }
            load()
        }
    }

    fun stopFeed(f: CalendarFeed) = act { b -> b.stopFeed(groupId, f.id); load() }

    fun follow() {
        val s = _state.value
        if (s.name.isBlank() || s.url.isBlank()) return
        act { b ->
            val c = b.follow(groupId, s.name.trim(), s.url.trim(), s.zone.trim(), changeId)
            changeId = newChangeId()
            _state.update { it.copy(name = "", url = "", zone = "", done = "Now following ${c.name}.") }
            onChanged()
        }
    }

    companion object {
        fun when_(t: OffsetDateTime?): String = t?.let { org.famlogic.core.tasks.TaskTime.show(it.toString()) } ?: "never used"
    }
}

/** How an outside calendar is doing: where it comes from, when it was last checked, and a way to check now or stop following. */
data class SourceState(val calendar: Calendar, val info: CalendarSource? = null, val busy: Boolean = false, val error: String = "")

class SourceModel(
    private val backend: () -> CalendarBackend?,
    private val scope: CoroutineScope,
    private val groupId: String,
    calendar: Calendar,
    private val onChanged: () -> Unit,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(SourceState(calendar))
    val state: StateFlow<SourceState> = _state
    val canManage = calendar.can.contains("change_sharing")

    init {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                _state.update { it.copy(info = b.source(groupId, calendar.id)) }
            } catch (e: ShellProblem) {
                fail(e, "Could not load the details.")
            }
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, error = e.message ?: fallback) }
    }

    fun checkNow() {
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val info = b.refreshSource(groupId, _state.value.calendar.id)
                _state.update { it.copy(info = info, busy = false) }
                onChanged()
            } catch (e: ShellProblem) {
                fail(e, "Could not check it.")
            }
        }
    }

    fun stop(onDone: () -> Unit) {
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.stopFollowing(groupId, _state.value.calendar.id)
                onChanged()
                onDone()
            } catch (e: ShellProblem) {
                fail(e, "Could not stop following it.")
            }
        }
    }
}

package org.famlogic.core.session

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Me
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.calendar.CalView
import org.famlogic.core.calendar.CalendarModel
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs

/** What the app is showing. */
sealed interface Screen {
    data object Loading : Screen
    /** No server yet: ask for its address. */
    data object NeedsServer : Screen
    data class Unreachable(val message: String) : Screen
    data object SetupOff : Screen
    data object Setup : Screen
    data object SignIn : Screen
    data class Main(val me: Me) : Screen
}

/** The three places the bottom bar leads to. Calendar joins them when its screens are built. */
enum class Section(val label: String) { Home("Home"), Calendar("Calendar"), Tasks("Tasks"), Groups("Groups") }

data class ShellState(
    val section: Section = Section.Home,
    val screen: Screen = Screen.Loading,
    val prefs: UiPrefs = UiPrefs(),
    val serverUrl: String? = null,
    /** Words to show beside the form that was just submitted. */
    val error: String = "",
    val busy: Boolean = false,
    val groups: List<GroupMembership> = emptyList(),
    val unread: Map<String, Int> = emptyMap(),
    val activeGroupId: String? = null,
    val groupsLoading: Boolean = false,
    val creatingGroup: Boolean = false,
) {
    val active: GroupMembership? get() = groups.firstOrNull { it.groupId == activeGroupId }
}

/**
 * The app's behaviour, with no drawing in it: screens show [state] and call these functions.
 * The rules (which group to open, why a group cannot be used) are the same as the web client's.
 */
class ShellModel(
    private val settings: DeviceSettings,
    private val backendFor: (String) -> ShellBackend,
    private val scope: CoroutineScope,
    homeSaveDelayMs: Long = 500,
) {
    private val _state = MutableStateFlow(ShellState(prefs = settings.load(), serverUrl = settings.serverUrl))
    val state: StateFlow<ShellState> = _state

    private var backend: ShellBackend? = settings.serverUrl?.let(backendFor)

    /** Home of the group in view, with arranging and saving. */
    val home = HomeEditor({ backend }, scope, homeSaveDelayMs, onSignedOut = { signedOutElsewhere() })
    val homeState: StateFlow<HomeState> get() = home.state

    /** Tasks of the group in view. */
    val tasks = TasksModel({ backend?.tasks }, scope, onSignedOut = { signedOutElsewhere() })
    val calendar = CalendarModel(
        { backend?.calendar }, scope,
        initialView = CalView.of(settings.calendarView),
        onViewChosen = { settings.calendarView = it.id },
        onSignedOut = { signedOutElsewhere() },
    )

    fun go(section: Section) = _state.update { it.copy(section = section, error = "") }

    fun start() {
        val b = backend
        if (b == null) {
            _state.update { it.copy(screen = Screen.NeedsServer, error = "") }
            return
        }
        _state.update { it.copy(screen = Screen.Loading, error = "") }
        scope.launch { arrive(b.start()) }
    }

    /** Remember the server and check what it wants first. */
    fun connect(address: String) {
        val url = normalise(address)
        if (url == null) {
            _state.update { it.copy(error = "Enter the server address, for example https://family.example.com") }
            return
        }
        settings.serverUrl = url
        backend = backendFor(url)
        _state.update { it.copy(serverUrl = url, error = "") }
        start()
    }

    /** Forget this server (and the sign-in that goes with it) so another can be chosen. */
    fun changeServer() {
        val b = backend
        scope.launch {
            runCatching { b?.signOut() }
            settings.serverUrl = null
            settings.activeGroupId = null
            backend = null
            home.reset()
            tasks.clear(); calendar.clear()
            _state.update { ShellState(prefs = it.prefs, screen = Screen.NeedsServer) }
        }
    }

    fun setup(setupPassword: String, username: String, password: String, groupName: String) =
        submit { signedIn(it.setup(setupPassword, username, password, groupName)) }

    fun signIn(username: String, password: String) = submit { signedIn(it.signIn(username, password)) }

    fun signOut() {
        val b = backend ?: return
        scope.launch {
            b.signOut()
            home.reset()
            tasks.clear(); calendar.clear()
            _state.update { ShellState(prefs = it.prefs, serverUrl = it.serverUrl, screen = Screen.SignIn) }
        }
    }

    fun setPrefs(prefs: UiPrefs) {
        settings.save(prefs)
        _state.update { it.copy(prefs = prefs) }
    }

    fun choose(groupId: String) {
        val g = _state.value.groups.firstOrNull { it.groupId == groupId } ?: return
        if (!GroupRules.usable(g)) return
        settings.activeGroupId = groupId
        home.reset()
        _state.update { it.copy(activeGroupId = groupId, unread = it.unread + (groupId to 0)) }
        val b = backend ?: return
        // Opening a group clears its count. If this fails the count simply clears next time.
        scope.launch { runCatching { b.openGroup(groupId) } }
    }

    fun showCreateGroup(show: Boolean) = _state.update { it.copy(creatingGroup = show, error = "") }

    fun createGroup(name: String, displayName: String) {
        val b = backend ?: return
        val me = (_state.value.screen as? Screen.Main)?.me ?: return
        if (name.isBlank()) {
            _state.update { it.copy(error = "Give the group a name.") }
            return
        }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            try {
                val made = b.createGroup(name, displayName.ifBlank { me.username })
                _state.update { it.copy(groups = it.groups + made, creatingGroup = false, busy = false) }
                choose(made.groupId)
            } catch (e: ShellProblem) {
                problem(e)
            }
        }
    }

    /** Load the Home for the group in view on this kind of screen and in this viewing mode. */
    fun loadHome(surface: Surface, mode: UiMode) {
        val g = _state.value.active ?: return
        home.load(g.groupId, surface, mode)
    }

    fun refresh() {
        val b = backend ?: return
        _state.update { it.copy(groupsLoading = true) }
        scope.launch {
            try {
                val gs = b.groups()
                val un = b.unread()
                val chosen = GroupRules.chooseActive(gs, settings.activeGroupId)?.groupId
                val cleared = if (chosen != null) un + (chosen to 0) else un
                _state.update { it.copy(groups = gs, unread = cleared, activeGroupId = chosen, groupsLoading = false, error = "") }
                if (chosen != null) runCatching { b.openGroup(chosen) }
            } catch (e: ShellProblem) {
                if (e.signedOut) signedOutElsewhere() else problem(e)
            }
        }
    }

    private fun submit(block: suspend (ShellBackend) -> Unit) {
        val b = backend ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            try {
                block(b)
            } catch (e: SignInFailed) {
                _state.update { it.copy(busy = false, error = e.message ?: "Something went wrong.") }
            } catch (e: ShellProblem) {
                problem(e)
            }
        }
    }

    private fun signedIn(me: Me) {
        _state.update { it.copy(screen = Screen.Main(me), busy = false, error = "", groupsLoading = true) }
        refresh()
    }

    private fun arrive(s: StartState) {
        when (s) {
            is StartState.SignedIn -> signedIn(s.me)
            StartState.NeedsSetup -> _state.update { it.copy(screen = Screen.Setup) }
            StartState.SetupOff -> _state.update { it.copy(screen = Screen.SetupOff) }
            StartState.NeedsSignIn -> _state.update { it.copy(screen = Screen.SignIn) }
            is StartState.Unreachable -> _state.update { it.copy(screen = Screen.Unreachable(s.message)) }
        }
    }

    private fun signedOutElsewhere() {
        home.reset()
        tasks.clear(); calendar.clear()
        _state.update {
        ShellState(prefs = it.prefs, serverUrl = it.serverUrl, screen = Screen.SignIn, error = "You were signed out. Sign in again.")
        }
    }

    private fun problem(e: ShellProblem) = _state.update { it.copy(busy = false, groupsLoading = false, error = e.message ?: "Something went wrong.") }

    companion object {
        /** A server address as typed: add https:// when no scheme was given, drop trailing slashes. Null when empty or unusable. */
        fun normalise(typed: String): String? {
            val t = typed.trim().trimEnd('/')
            if (t.isEmpty() || t.endsWith(":") || t.any { it.isWhitespace() }) return null
            val withScheme = if (t.startsWith("http://") || t.startsWith("https://")) t else "https://$t"
            return withScheme.takeIf { it.substringAfter("://").isNotEmpty() }
        }
    }
}

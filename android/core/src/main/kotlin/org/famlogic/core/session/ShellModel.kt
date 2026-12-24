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
    /**
     * The last step of first-run setup: save the recovery kit and give the saved file back so the server can check it.
     * [file] is the kit once made; [passphrase] is kept only in memory until the file has been checked.
     */
    data class Kit(val me: Me, val groupId: String, val file: String? = null, val passphrase: String = "", val saved: Boolean = false) : Screen
    data class Main(val me: Me) : Screen
    /** Joining a group from an invitation. [returnTo] is where Not now goes back to. */
    data class Invitation(
        val token: String,
        val groupName: String,
        val returnTo: Screen,
        val signedInAs: String? = null,
        val haveAccount: Boolean = false,
    ) : Screen
}

/** The three places the bottom bar leads to. Calendar joins them when its screens are built. */
enum class Section(val label: String) { Home("Home"), Calendar("Calendar"), Tasks("Tasks"), Chat("Chat"), Groups("Groups") }

data class ShellState(
    val section: Section = Section.Home,
    val screen: Screen = Screen.Loading,
    val prefs: UiPrefs = UiPrefs(),
    val serverUrl: String? = null,
    /** Words to show beside the form that was just submitted. */
    val error: String = "",
    val busy: Boolean = false,
    /** Good news or a wait the person should know about, shown on the Groups tab (for example: waiting for approval). */
    val notice: String = "",
    val groups: List<GroupMembership> = emptyList(),
    val unread: Map<String, Int> = emptyMap(),
    val activeGroupId: String? = null,
    val groupsLoading: Boolean = false,
    val creatingGroup: Boolean = false,
    /** The permission areas the person may view in the open group; decides which parts Groups lists. */
    val viewable: Set<String> = emptySet(),
    /** Every "area.action" the person is allowed, or null when it could not be read. Screens hide what the rules refuse; the server still decides. */
    val permitted: Set<String>? = null,
) {
    fun may(area: String, action: String): Boolean = permitted == null || "$area.$action" in permitted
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
    private val outbox: org.famlogic.core.sync.Outbox = org.famlogic.core.sync.Outbox(org.famlogic.core.sync.MemoryOutboxStorage()),
    cursors: org.famlogic.core.sync.CursorStore = org.famlogic.core.sync.MemoryCursors(),
) {
    private val _state = MutableStateFlow(ShellState(prefs = settings.load(), serverUrl = settings.serverUrl))
    val state: StateFlow<ShellState> = _state

    private var backend: ShellBackend? = settings.serverUrl?.let(backendFor)

    /** Home of the group in view, with arranging and saving. */
    val home = HomeEditor({ backend }, scope, homeSaveDelayMs, onSignedOut = { signedOutElsewhere() })
    val homeState: StateFlow<HomeState> get() = home.state

    /** Tasks of the group in view. */
    val tasks = TasksModel({ backend?.tasks }, scope, onSignedOut = { signedOutElsewhere() }, queue = object : org.famlogic.core.tasks.TaskQueue {
        override val offline get() = sync.state.value.offline
        override fun add(groupId: String, change: org.famlogic.core.tasks.TaskChange) = sync.queue(
            org.famlogic.core.tasks.TaskQueueCodec.kind(change), groupId, org.famlogic.core.tasks.TaskQueueCodec.payload(change),
            org.famlogic.core.tasks.TaskQueueCodec.record(change), org.famlogic.core.tasks.TaskQueueCodec.revision(change),
        )
        override fun waiting(groupId: String) = sync.waiting(groupId).mapNotNull { c -> org.famlogic.core.tasks.TaskQueueCodec.read(c)?.let { c.requestId to it } }
    })
    val tileData = org.famlogic.core.home.TileDataModel({ backend?.chores }, { backend?.rewards }, { backend?.meals }, { backend?.routines }, { backend?.calendar }, { backend?.tasks }, { backend?.profiles }, { backend?.maintenance }, { backend?.wake }, { backend?.meetings }, { backend?.board }, { backend?.search }, { backend?.map }, { g -> backend?.homeBadges(g) ?: false }, scope, onSignedOut = { signedOutElsewhere() })
    val chores = org.famlogic.core.chores.ChoresModel({ backend?.chores }, scope, onSignedOut = { signedOutElsewhere() }, queue = object : org.famlogic.core.chores.ChoreQueue {
        override val offline get() = sync.state.value.offline
        override fun add(groupId: String, occurrenceId: String) = sync.queue(org.famlogic.core.chores.CHORE_COMPLETE, groupId, emptyMap(), occurrenceId, null)
        override fun waiting(groupId: String) = sync.waiting(groupId).filter { it.kind == org.famlogic.core.chores.CHORE_COMPLETE }.mapNotNull { it.recordId }.toSet()
    })
    val routines = org.famlogic.core.routines.RoutinesModel({ backend?.routines }, scope, onSignedOut = { signedOutElsewhere() })
    val careCards = org.famlogic.core.profiles.CareCardsModel({ backend?.profiles }, scope, onSignedOut = { signedOutElsewhere() })
    val timers = org.famlogic.core.timers.TimersModel({ backend?.timers }, scope, onSignedOut = { signedOutElsewhere() })
    val tools = org.famlogic.core.tools.ToolsModel({ backend?.tools }, scope, onSignedOut = { signedOutElsewhere() })
    val sync: org.famlogic.core.sync.SyncModel = org.famlogic.core.sync.SyncModel({ backend?.sync }, outbox, cursors, scope, onSignedOut = { signedOutElsewhere() }, sender = { c -> sendQueued(c) })

    /** Sends one change that waited on the device, to the part of the server it belongs to. */
    private suspend fun sendQueued(c: org.famlogic.core.sync.Command): org.famlogic.core.sync.SendResult {
        val b = backend ?: return org.famlogic.core.sync.SendResult.Retry
        return if (c.kind.startsWith("task.")) org.famlogic.core.tasks.sendTaskChange(b.tasks, c)
        else if (c.kind == org.famlogic.core.chores.CHORE_COMPLETE) org.famlogic.core.chores.sendChoreCompletion(b.chores, c)
        else org.famlogic.core.sync.SendResult.Refused("This change could not be sent from this device.")
    }
    val dietary = org.famlogic.core.dietary.DietaryModel({ backend?.dietary }, scope, onSignedOut = { signedOutElsewhere() })
    val exportData = org.famlogic.core.export.ExportModel({ backend?.export }, scope, onSignedOut = { signedOutElsewhere() })
    val map = org.famlogic.core.map.MapModel({ backend?.map }, scope, onSignedOut = { signedOutElsewhere() })
    val history = org.famlogic.core.map.HistoryModel({ backend?.map }, scope, onSignedOut = { signedOutElsewhere() })
    val journeys = org.famlogic.core.map.JourneysModel({ backend?.journeys }, scope, onSignedOut = { signedOutElsewhere() })
    val cameraTile = org.famlogic.core.cameras.CameraTileModel({ backend?.cameras }, scope, onSignedOut = { signedOutElsewhere() })
    val cameras = org.famlogic.core.cameras.CamerasModel({ backend?.cameras }, scope, onSignedOut = { signedOutElsewhere() })
    val vaccines = org.famlogic.core.vaccines.VaccinesModel({ backend?.vaccines }, scope, onSignedOut = { signedOutElsewhere() })
    val vetVisit = org.famlogic.core.vet.VetVisitModel({ backend?.vetVisits }, scope, onSignedOut = { signedOutElsewhere() })
    val meetings = org.famlogic.core.meetings.MeetingsModel({ backend?.meetings }, scope, onSignedOut = { signedOutElsewhere() })
    val timelines = org.famlogic.core.timelines.TimelinesModel({ backend?.timelines }, scope, onSignedOut = { signedOutElsewhere() })
    val wake = org.famlogic.core.wake.WakeModel({ backend?.wake }, scope, onSignedOut = { signedOutElsewhere() })
    val pantry = org.famlogic.core.pantry.PantryModel({ backend?.pantry }, scope, onSignedOut = { signedOutElsewhere() })
    val pictures = org.famlogic.core.photos.PicturesModel({ backend?.pictures }, scope, onSignedOut = { signedOutElsewhere() })
    val board = org.famlogic.core.board.BoardModel({ backend?.board }, scope, onSignedOut = { signedOutElsewhere() })
    val meals = org.famlogic.core.meals.MealsModel({ backend?.meals }, scope, onSignedOut = { signedOutElsewhere() })
    val feed = org.famlogic.core.feed.FeedModel({ backend?.feed }, scope, onSignedOut = { signedOutElsewhere() })
    val recipes = org.famlogic.core.recipes.RecipesModel({ backend?.recipes }, scope, onSignedOut = { signedOutElsewhere() })
    val screenTime = org.famlogic.core.screentime.ScreenTimeModel({ backend?.screenTime }, scope, onSignedOut = { signedOutElsewhere() })
    val maintenance = org.famlogic.core.maintenance.MaintenanceModel({ backend?.maintenance }, scope, onSignedOut = { signedOutElsewhere() }, held = org.famlogic.core.maintenance.SettingsHeldCards({ settings.heldCards }, { settings.heldCards = it }))
    val kudos = org.famlogic.core.kudos.KudosModel({ backend?.kudos }, scope, onSignedOut = { signedOutElsewhere() }, onSent = { feed.reload() })
    /** A polls model for one chat message; each poll in a conversation has its own. */
    fun newPollsModel() = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() })
    val feedPolls = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() })
    val boardPolls = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() })
    val mealPolls = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() })
    val managedHome = org.famlogic.core.home.ManagedHomeModel({ backend?.managedHome }, scope, onSignedOut = { signedOutElsewhere() })
    val notices = org.famlogic.core.notices.NoticesModel({ backend?.mySettings }, scope, onSignedOut = { signedOutElsewhere() })
    val templates: org.famlogic.core.tasks.TemplatesModel = org.famlogic.core.tasks.TemplatesModel({ backend?.templates }, scope, onSignedOut = { signedOutElsewhere() }, onStarted = { g -> tasks.open(g) })
    /** Where this phone is, for an SOS or a Safe Journey that shares it; the Safety screen gives it a reader. */
    val positions = org.famlogic.core.safety.PositionBody()
    val safeJourney = org.famlogic.core.safety.SafeJourneyModel({ backend?.safeJourney }, scope, onSignedOut = { signedOutElsewhere() }, positions = positions)
    val trips = org.famlogic.core.trips.TripsModel({ backend?.trips }, scope, onSignedOut = { signedOutElsewhere() })
    val health = org.famlogic.core.health.HealthModel({ backend?.health }, scope, onSignedOut = { signedOutElsewhere() })
    val chat = org.famlogic.core.chat.ChatModel({ backend?.chat }, scope, onSignedOut = { signedOutElsewhere() })
    val tripPolls = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() })
    val emergency = org.famlogic.core.safety.EmergencyCardModel({ backend?.emergency }, scope, onSignedOut = { signedOutElsewhere() })
    val safety = org.famlogic.core.safety.SafetyModel({ backend?.safety }, scope, onSignedOut = { signedOutElsewhere() }, positions = positions)
    val quickAdd = org.famlogic.core.quickadd.QuickAddModel({ backend?.quickAdd }, scope, onSignedOut = { signedOutElsewhere() })
    val dayProfiles = org.famlogic.core.dayprofiles.DayProfilesModel({ backend?.dayProfiles }, scope, onSignedOut = { signedOutElsewhere() })
    val search = org.famlogic.core.search.SearchModel({ backend?.search }, scope, onSignedOut = { signedOutElsewhere() })
    /** Set when a search result asks for a screen that lives inside another part of the app; the screen takes it once. */
    val openPart = MutableStateFlow<String?>(null)
    val openHome = MutableStateFlow<String?>(null)
    val vault = org.famlogic.core.vault.VaultModel({ backend?.vault }, scope, onSignedOut = { signedOutElsewhere() })
    val contacts = org.famlogic.core.profiles.ContactsModel({ backend?.contacts }, scope, onSignedOut = { signedOutElsewhere() })
    val profiles = org.famlogic.core.profiles.ProfilesModel({ backend?.profiles }, scope, onSignedOut = { signedOutElsewhere() })
    val fairness = org.famlogic.core.chores.FairnessModel({ backend?.chores }, { chores.state.value.names }, scope, onSignedOut = { signedOutElsewhere() })
    val rewards = org.famlogic.core.chores.RewardsModel({ backend?.rewards }, { chores.state.value.names }, scope, onSignedOut = { signedOutElsewhere() })
    val people = org.famlogic.core.people.PeopleModel({ backend?.people }, scope, { state.value.serverUrl }, onSignedOut = { signedOutElsewhere() })
    val calendar = CalendarModel(
        { backend?.calendar }, scope,
        initialView = CalView.of(settings.calendarView),
        onViewChosen = { settings.calendarView = it.id },
        initialHints = settings.calendarHints, initialRoutines = settings.calendarRoutines,
        onSwitches = { h, r -> settings.calendarHints = h; settings.calendarRoutines = r },
        onSignedOut = { signedOutElsewhere() },
        polls = org.famlogic.core.polls.PollsModel({ backend?.polls }, scope, onSignedOut = { signedOutElsewhere() }),
    )

    /** Reads what this person may view in the open group, so Groups lists only those parts. Cannot be read means none beyond what everyone sees. */
    fun loadViewable() {
        val a = _state.value.active ?: return
        val b = backend ?: return
        scope.launch {
            val areas = try { b.viewableAreas(a.groupId, a.membershipId) } catch (e: Exception) { emptySet() }
            val allowed = try { b.permittedActions(a.groupId, a.membershipId) } catch (e: Exception) { null }
            _state.update { it.copy(viewable = areas, permitted = allowed) }
        }
    }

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
            tasks.clear(); chores.clear(); rewards.clear(); fairness.clear(); routines.clear(); profiles.clear(); careCards.clear(); contacts.clear(); vaccines.clear(); emergency.clear(); safeJourney.clear(); trips.clear(); health.clear(); chat.clear(); tripPolls.clear(); cameras.clear(); map.clear(); history.clear(); journeys.clear(); notices.clear(); templates.clear(); safety.clear(); search.clear(); dayProfiles.clear(); quickAdd.clear(); exportData.clear(); vetVisit.clear(); managedHome.clear(); screenTime.clear(); meetings.clear(); sync.clear(); dietary.clear(); tileData.clear(); pictures.clear(); boardPolls.clear(); feedPolls.clear(); mealPolls.clear(); tools.clear(); timelines.clear(); wake.clear(); vault.clear(); maintenance.clear(); recipes.clear(); kudos.clear(); feed.clear(); meals.clear(); board.clear(); pantry.clear(); timers.clear(); calendar.clear(); people.clear()
            _state.update { ShellState(prefs = it.prefs, screen = Screen.NeedsServer) }
        }
    }

    /** First-run setup ends with the recovery kit: the person is held there until the saved file has been checked. */
    fun setup(setupPassword: String, username: String, password: String, groupName: String) =
        submit {
            val me = it.setup(setupPassword, username, password, groupName)
            val group = runCatching { it.groups().firstOrNull()?.groupId }.getOrNull()
            val needed = group != null && !runCatching { it.kitSaved() }.getOrDefault(true)
            if (needed) _state.update { s -> s.copy(screen = Screen.Kit(me, group!!), busy = false, error = "") } else signedIn(me)
        }

    /** The passphrase must be typed twice the same; the server checks its length and the account password. */
    fun makeKit(accountPassword: String, passphrase: String, again: String) {
        val k = _state.value.screen as? Screen.Kit ?: return
        if (passphrase != again) {
            _state.update { it.copy(error = "The two passphrases are not the same.") }
            return
        }
        submit { b ->
            val file = b.makeKit(accountPassword, k.groupId, passphrase)
            _state.update { it.copy(screen = k.copy(file = file, passphrase = passphrase), busy = false, error = "") }
        }
    }

    /** The kit file reached the person's storage; now they choose it again to prove it was saved. */
    fun kitFileSaved() {
        val k = _state.value.screen as? Screen.Kit ?: return
        _state.update { it.copy(screen = k.copy(saved = true), error = "") }
    }

    fun confirmKit(file: String) {
        val k = _state.value.screen as? Screen.Kit ?: return
        submit { b ->
            b.confirmKit(file, k.passphrase)
            signedIn(k.me)
        }
    }

    fun kitFileProblem(message: String) = _state.update { it.copy(error = message) }

    fun signIn(username: String, password: String) = submit { signedIn(it.signIn(username, password)) }

    /** Open an invitation from pasted text: a whole link (which also names the server) or just the code. */
    fun openInvitation(text: String) {
        val parsed = InvitationLink.parse(text)
        if (parsed == null) {
            _state.update { it.copy(error = "That does not look like an invitation link or code. Paste the whole link you were sent.") }
            return
        }
        val server = parsed.server?.let { normalise(it) }
        if (parsed.server != null && server == null) {
            _state.update { it.copy(error = "That link does not name a usable server. Paste the whole link you were sent.") }
            return
        }
        if (server != null && server != _state.value.serverUrl) {
            // The link is for another server than this one: sign out here and use it.
            val old = backend
            scope.launch { runCatching { old?.signOut() } }
            settings.serverUrl = server
            settings.activeGroupId = null
            backend = backendFor(server)
            home.reset(); tasks.clear(); chores.clear(); rewards.clear(); fairness.clear(); routines.clear(); profiles.clear(); careCards.clear(); contacts.clear(); vaccines.clear(); emergency.clear(); safeJourney.clear(); trips.clear(); health.clear(); chat.clear(); tripPolls.clear(); cameras.clear(); map.clear(); history.clear(); journeys.clear(); notices.clear(); templates.clear(); safety.clear(); search.clear(); dayProfiles.clear(); quickAdd.clear(); exportData.clear(); vetVisit.clear(); managedHome.clear(); screenTime.clear(); meetings.clear(); sync.clear(); dietary.clear(); tileData.clear(); pictures.clear(); boardPolls.clear(); feedPolls.clear(); mealPolls.clear(); tools.clear(); timelines.clear(); wake.clear(); vault.clear(); maintenance.clear(); recipes.clear(); kudos.clear(); feed.clear(); meals.clear(); board.clear(); timers.clear(); calendar.clear(); people.clear()
            _state.update { ShellState(prefs = it.prefs, serverUrl = server, screen = Screen.SignIn) }
        }
        if (backend == null) {
            _state.update { it.copy(error = "Enter the server address first, or paste the whole invitation link.") }
            return
        }
        val from = _state.value.screen
        val me = (from as? Screen.Main)?.me
        submit { b ->
            val group = b.previewInvitation(parsed.token)
            _state.update { it.copy(screen = Screen.Invitation(parsed.token, group, returnTo = from.takeIf { s -> s !is Screen.Invitation } ?: Screen.SignIn, signedInAs = me?.username), busy = false, error = "") }
        }
    }

    fun invitationHaveAccount(on: Boolean) = _state.update { st ->
        (st.screen as? Screen.Invitation)?.let { st.copy(screen = it.copy(haveAccount = on), error = "") } ?: st
    }

    fun leaveInvitation() = _state.update { st ->
        (st.screen as? Screen.Invitation)?.let { st.copy(screen = it.returnTo, error = "") } ?: st
    }

    /** A new person: make the account and join. */
    fun joinNew(username: String, password: String, displayName: String) {
        val inv = _state.value.screen as? Screen.Invitation ?: return
        submit { joined(it.join(inv.token, username, password, displayName)) }
    }

    /** Someone with an account: sign in and join. */
    fun joinExisting(username: String, password: String, displayName: String) {
        val inv = _state.value.screen as? Screen.Invitation ?: return
        submit { joined(it.signInAndAccept(inv.token, username, password, displayName)) }
    }

    /** Someone already signed in: join with the account in use. */
    fun joinSignedIn(displayName: String) {
        val inv = _state.value.screen as? Screen.Invitation ?: return
        val me = (inv.returnTo as? Screen.Main)?.me ?: return
        submit { b ->
            val m = b.accept(inv.token, displayName.ifBlank { me.username })
            joined(Joined(me, m))
        }
    }

    private fun joined(j: Joined) {
        settings.activeGroupId = j.membership.groupId
        home.reset(); tasks.clear(); chores.clear(); rewards.clear(); fairness.clear(); routines.clear(); profiles.clear(); careCards.clear(); contacts.clear(); vaccines.clear(); emergency.clear(); safeJourney.clear(); trips.clear(); health.clear(); chat.clear(); tripPolls.clear(); cameras.clear(); map.clear(); history.clear(); journeys.clear(); notices.clear(); templates.clear(); safety.clear(); search.clear(); dayProfiles.clear(); quickAdd.clear(); exportData.clear(); vetVisit.clear(); managedHome.clear(); screenTime.clear(); meetings.clear(); sync.clear(); dietary.clear(); tileData.clear(); pictures.clear(); boardPolls.clear(); feedPolls.clear(); mealPolls.clear(); tools.clear(); timelines.clear(); wake.clear(); vault.clear(); maintenance.clear(); recipes.clear(); kudos.clear(); feed.clear(); meals.clear(); board.clear(); timers.clear(); calendar.clear(); people.clear()
        val waiting = j.membership.suspended
        signedIn(j.me)
        _state.update {
            it.copy(
                section = if (waiting) Section.Groups else Section.Home,
                notice = if (waiting) "You have joined ${j.membership.groupName}. A group admin has to approve you before you can use it. You will be able to open it here once they do." else "",
            )
        }
    }

    /**
     * Signs out and clears what this person could see, but only after the server has ended the sign-in. Reports
     * done, or the plain reason it could not. Used when a grown-up hands a tablet to a child.
     */
    fun signOutEverywhere(onResult: (String?) -> Unit) {
        val b = backend ?: run { onResult("Cannot reach the server. Check the connection and try again."); return }
        scope.launch {
            try { b.signOutStrict() } catch (e: ShellProblem) { onResult(e.message ?: "That did not work."); return@launch }
            clearSignedIn()
            onResult(null)
        }
    }

    fun signOut() {
        val b = backend ?: return
        scope.launch {
            b.signOut()
            clearSignedIn()
        }
    }

    private fun clearSignedIn() {
        run {
            home.reset()
            tasks.clear(); chores.clear(); rewards.clear(); fairness.clear(); routines.clear(); profiles.clear(); careCards.clear(); contacts.clear(); vaccines.clear(); emergency.clear(); safeJourney.clear(); trips.clear(); health.clear(); chat.clear(); tripPolls.clear(); cameras.clear(); map.clear(); history.clear(); journeys.clear(); notices.clear(); templates.clear(); safety.clear(); search.clear(); dayProfiles.clear(); quickAdd.clear(); exportData.clear(); vetVisit.clear(); managedHome.clear(); screenTime.clear(); meetings.clear(); sync.clear(); dietary.clear(); tileData.clear(); pictures.clear(); boardPolls.clear(); feedPolls.clear(); mealPolls.clear(); tools.clear(); timelines.clear(); wake.clear(); vault.clear(); maintenance.clear(); recipes.clear(); kudos.clear(); feed.clear(); meals.clear(); board.clear(); timers.clear(); calendar.clear(); people.clear()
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
        _state.update { it.copy(notice = "", activeGroupId = groupId, unread = it.unread + (groupId to 0)) }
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
        tasks.clear(); chores.clear(); rewards.clear(); fairness.clear(); routines.clear(); profiles.clear(); careCards.clear(); contacts.clear(); vaccines.clear(); emergency.clear(); safeJourney.clear(); trips.clear(); health.clear(); chat.clear(); tripPolls.clear(); cameras.clear(); map.clear(); history.clear(); journeys.clear(); notices.clear(); templates.clear(); safety.clear(); search.clear(); dayProfiles.clear(); quickAdd.clear(); exportData.clear(); vetVisit.clear(); managedHome.clear(); screenTime.clear(); meetings.clear(); sync.clear(); dietary.clear(); tileData.clear(); pictures.clear(); boardPolls.clear(); feedPolls.clear(); mealPolls.clear(); tools.clear(); timelines.clear(); wake.clear(); vault.clear(); maintenance.clear(); recipes.clear(); kudos.clear(); feed.clear(); meals.clear(); board.clear(); timers.clear(); calendar.clear(); people.clear()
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

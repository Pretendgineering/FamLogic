package org.famlogic.core.session

import java.io.IOException
import okhttp3.Call
import org.famlogic.core.api.apis.DeliveryApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.apis.HomeApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.CreateGroupRequest
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.HomeItem
import org.famlogic.core.api.models.SaveHomeRequest
import org.famlogic.core.api.models.Me
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.UiMode

/** What the screens need from the server, in one place, so the screens never touch the network code. */
/** The kinds of day a rule can name, and the kind today is for the person. */
data class DayKindsToday(val kinds: List<Pair<String, String>> = emptyList(), val today: String? = null)

interface ShellBackend {
    /** Polls on a board or a planned meal. */
    val polls: org.famlogic.core.polls.PollsBackend get() = org.famlogic.core.polls.NoPollsBackend
    /** A Group Admin's way to arrange and lock another member's Home. */
    val managedHome: org.famlogic.core.home.ManagedHomeBackend get() = org.famlogic.core.home.NoManagedHomeBackend
    /** The permission areas this person may view in a group, from their effective permissions. */
    suspend fun viewableAreas(groupId: String, membershipId: String): Set<String> = emptySet()
    /** Every "area.action" this person is allowed in the group, or null when it cannot be read (then nothing is hidden; the server still refuses). */
    suspend fun permittedActions(groupId: String, membershipId: String): Set<String>? = null
    /** Tasks, checklists, chores and routines of the groups this person is in. */
    val tasks: org.famlogic.core.tasks.TasksBackend
    val calendar: org.famlogic.core.calendar.CalendarBackend
    val people: org.famlogic.core.people.PeopleBackend
    val chores: org.famlogic.core.chores.ChoresBackend get() = org.famlogic.core.chores.NoChoresBackend
    val rewards: org.famlogic.core.chores.RewardsBackend get() = org.famlogic.core.chores.NoRewardsBackend
    val routines: org.famlogic.core.routines.RoutinesBackend get() = org.famlogic.core.routines.NoRoutinesBackend
    val profiles: org.famlogic.core.profiles.ProfilesBackend get() = org.famlogic.core.profiles.NoProfilesBackend
    val timers: org.famlogic.core.timers.TimersBackend get() = org.famlogic.core.timers.NoTimersBackend
    val tools: org.famlogic.core.tools.ToolsBackend get() = org.famlogic.core.tools.NoToolsBackend
    val timelines: org.famlogic.core.timelines.TimelinesBackend get() = org.famlogic.core.timelines.NoTimelinesBackend
    val sync: org.famlogic.core.sync.SyncBackend get() = org.famlogic.core.sync.NoSyncBackend
    /** This device's alerts from the family's own server, for showing as system notifications. */
    val alerts: org.famlogic.core.alerts.AlertsBackend get() = org.famlogic.core.alerts.NoAlertsBackend
    val dietary: org.famlogic.core.dietary.DietaryBackend get() = org.famlogic.core.dietary.NoDietaryBackend
    /** Whether action badges may show for this group (false when the person has muted it). */
    suspend fun homeBadges(groupId: String): Boolean = false
    /** The kinds of day (id and name) and the kind today is for this person, for Home's page rules. Empty when they cannot be read. */
    suspend fun dayKindsToday(groupId: String, today: String): DayKindsToday = DayKindsToday()
    val map: org.famlogic.core.map.MapBackend get() = org.famlogic.core.map.NoMapBackend
    val journeys: org.famlogic.core.map.JourneysBackend get() = org.famlogic.core.map.NoJourneysBackend
    val export: org.famlogic.core.export.ExportBackend get() = org.famlogic.core.export.NoExportBackend
    val vaccines: org.famlogic.core.vaccines.VaccinesBackend get() = org.famlogic.core.vaccines.NoVaccinesBackend
    val cameras: org.famlogic.core.cameras.CamerasBackend get() = org.famlogic.core.cameras.NoCamerasBackend
    val vetVisits: org.famlogic.core.vet.VetVisitBackend get() = org.famlogic.core.vet.NoVetVisitBackend
    val meetings: org.famlogic.core.meetings.MeetingsBackend get() = org.famlogic.core.meetings.NoMeetingsBackend
    val wake: org.famlogic.core.wake.WakeBackend get() = org.famlogic.core.wake.NoWakeBackend
    val quickAdd: org.famlogic.core.quickadd.QuickAddBackend get() = org.famlogic.core.quickadd.NoQuickAddBackend
    val dayProfiles: org.famlogic.core.dayprofiles.DayProfilesBackend get() = org.famlogic.core.dayprofiles.NoDayProfilesBackend
    val search: org.famlogic.core.search.SearchBackend get() = org.famlogic.core.search.NoSearchBackend
    val templates: org.famlogic.core.tasks.TemplatesBackend get() = org.famlogic.core.tasks.NoTemplatesBackend
    val safety: org.famlogic.core.safety.SafetyBackend get() = org.famlogic.core.safety.NoSafetyBackend
    val safeJourney: org.famlogic.core.safety.SafeJourneyBackend get() = org.famlogic.core.safety.NoSafeJourneyBackend
    val trips: org.famlogic.core.trips.TripsBackend get() = org.famlogic.core.trips.NoTripsBackend
    val health: org.famlogic.core.health.HealthBackend get() = org.famlogic.core.health.NoHealthBackend
    val chat: org.famlogic.core.chat.ChatBackend get() = org.famlogic.core.chat.NoChatBackend
    val emergency: org.famlogic.core.safety.EmergencyBackend get() = org.famlogic.core.safety.NoEmergencyBackend
    val vault: org.famlogic.core.vault.VaultBackend get() = org.famlogic.core.vault.NoVaultBackend
    val mySettings: org.famlogic.core.notices.SettingsBackend get() = org.famlogic.core.notices.NoSettingsBackend
    val pantry: org.famlogic.core.pantry.PantryBackend get() = org.famlogic.core.pantry.NoPantryBackend
    val board: org.famlogic.core.board.BoardBackend get() = org.famlogic.core.board.NoBoardBackend
    val pictures: org.famlogic.core.photos.PicturesBackend get() = org.famlogic.core.photos.NoPicturesBackend
    val meals: org.famlogic.core.meals.MealsBackend get() = org.famlogic.core.meals.NoMealsBackend
    val feed: org.famlogic.core.feed.FeedBackend get() = org.famlogic.core.feed.NoFeedBackend
    val kudos: org.famlogic.core.kudos.KudosBackend get() = org.famlogic.core.kudos.NoKudosBackend
    val recipes: org.famlogic.core.recipes.RecipesBackend get() = org.famlogic.core.recipes.NoRecipesBackend
    val maintenance: org.famlogic.core.maintenance.MaintenanceBackend get() = org.famlogic.core.maintenance.NoMaintenanceBackend
    val screenTime: org.famlogic.core.screentime.ScreenTimeBackend get() = org.famlogic.core.screentime.NoScreenTimeBackend
    val contacts: org.famlogic.core.profiles.ContactsBackend get() = org.famlogic.core.profiles.NoContactsBackend

    suspend fun start(): StartState
    /** Whether this server's recovery kit has been saved. True by default so a backend with no kit never holds anyone back. */
    suspend fun kitSaved(): Boolean = true
    /** Makes the kit, sealed under [passphrase]; the account password confirms it is the person. Returns the file text. */
    suspend fun makeKit(accountPassword: String, groupId: String, passphrase: String): String = error("not available")
    /** Gives the saved file back so the server can check it opens. */
    suspend fun confirmKit(file: String, passphrase: String) {}
    suspend fun setup(setupPassword: String, username: String, password: String, groupName: String): Me
    suspend fun signIn(username: String, password: String): Me
    suspend fun signOut()

    /** Signs out only once the server has ended the sign-in; throws [ShellProblem] and keeps the sign-in when it cannot. */
    suspend fun signOutStrict() { signOut() }
    /** The name of the group an invitation is for. Throws [SignInFailed] in plain words when it does not work. */
    suspend fun previewInvitation(token: String): String
    suspend fun join(token: String, username: String, password: String, displayName: String): Joined
    suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String): Joined
    suspend fun accept(token: String, displayName: String): GroupMembership
    suspend fun groups(): List<GroupMembership>
    suspend fun unread(): Map<String, Int>
    suspend fun openGroup(groupId: String)
    suspend fun createGroup(name: String, displayName: String): GroupMembership

    /** The saved Home for this person, or null when none is saved (a blank saved Home is an empty grid, not null). */
    suspend fun home(groupId: String, surface: Surface, mode: UiMode): SavedHome?

    /** Save the Home. Throws [ShellProblem] with `conflict` when it changed somewhere else, `offline` when the server cannot be reached. */
    suspend fun saveHome(groupId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid): Long

    /** Starter templates for a person with no saved Home, or null when none are offered. */
    suspend fun starters(groupId: String): StarterOffer?
}

data class StarterTile(val tile: String, val size: String)
data class Starter(val id: String, val label: String, val tiles: List<StarterTile>)
data class StarterOffer(val suggested: String, val templates: List<Starter>)

data class SavedHome(val version: Long, val managed: Boolean, val grid: HomeGrid)

/** The real backend, talking to a FamLogic server. */
class ApiBackend(
    baseUrl: String,
    store: SessionStore,
    client: Call.Factory = ApiClient.defaultClient,
    deviceName: String = "Android device",
) : ShellBackend {
    private val session = SessionManager(baseUrl, store, client, deviceName)
    private val groupsApi = GroupsApi(baseUrl, client)
    private val dayProfilesApi = org.famlogic.core.api.apis.DayprofilesApi(baseUrl, client)
    private val delivery = DeliveryApi(baseUrl, client)
    private val homeApi = HomeApi(baseUrl, client)
    private val policyApi = org.famlogic.core.api.apis.PolicyApi(baseUrl, client)
    override suspend fun viewableAreas(groupId: String, membershipId: String): Set<String> =
        policyApi.effectivePermissions(groupId, membershipId).propertyEntries.filter { it.action == "view" && it.allowed }.map { it.area }.toSet()
    override suspend fun permittedActions(groupId: String, membershipId: String): Set<String>? =
        policyApi.effectivePermissions(groupId, membershipId).propertyEntries.filter { it.allowed }.map { it.area + "." + it.action }.toSet()
    override val managedHome = org.famlogic.core.home.ApiManagedHomeBackend(baseUrl, client)
    override val polls = org.famlogic.core.polls.ApiPollsBackend(baseUrl, client)
    override val tasks = org.famlogic.core.tasks.ApiTasksBackend(baseUrl, client)
    override val calendar = org.famlogic.core.calendar.ApiCalendarBackend(baseUrl, client)
    override val people = org.famlogic.core.people.ApiPeopleBackend(baseUrl, client)
    override val chores = org.famlogic.core.chores.ApiChoresBackend(baseUrl, client)
    override val rewards = org.famlogic.core.chores.ApiRewardsBackend(baseUrl, client)
    override val routines = org.famlogic.core.routines.ApiRoutinesBackend(baseUrl, client)
    override val profiles = org.famlogic.core.profiles.ApiProfilesBackend(baseUrl, client)
    override val contacts = org.famlogic.core.profiles.ApiContactsBackend(baseUrl, client)
    override val tools = org.famlogic.core.tools.ApiToolsBackend(baseUrl, client)
    override val timelines = org.famlogic.core.timelines.ApiTimelinesBackend(baseUrl, client)
    override val meetings = org.famlogic.core.meetings.ApiMeetingsBackend(baseUrl, client)
    override val dietary = org.famlogic.core.dietary.ApiDietaryBackend(baseUrl, client)
    override suspend fun dayKindsToday(groupId: String, today: String): DayKindsToday = try {
        val list = dayProfilesApi.listDayProfiles(groupId)
        DayKindsToday(list.profiles.map { it.id to it.name }, dayProfilesApi.dayProfileDays(groupId, today, list.me, 1).days.firstOrNull()?.profileId)
    } catch (e: Exception) {
        DayKindsToday() // without the day's kind, only rules that need it stay quiet
    }
    override suspend fun homeBadges(groupId: String) = try { homeApi.homeBadges(groupId).action } catch (e: ClientException) { false } catch (e: java.io.IOException) { false }
    override val map = org.famlogic.core.map.ApiMapBackend(baseUrl, client)
    override val journeys = org.famlogic.core.map.ApiJourneysBackend(baseUrl, client)
    override val export = org.famlogic.core.export.ApiExportBackend(baseUrl, client)
    override val vaccines = org.famlogic.core.vaccines.ApiVaccinesBackend(baseUrl, client)
    override val cameras = org.famlogic.core.cameras.ApiCamerasBackend(baseUrl, client)
    override val vetVisits = org.famlogic.core.vet.ApiVetVisitBackend(baseUrl, client)
    override val sync = org.famlogic.core.sync.ApiSyncBackend(baseUrl, client)
    override val alerts = org.famlogic.core.alerts.ApiAlertsBackend(baseUrl, client)
    override val wake = org.famlogic.core.wake.ApiWakeBackend(baseUrl, client)
    override val quickAdd = org.famlogic.core.quickadd.ApiQuickAddBackend(baseUrl, client)
    override val dayProfiles = org.famlogic.core.dayprofiles.ApiDayProfilesBackend(baseUrl, client)
    override val search = org.famlogic.core.search.ApiSearchBackend(baseUrl, client)
    override val templates = org.famlogic.core.tasks.ApiTemplatesBackend(baseUrl, client)
    override val safety = org.famlogic.core.safety.ApiSafetyBackend(baseUrl, client)
    override val safeJourney = org.famlogic.core.safety.ApiSafeJourneyBackend(baseUrl, client)
    override val trips = org.famlogic.core.trips.ApiTripsBackend(baseUrl, client)
    override val health = org.famlogic.core.health.ApiHealthBackend(baseUrl, client)
    override val chat = org.famlogic.core.chat.ApiChatBackend(baseUrl, client)
    override val emergency = org.famlogic.core.safety.ApiEmergencyBackend(baseUrl, client)
    override val vault = org.famlogic.core.vault.ApiVaultBackend(baseUrl, client)
    override val mySettings = org.famlogic.core.notices.ApiSettingsBackend(baseUrl, client)
    override val pantry = org.famlogic.core.pantry.ApiPantryBackend(baseUrl, client)
    override val board = org.famlogic.core.board.ApiBoardBackend(baseUrl, client)
    override val pictures = org.famlogic.core.photos.ApiPicturesBackend(baseUrl, client)
    override val meals = org.famlogic.core.meals.ApiMealsBackend(baseUrl, client)
    override val feed = org.famlogic.core.feed.ApiFeedBackend(baseUrl, client)
    override val kudos = org.famlogic.core.kudos.ApiKudosBackend(baseUrl, client)
    override val recipes = org.famlogic.core.recipes.ApiRecipesBackend(baseUrl, client)
    override val maintenance = org.famlogic.core.maintenance.ApiMaintenanceBackend(baseUrl, client)
    override val screenTime = org.famlogic.core.screentime.ApiScreenTimeBackend(baseUrl, client)
    override val timers = org.famlogic.core.timers.ApiTimersBackend(baseUrl, client)

    private val identityApi = org.famlogic.core.api.apis.IdentityApi(baseUrl, client)
    private val operationsApi = org.famlogic.core.api.apis.OperationsApi(baseUrl, client)

    override suspend fun start() = session.start()
    override suspend fun kitSaved() = guarded { operationsApi.recoveryKitStatus().saved }
    override suspend fun makeKit(accountPassword: String, groupId: String, passphrase: String) = guarded {
        identityApi.elevateSession(org.famlogic.core.api.models.ElevateRequest(accountPassword, groupId))
        operationsApi.exportRecoveryKit(org.famlogic.core.api.models.ExportRecoveryKitRequest(passphrase)).file
    }
    override suspend fun confirmKit(file: String, passphrase: String) {
        guarded { operationsApi.confirmRecoveryKit(org.famlogic.core.api.models.ConfirmRecoveryKitRequest(file, passphrase)) }
    }
    override suspend fun setup(setupPassword: String, username: String, password: String, groupName: String) =
        session.setup(setupPassword, username, password, groupName)
    override suspend fun signIn(username: String, password: String) = session.signIn(username, password)
    override suspend fun signOut() = session.signOut()
    override suspend fun signOutStrict() = session.signOutStrict()
    override suspend fun previewInvitation(token: String) = session.previewInvitation(token)
    override suspend fun join(token: String, username: String, password: String, displayName: String) = session.join(token, username, password, displayName)
    override suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String) = session.signInAndAccept(token, username, password, displayName)
    override suspend fun accept(token: String, displayName: String) = session.accept(token, displayName)

    override suspend fun groups(): List<GroupMembership> = guarded { groupsApi.listGroups().groups }
    override suspend fun unread(): Map<String, Int> = guarded { delivery.unreadCounts().counts }
    override suspend fun openGroup(groupId: String) = guarded { delivery.openGroup(groupId) }
    override suspend fun createGroup(name: String, displayName: String) =
        guarded { groupsApi.createGroup(CreateGroupRequest(name.trim(), displayName.trim())) }

    override suspend fun home(groupId: String, surface: Surface, mode: UiMode): SavedHome? = try {
        val r = homeApi.getHome(
            groupId,
            HomeApi.SurfaceGetHome.entries.first { it.value == surface.id },
            HomeApi.ModeGetHome.entries.first { it.value == mode.id },
        )
        SavedHome(r.version, r.managed, HomeGrid(r.columns, r.pageRows, r.items.map { TileItem(it.id, it.tile, it.w, it.h, it.col, it.row, it.settings.orEmpty()) }, r.pageNames.orEmpty(), r.pageRules?.let { pr -> org.famlogic.core.home.PageRules(pr.mode.value, pr.rules.map { x -> org.famlogic.core.home.PageRule(x.page, x.days.orEmpty().map { d -> d.value }, x.from, x.to, x.kind) }) }))
    } catch (e: ClientException) {
        if (e.statusCode == 404) null else throw ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE)
    }

    override suspend fun saveHome(groupId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid): Long = try {
        homeApi.putHome(
            groupId,
            HomeApi.SurfacePutHome.entries.first { it.value == surface.id },
            HomeApi.ModePutHome.entries.first { it.value == mode.id },
            SaveHomeRequest(baseVersion, grid.columns, grid.pageRows, grid.items.map { HomeItem(it.id, it.tile, it.w, it.h, it.col, it.row, it.settings.ifEmpty { null }) }, pageNames = grid.pageNames,
                pageRules = (grid.pageRules ?: org.famlogic.core.home.PageRules()).let { pr ->
                    // A rule with nothing to hold on is kept on screen to finish, but is not sent.
                    org.famlogic.core.api.models.HomePageRules(
                        org.famlogic.core.api.models.HomePageRules.Mode.entries.first { m -> m.value == pr.mode },
                        pr.rules.filter { org.famlogic.core.home.PageRulesLogic.isComplete(it) }.map { x ->
                            org.famlogic.core.api.models.HomePageRule(x.page, days = x.days.map { d -> org.famlogic.core.api.models.HomePageRule.Days.entries.first { e -> e.value == d } }.ifEmpty { null }, from = x.from, to = x.to, kind = x.kind)
                        },
                    )
                },
            ),
        ).version
    } catch (e: ClientException) {
        throw when (e.statusCode) {
            409 -> ShellProblem(ApiProblem.message(e), conflict = true)
            401 -> ShellProblem("You were signed out. Sign in again.", signedOut = true)
            else -> ShellProblem(ApiProblem.message(e))
        }
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE, offline = true)
    }

    override suspend fun starters(groupId: String): StarterOffer? = try {
        homeApi.homeStarters(groupId).let { r -> StarterOffer(r.suggested, r.templates.map { t -> Starter(t.id, t.label, t.tiles.map { StarterTile(it.tile, it.propertySize) }) }) }
    } catch (e: Exception) {
        null
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e))
    } catch (e: IOException) {
        throw ShellProblem(UNREACHABLE)
    }

    private companion object {
        const val UNREACHABLE = "Cannot reach the server. Check the connection and try again."
    }
}

/** Something the screens can show a person, in plain words. */
class ShellProblem(message: String, val signedOut: Boolean = false, val conflict: Boolean = false, val offline: Boolean = false, val notFound: Boolean = false) : Exception(message)

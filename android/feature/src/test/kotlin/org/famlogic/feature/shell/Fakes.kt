package org.famlogic.feature.shell

import org.famlogic.core.session.SignInFailed
import java.time.ZoneId
import java.time.ZonedDateTime
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Me
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.session.Joined
import org.famlogic.core.session.SavedHome
import org.famlogic.core.session.ShellBackend
import org.famlogic.core.session.StartState
import org.famlogic.core.session.StarterOffer
import org.famlogic.core.tasks.TasksBackend
import org.famlogic.core.ui.UiMode

/** Made-up people only: the Cedar group. */
val cedarMe = Me(accountId = "acct-1", username = "mira", deviceId = "dev-1")

fun group(
    id: String,
    name: String,
    display: String = "Mira",
    admin: Boolean = false,
    suspended: Boolean = false,
    archived: Boolean = false,
    deletion: GroupMembership.DeletionState = GroupMembership.DeletionState.DeletionNone,
) = GroupMembership(id, name, "m-$id", display, admin, archived, suspended, deletion)

val cedarGroups = listOf(
    group("g1", "Cedar family", admin = true),
    group("g2", "Cedar cousins"),
    group("g3", "Cedar book club", suspended = true),
    group("g4", "Cedar old house", archived = true),
)

/** A time that never changes, so screenshots are the same every run. */
val fixedNow: () -> ZonedDateTime = { ZonedDateTime.of(2026, 12, 21, 18, 5, 0, 0, ZoneId.of("UTC")) }

/** A server that says what the test tells it to. */
class FakeBackend(
    var start: StartState = StartState.NeedsSignIn,
    var groups: List<GroupMembership> = cedarGroups,
    var unread: Map<String, Int> = mapOf("g2" to 3),
    var saved: SavedHome? = null,
    var offer: StarterOffer? = null,
) : ShellBackend {
    override val tasks: TasksBackend = FakeTasks()
    override val people: org.famlogic.core.people.PeopleBackend = FakePeople()
    override val calendar: org.famlogic.core.calendar.CalendarBackend = FakeCalendar()
    val saves = mutableListOf<HomeGrid>()
    val opened = mutableListOf<String>()
    val signIns = mutableListOf<Pair<String, String>>()
    var signInError: Exception? = null

    override suspend fun start() = start
    var kitIsSaved = true
    var kitError: SignInFailed? = null
    val madeKits = mutableListOf<List<String>>()
    val confirmedKits = mutableListOf<Pair<String, String>>()
    override suspend fun kitSaved() = kitIsSaved
    override suspend fun makeKit(accountPassword: String, groupId: String, passphrase: String): String {
        kitError?.let { throw org.famlogic.core.session.ShellProblem(it.message ?: "") }
        madeKits += listOf(accountPassword, groupId, passphrase)
        return "{\"kit\":\"sealed\"}"
    }
    override suspend fun confirmKit(file: String, passphrase: String) {
        kitError?.let { throw org.famlogic.core.session.ShellProblem(it.message ?: "") }
        confirmedKits += file to passphrase
    }
    override suspend fun setup(setupPassword: String, username: String, password: String, groupName: String) = cedarMe
    override suspend fun signIn(username: String, password: String): Me {
        signIns += username to password
        signInError?.let { throw it }
        return cedarMe
    }
    override suspend fun signOut() {}
    var inviteGroup = "Lake cousins"
    var joinSuspended = false
    var inviteError: Exception? = null
    val joins = mutableListOf<List<String>>()
    override suspend fun previewInvitation(token: String): String { inviteError?.let { throw it }; return inviteGroup }
    override suspend fun join(token: String, username: String, password: String, displayName: String): Joined {
        inviteError?.let { throw it }
        joins += listOf("new", token, username, displayName)
        val g = group("g7", inviteGroup, displayName.ifEmpty { username }, suspended = joinSuspended); groups = groups + g
        return Joined(Me(accountId = "acct-2", username = username, deviceId = "dev-2"), g)
    }
    override suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String): Joined {
        inviteError?.let { throw it }
        joins += listOf("existing", token, username, displayName)
        val g = group("g7", inviteGroup, displayName.ifEmpty { username }); groups = groups + g
        return Joined(cedarMe, g)
    }
    override suspend fun accept(token: String, displayName: String): GroupMembership {
        inviteError?.let { throw it }
        joins += listOf("signed-in", token, displayName)
        return group("g7", inviteGroup, displayName).also { groups = groups + it }
    }
    override suspend fun groups() = groups
    override suspend fun unread() = unread
    override suspend fun openGroup(groupId: String) { opened += groupId }
    override suspend fun createGroup(name: String, displayName: String) = group("g9", name, displayName, admin = true)
    override suspend fun home(groupId: String, surface: Surface, mode: UiMode) = saved
    override suspend fun saveHome(groupId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid): Long { saves += grid; return baseVersion + 1 }
    override suspend fun starters(groupId: String) = offer
}

fun twoPageHome(surface: Surface = Surface.Phone) = SavedHome(
    version = 3, managed = false,
    grid = HomeGrid(
        surface.columns, surface.pageRows,
        listOf(
            TileItem("a", "clock", 2, 2, 0, 0),
            TileItem("b", "group.summary", 2, 2, 2, 0),
            TileItem("c", "note", 4, 2, 0, 2),
            TileItem("d", "clock", 1, 1, 0, 6),
        ),
    ),
)

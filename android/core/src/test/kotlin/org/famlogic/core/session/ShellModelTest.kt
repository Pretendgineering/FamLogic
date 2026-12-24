package org.famlogic.core.session

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Me
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ShellModelTest {
    private val me = Me("a1", "mira", "d1")
    private fun g(id: String, suspended: Boolean = false) =
        GroupMembership(id, "Cedar $id", "m$id", "Mira", false, false, suspended, GroupMembership.DeletionState.DeletionNone)

    private class Backend(var groups: List<GroupMembership>, var saved: SavedHome? = null, var homeError: ShellProblem? = null) : ShellBackend {
        override val tasks: org.famlogic.core.tasks.TasksBackend = org.famlogic.core.tasks.NoTasks
        override val calendar: org.famlogic.core.calendar.CalendarBackend = org.famlogic.core.calendar.NoCalendar
        override val people: org.famlogic.core.people.PeopleBackend = org.famlogic.core.people.NoPeople
        override suspend fun previewInvitation(token: String): String = error("not used")
        override suspend fun join(token: String, username: String, password: String, displayName: String): Joined = error("not used")
        override suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String): Joined = error("not used")
        override suspend fun accept(token: String, displayName: String): org.famlogic.core.api.models.GroupMembership = error("not used")
        val opened = mutableListOf<String>()
        override suspend fun start(): StartState = StartState.SignedIn(Me("a1", "mira", "d1"))
        override suspend fun setup(setupPassword: String, username: String, password: String, groupName: String) = Me("a1", username, "d1")
        override suspend fun signIn(username: String, password: String) = Me("a1", username, "d1")
        var strictFails: String? = null
        var ended = 0
        override suspend fun signOut() {}
        override suspend fun signOutStrict() { strictFails?.let { throw ShellProblem(it, offline = true) }; ended++ }
        override suspend fun groups() = groups
        override suspend fun unread() = mapOf("g2" to 4)
        override suspend fun openGroup(groupId: String) { opened += groupId }
        override suspend fun createGroup(name: String, displayName: String) = GroupMembership("new", name, "mn", displayName, true, false, false, GroupMembership.DeletionState.DeletionNone)
        override suspend fun home(groupId: String, surface: Surface, mode: UiMode): SavedHome? { homeError?.let { throw it }; return saved }
        override suspend fun saveHome(groupId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid) = baseVersion + 1
        override suspend fun starters(groupId: String): StarterOffer? = null
    }

    private fun model(b: Backend, settings: InMemoryDeviceSettings = InMemoryDeviceSettings("https://x.example")) =
        ShellModel(settings, { b }, CoroutineScope(Dispatchers.Unconfined))

    @Test fun addressesAreTidied() {
        assertEquals("https://family.example.com", ShellModel.normalise(" family.example.com/ "))
        assertEquals("http://192.168.1.5:8090", ShellModel.normalise("http://192.168.1.5:8090/"))
        assertNull(ShellModel.normalise("   "))
        assertNull(ShellModel.normalise("two words"))
        assertNull(ShellModel.normalise("https://"))
    }

    @Test fun rememberedGroupIsReopenedOnlyWhileUsable() {
        val s = InMemoryDeviceSettings("https://x.example", activeGroupId = "g2")
        val m = model(Backend(listOf(g("g1"), g("g2"))), s)
        m.start()
        assertEquals("g2", m.state.value.activeGroupId)
        // g2 becomes suspended: fall back to the first usable group.
        val m2 = model(Backend(listOf(g("g1"), g("g2", suspended = true))), s)
        m2.start()
        assertEquals("g1", m2.state.value.activeGroupId)
    }

    @Test fun openingAGroupClearsItsCount() {
        val b = Backend(listOf(g("g1"), g("g2")))
        val m = model(b)
        m.start()
        assertEquals(4, m.state.value.unread["g2"])
        m.choose("g2")
        assertEquals(0, m.state.value.unread["g2"])
        assertTrue("g2" in b.opened)
    }

    @Test fun handingATabletOverSignsOutOnlyOnceTheServerHasEndedTheSignIn() {
        val b = Backend(listOf(g("g1")))
        val m = model(b)
        m.start()
        var result: String? = "unset"
        b.strictFails = "Cannot reach the server. Check the connection and try again."
        m.signOutEverywhere { result = it }
        assertEquals("Cannot reach the server. Check the connection and try again.", result)
        assertTrue("still signed in, nothing forgotten", m.state.value.screen is Screen.Main)
        assertEquals(0, b.ended)
        b.strictFails = null
        m.signOutEverywhere { result = it }
        assertNull(result)
        assertEquals(1, b.ended)
        assertEquals(Screen.SignIn, m.state.value.screen)
    }

    @Test fun anUnusableGroupIsNotChosen() {
        val m = model(Backend(listOf(g("g1"), g("g2", suspended = true))))
        m.start()
        m.choose("g2")
        assertEquals("g1", m.state.value.activeGroupId)
    }

    @Test fun homeFallsBackToTheStartingHomeButKeepsASavedBlankOne() {
        val b = Backend(listOf(g("g1")))
        val m = model(b)
        m.start()
        m.loadHome(Surface.Phone, UiMode.Standard)
        val start = m.homeState.value as HomeState.Ready
        assertTrue(!start.saved && start.grid.items.size == 2)
        b.saved = SavedHome(1, false, HomeGrid(4, 6, emptyList()))
        m.home.reset()
        m.loadHome(Surface.Phone, UiMode.Standard)
        val blank = m.homeState.value as HomeState.Ready
        assertTrue(blank.saved && blank.grid.items.isEmpty())
    }

    @Test fun beingSignedOutOnTheServerReturnsToSignIn() {
        val b = Backend(listOf(g("g1")), homeError = ShellProblem("gone", signedOut = true))
        val m = model(b)
        m.start()
        m.loadHome(Surface.Phone, UiMode.Standard)
        assertEquals(Screen.SignIn, m.state.value.screen)
        assertEquals("You were signed out. Sign in again.", m.state.value.error)
    }

    @Test fun changingServerForgetsTheServerAndGroup() = runBlocking {
        val s = InMemoryDeviceSettings("https://x.example", "g1")
        val m = model(Backend(listOf(g("g1"))), s)
        m.changeServer()
        assertNull(s.serverUrl)
        assertNull(s.activeGroupId)
        assertEquals(Screen.NeedsServer, m.state.value.screen)
    }

    @Test fun lookIsRememberedAndBadValuesFallBack() {
        val s = InMemoryDeviceSettings("https://x.example")
        val m = model(Backend(emptyList()), s)
        m.setPrefs(UiPrefs(UiMode.Easy, "ocean"))
        assertEquals(UiPrefs(UiMode.Easy, "ocean"), s.load())
        assertEquals(UiPrefs(), UiPrefs.from("huge", "no-such-theme", "sideways"))
    }
}

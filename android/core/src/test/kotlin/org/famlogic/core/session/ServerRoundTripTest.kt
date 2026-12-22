package org.famlogic.core.session

import kotlinx.coroutines.runBlocking
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.Surface
import org.famlogic.core.api.models.Task
import org.famlogic.core.tasks.DraftItem
import org.famlogic.core.tasks.TaskDraft
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.ui.UiMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

/**
 * The real client code against a real, freshly started server: first-run setup, groups, unread, starters, saving
 * and reading Home, the stale-version refusal, and sign in again. Runs only when FAMLOGIC_E2E_URL and
 * FAMLOGIC_E2E_SETUP_PASSWORD are set (CI starts the server from this commit); otherwise it is skipped.
 */
class ServerRoundTripTest {
    private val url = System.getenv("FAMLOGIC_E2E_URL")
    private val setupPassword = System.getenv("FAMLOGIC_E2E_SETUP_PASSWORD")

    @Test fun setupGroupsHomeAndSignIn() = runBlocking {
        assumeTrue("no test server", url != null && setupPassword != null)
        val store = InMemorySessionStore()
        val b = ApiBackend(url!!, store, deviceName = "Cedar test phone")

        assertEquals(StartState.NeedsSetup, b.start())
        // A wrong setup password is refused in the server's own words.
        val refused = runCatching { b.setup("not the password", "mira", "a long enough password", "Cedar family") }.exceptionOrNull()
        assertTrue(refused is SignInFailed)
        val me = b.setup(setupPassword!!, "mira", "a long enough password", "Cedar family")
        assertEquals("mira", me.username)
        assertNotNull(store.load())

        val groups = b.groups()
        assertEquals(listOf("Cedar family"), groups.map { it.groupName })
        assertTrue(groups.single().isGroupAdmin && GroupRules.usable(groups.single()))
        val gid = groups.single().groupId
        b.openGroup(gid)
        assertEquals(0, b.unread()[gid] ?: 0)

        val second = b.createGroup("Cedar cousins", "Mira")
        assertEquals(2, b.groups().size)
        assertEquals("Cedar cousins", second.groupName)

        // No saved Home yet: none comes back, and starter templates are offered.
        assertNull(b.home(gid, Surface.Phone, UiMode.Standard))
        val offer = b.starters(gid)
        assertNotNull(offer)
        assertTrue(offer!!.templates.any { it.id == offer.suggested })

        // Place a starter with the shared engine and save it; the server accepts it and reads it back the same.
        val starter = offer.templates.first { it.tiles.isNotEmpty() }
        val grid = HomeEditor.placeStarter(Surface.Phone.columns, Surface.Phone.pageRows, starter.tiles)
        val v1 = b.saveHome(gid, Surface.Phone, UiMode.Standard, 0, grid)
        val back = b.home(gid, Surface.Phone, UiMode.Standard)!!
        assertEquals(v1, back.version)
        assertEquals(grid.items.sortedBy { it.id }, back.grid.items.sortedBy { it.id })

        // A blank Home is kept as blank, not as "none".
        b.saveHome(gid, Surface.Phone, UiMode.Standard, v1, HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, emptyList()))
        assertTrue(b.home(gid, Surface.Phone, UiMode.Standard)!!.grid.items.isEmpty())

        // Saving on a stale version is a conflict, which the editor turns into a reload.
        val stale = runCatching { b.saveHome(gid, Surface.Phone, UiMode.Standard, v1, grid) }.exceptionOrNull()
        assertTrue(stale is ShellProblem && stale.conflict)

        // Other surfaces and viewing modes are separate Homes.
        assertNull(b.home(gid, Surface.Tablet, UiMode.Standard))
        assertNull(b.home(gid, Surface.Phone, UiMode.Easy))

        // Tasks: make, tick, change, list per tab, delete.
        val t = b.tasks
        val made = t.create(gid, TaskDraft(title = "  Book the dentist ", priority = Task.Priority.high, due = TaskTime.toServer("2026-12-23 09:00")!!))
        assertEquals("Book the dentist", made.title)
        val list = t.create(gid, TaskDraft(title = "Pack for the lake", items = listOf(DraftItem(null, "Towels", false), DraftItem(null, "Sunscreen", false))))
        assertEquals(2, list.items.size)
        assertEquals(listOf("Book the dentist"), t.list(gid, TaskTab.Tasks).map { it.title })
        assertEquals(listOf("Pack for the lake"), t.list(gid, TaskTab.Checklists).map { it.title })
        assertTrue(t.members(gid).any { it.isGroupAdmin })
        val done = t.setDone(gid, made, true)
        assertEquals(Task.Status.done, done.status)
        val ticked = t.setItem(gid, list, list.items.first().id, true)
        assertTrue(ticked.items.first().done)
        val changed = t.edit(gid, done, TaskDraft.of(done).copy(notes = "Ask about the cleaning"))
        assertEquals("Ask about the cleaning", changed.notes)
        t.delete(gid, made.id)
        assertTrue(t.list(gid, TaskTab.Tasks).isEmpty())

        // Sign out, then sign in again; a wrong password is refused in plain words.
        b.signOut()
        assertEquals(StartState.NeedsSignIn, b.start())
        val wrong = runCatching { b.signIn("mira", "wrong password here") }.exceptionOrNull()
        assertEquals("That username or password is not right.", wrong?.message)
        assertEquals("mira", b.signIn("mira", "a long enough password").username)
        assertTrue(b.start() is StartState.SignedIn)
    }
}

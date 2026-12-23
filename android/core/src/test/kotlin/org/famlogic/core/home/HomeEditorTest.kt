package org.famlogic.core.home

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Me
import org.famlogic.core.session.SavedHome
import org.famlogic.core.session.ShellBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.session.StartState
import org.famlogic.core.session.Starter
import org.famlogic.core.session.StarterOffer
import org.famlogic.core.session.StarterTile
import org.famlogic.core.ui.UiMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeEditorTest {
    private class Backend(var saved: SavedHome? = null, var offer: StarterOffer? = null) : ShellBackend {
        override val tasks: org.famlogic.core.tasks.TasksBackend = org.famlogic.core.tasks.NoTasks
        override val calendar: org.famlogic.core.calendar.CalendarBackend = org.famlogic.core.calendar.NoCalendar
        override val people: org.famlogic.core.people.PeopleBackend = org.famlogic.core.people.NoPeople
        override suspend fun previewInvitation(token: String): String = error("not used")
        override suspend fun join(token: String, username: String, password: String, displayName: String): org.famlogic.core.session.Joined = error("not used")
        override suspend fun signInAndAccept(token: String, username: String, password: String, displayName: String): org.famlogic.core.session.Joined = error("not used")
        override suspend fun accept(token: String, displayName: String): org.famlogic.core.api.models.GroupMembership = error("not used")
        val saves = mutableListOf<Pair<Long, HomeGrid>>()
        var saveError: ShellProblem? = null
        override suspend fun start(): StartState = StartState.NeedsSignIn
        override suspend fun setup(setupPassword: String, username: String, password: String, groupName: String) = Me("a", username, "d")
        override suspend fun signIn(username: String, password: String) = Me("a", username, "d")
        override suspend fun signOut() {}
        override suspend fun groups(): List<GroupMembership> = emptyList()
        override suspend fun unread(): Map<String, Int> = emptyMap()
        override suspend fun openGroup(groupId: String) {}
        override suspend fun createGroup(name: String, displayName: String) = error("unused")
        override suspend fun home(groupId: String, surface: Surface, mode: UiMode) = saved
        override suspend fun saveHome(groupId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid): Long {
            saveError?.let { saveError = null; throw it }
            saves += baseVersion to grid
            return baseVersion + 1
        }
        override suspend fun starters(groupId: String) = offer
        var dayKinds = org.famlogic.core.session.DayKindsToday()
        override suspend fun dayKindsToday(groupId: String, today: String) = dayKinds
    }

    private val two = HomeGrid(4, 6, listOf(TileItem("a", "clock", 2, 1, 0, 0), TileItem("b", "group.summary", 2, 1, 2, 0)))

    private fun editor(b: Backend) = HomeEditor({ b }, CoroutineScope(Dispatchers.Unconfined), saveDelayMs = 0)
    private fun HomeEditor.ready() = state.value as HomeState.Ready

    @Test fun savedHomeLoadsAndBlankIsKept() {
        val b = Backend(SavedHome(7, false, HomeGrid(4, 6, emptyList())))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        assertTrue(e.ready().saved && e.ready().grid.items.isEmpty())
    }

    @Test fun noSavedHomeOffersStartersAndPreviewsThem() {
        val offer = StarterOffer("minimal", listOf(
            Starter("minimal", "Minimal", listOf(StarterTile("clock", "2x1"))),
            Starter("blank", "Blank", emptyList()),
        ))
        val e = editor(Backend(offer = offer))
        e.load("g", Surface.Phone, UiMode.Standard)
        assertTrue(e.ready().choosing)
        assertEquals(1, e.ready().shown.items.size)
        e.chooseStarter("blank")
        assertEquals(0, e.ready().shown.items.size)
        e.useStarter()
        assertTrue(e.ready().saved && !e.ready().choosing)
    }

    @Test fun usingAStarterSavesIt() {
        val b = Backend(offer = StarterOffer("minimal", listOf(Starter("minimal", "Minimal", listOf(StarterTile("clock", "2x1"))))))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.useStarter()
        assertEquals(1, b.saves.size)
        assertEquals(0L, b.saves.single().first)
        assertEquals("clock", b.saves.single().second.items.single().tile)
    }

    @Test fun settingsSetElsewhereSurviveMovingAndCanBeChangedHere() {
        val src = mapOf<String, Any>("mode" to "groups", "groups" to listOf("g1"))
        val grid = HomeGrid(4, 6, listOf(TileItem("a", "clock", 2, 1, 0, 0, mapOf("hour24" to true)), TileItem("t", "tasks.mine", 2, 2, 0, 1, mapOf("source" to src))))
        val b = Backend(SavedHome(2, false, grid))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.nudge("t", 2, 0)
        // Moving keeps every setting, including ones this client has no screen for.
        assertEquals(mapOf("source" to src), b.saves.last().second.items.first { it.id == "t" }.settings)
        e.setSetting("a", "hour24", false)
        assertEquals(mapOf("hour24" to false), b.saves.last().second.items.first { it.id == "a" }.settings)
        assertEquals("Clock changed.", e.ready().announce)
        // Back to the default removes the key, and leaves the other tiles alone.
        e.setSetting("a", "hour24", null)
        assertEquals(emptyMap<String, Any>(), b.saves.last().second.items.first { it.id == "a" }.settings)
        assertEquals(mapOf("source" to src), b.saves.last().second.items.first { it.id == "t" }.settings)
    }

    @Test fun movingSavesWithTheRightVersionAndUndoRestoresExactly() {
        val b = Backend(SavedHome(3, false, two))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.nudge("a", 0, 1)
        assertEquals(3L, b.saves.last().first)
        assertEquals(1, e.ready().grid.items.first { it.id == "a" }.row)
        assertEquals("Clock moved to column 1, row 2, page 1.", e.ready().announce)
        e.undo()
        assertEquals(two, e.ready().grid)
        assertEquals(4L, b.saves.last().first)
    }

    @Test fun aDragPreviewChangesNothingUntilDropped() {
        val b = Backend(SavedHome(1, false, two))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.previewMove("a", 2, 3)
        assertNotNull(e.ready().preview)
        assertEquals(two, e.ready().grid)
        assertTrue(b.saves.isEmpty())
        e.drop("a", 2, 3)
        assertNull(e.ready().preview)
        assertEquals(1, b.saves.size)
    }

    @Test fun aManagedHomeCannotBeArranged() {
        val e = editor(Backend(SavedHome(1, true, two)))
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        assertFalse(e.ready().arranging)
    }

    @Test fun anAddThatDoesNotFitSaysSo() {
        val full = HomeGrid(1, 1, listOf(TileItem("a", "clock", 1, 1, 0, 0)))
        val e = editor(Backend(SavedHome(1, false, full)))
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.add("clock", "2x1")
        assertEquals("There is no room for that tile.", e.ready().notice?.text)
    }

    @Test fun aChangeMadeElsewhereReloadsAndSaysSo() {
        val b = Backend(SavedHome(1, false, two))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        b.saveError = ShellProblem("stale", conflict = true)
        b.saved = SavedHome(2, false, two.copy(items = two.items.take(1)))
        e.nudge("a", 0, 1)
        assertEquals(1, e.ready().grid.items.size)
        assertTrue(e.ready().notice!!.error)
        assertTrue(e.ready().notice!!.text.contains("changed somewhere else"))
    }

    @Test fun offlineKeepsTheChangeOnScreenAndSendsItWhenBack() {
        val b = Backend(SavedHome(1, false, two))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        b.saveError = ShellProblem("offline", offline = true)
        e.nudge("a", 0, 1)
        assertTrue(b.saves.isEmpty())
        assertEquals(1, e.ready().grid.items.first { it.id == "a" }.row)
        assertFalse(e.ready().notice!!.error)
        e.retry()
        assertEquals(1, b.saves.size)
        assertNull(e.ready().notice)
    }

    @Test fun compactAndRemove() {
        val b = Backend(SavedHome(1, false, HomeGrid(4, 6, listOf(TileItem("a", "clock", 1, 1, 0, 3)))))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.compact()
        assertEquals(0, e.ready().grid.items.single().row)
        e.compact()
        assertEquals("Already packed.", e.ready().announce)
        e.remove("a")
        assertTrue(e.ready().grid.items.isEmpty())
        assertEquals(2, b.saves.size)
    }

    private val three = HomeGrid(4, 2, listOf(TileItem("a", "clock", 2, 1, 0, 0), TileItem("b", "group.summary", 2, 1, 2, 2), TileItem("c", "clock", 2, 1, 0, 4)))
    private val monday = java.time.LocalDateTime.of(2026, 12, 21, 7, 0)

    @Test fun `rules open the chosen page on their own when set to automatic`() {
        val rules = PageRules("automatic", listOf(PageRule(1, listOf("mon"), "06:30", "08:30")))
        val e = editor(Backend(SavedHome(3, false, three.copy(pageRules = rules))))
        e.load("g", Surface.Phone, UiMode.Standard)
        e.applyRules(monday)
        assertEquals(1, e.ready().goTo)
        assertNull(e.ready().suggestion)
        e.wentTo()
        assertNull(e.ready().goTo)
    }

    @Test fun `suggest only offers the page, and not now drops it`() {
        val rules = PageRules("suggest", listOf(PageRule(2, listOf("mon"))))
        val e = editor(Backend(SavedHome(3, false, three.copy(pageRules = rules))))
        e.load("g", Surface.Phone, UiMode.Standard)
        e.applyRules(monday)
        assertEquals(2, e.ready().suggestion)
        assertNull(e.ready().goTo)
        e.dismissSuggestion()
        assertNull(e.ready().suggestion)
        e.applyRules(monday)
        e.acceptSuggestion()
        assertEquals(2, e.ready().goTo)
    }

    @Test fun `rules never apply while arranging and never move a tile`() {
        val rules = PageRules("automatic", listOf(PageRule(1, listOf("mon"))))
        val b = Backend(SavedHome(3, false, three.copy(pageRules = rules)))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.arrange(true)
        e.applyRules(monday)
        assertNull(e.ready().goTo)
        assertEquals(three.items, e.ready().grid.items)
    }

    @Test fun `a rule that names a kind of day waits for the day's kind`() {
        val rules = PageRules("automatic", listOf(PageRule(1, kind = "k_holiday")))
        val b = Backend(SavedHome(3, false, three.copy(pageRules = rules)))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.applyRules(monday)
        assertNull(e.ready().goTo)
        b.dayKinds = org.famlogic.core.session.DayKindsToday(listOf("k_holiday" to "Holiday"), "k_holiday")
        e.applyRules(monday)
        assertEquals(1, e.ready().goTo)
    }

    @Test fun `changing the rules saves them with the layout, and off with none removes them`() {
        val b = Backend(SavedHome(3, false, three))
        val e = editor(b)
        e.load("g", Surface.Phone, UiMode.Standard)
        e.setRules(PageRules("suggest", listOf(PageRule(1, listOf("sat")))))
        assertEquals("suggest", b.saves.last().second.pageRules?.mode)
        assertEquals(three.items, b.saves.last().second.items)
        e.setRules(PageRules("off"))
        assertNull(e.ready().grid.pageRules)
    }
}

package org.famlogic.core.launcher

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlacementTest {
    private val apps = listOf(AppInfo("games", "Games"), AppInfo("reader", "Reader"), AppInfo("dialer", "Phone"), AppInfo("video", "Video"))
    private val open = { id: String -> Decision(id, allowed = true) }
    private val policy = Policy(apps = listOf(
        AppRule("reader", place = "home"),
        AppRule("games", access = Access.BLOCKED, place = "hidden"),
        AppRule("dialer", place = "hidden"),
        AppRule("video", place = "drawer"),
    ))
    private val essential = { id: String -> id == "dialer" }

    @Test fun aGrownUpsHiddenAppsLeaveTheListButNeverAnEssentialOne() {
        val eff = Placement.over(DrawerPrefs(), policy, essential)
        val shown = Drawer.entries(apps, eff, open, "launch").map { it.app.id }
        assertFalse("games" in shown)
        assertTrue("dialer" in shown)
    }

    @Test fun appsOnHomeComeFirstAmongFavouritesAndStayEvenIfThePersonUnpinned() {
        val mine = DrawerPrefs(favourites = listOf("video"))
        assertEquals(listOf("reader", "video"), Placement.over(mine, policy, essential).favourites)
        assertEquals(listOf("reader"), Placement.over(DrawerPrefs(), policy, essential).favourites)
    }

    @Test fun placementIsLaidOverThePersonsChoicesAndNeverSavedIntoThem() {
        val mine = DrawerPrefs(hidden = setOf("video"), favourites = listOf("games"))
        val eff = Placement.over(mine, policy, essential)
        assertEquals(setOf("video", "games"), eff.hidden)
        assertEquals(setOf("video"), mine.hidden)
        assertEquals(listOf("games"), mine.favourites)
        // With no policy the person's own arrangement is exactly as it was.
        assertEquals(mine, Placement.over(mine, null, essential))
    }

    @Test fun anAppHiddenByAGrownUpIsNotAlsoOnHome() {
        val both = Policy(apps = listOf(AppRule("reader", place = "hidden"), AppRule("reader2", place = "home")))
        assertEquals(listOf("reader2"), Placement.over(DrawerPrefs(), both) { false }.favourites)
    }
}

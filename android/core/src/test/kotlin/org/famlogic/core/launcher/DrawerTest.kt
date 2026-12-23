package org.famlogic.core.launcher

import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DrawerTest {
    private val apps = listOf(AppInfo("games", "Games"), AppInfo("chat", "Chat"), AppInfo("camera", "Camera"), AppInfo("browser", "Browser"), AppInfo("homework", "Homework Helper"))
    private val open = { id: String -> Decision(id, allowed = true) }
    private val policy = Policy(apps = listOf(AppRule("browser", access = Access.BLOCKED)))
    private val at = Instant.parse("2026-12-26T10:00:00Z")
    private fun decide(id: String) = AccessRules.decide(policy, id, Inputs(at, ZoneId.of("UTC")))

    @Test fun hiddenAppsLeaveTheListAndSearch() {
        val prefs = DrawerPrefs(hidden = setOf("camera"))
        assertFalse(Drawer.entries(apps, prefs, open, "launch").any { it.app.id == "camera" })
        assertTrue(Drawer.entries(apps, prefs, open, "launch", "cam").isEmpty())
    }

    @Test fun aClosedAppStaysVisibleButLockedWithItsReason() {
        val e = Drawer.entries(apps, DrawerPrefs(), ::decide, "launch").first { it.app.id == "browser" }
        assertTrue(e.locked)
        assertEquals("A grown-up has turned this app off.", e.reason)
    }

    @Test fun aDeviceThatCanOnlyHideShortcutsHidesClosedApps() {
        assertFalse(Drawer.entries(apps, DrawerPrefs(), ::decide, "hide").any { it.app.id == "browser" })
    }

    @Test fun searchFindsEveryDoorTheSameLockedState() {
        val found = Drawer.entries(apps, DrawerPrefs(), ::decide, "launch", "brow").single()
        assertTrue(found.locked)
    }

    @Test fun searchRanksWordStartsBeforeInnerMatches() {
        val list = Drawer.entries(apps, DrawerPrefs(), open, "launch", "ho").map { it.app.id }
        assertEquals(listOf("homework"), list)
        val inner = Drawer.entries(listOf(AppInfo("a", "Photos"), AppInfo("b", "Hotel")), DrawerPrefs(), open, "launch", "ho").map { it.app.id }
        assertEquals(listOf("b", "a"), inner)
    }

    @Test fun ownNamesOrderFavouritesAndRecents() {
        var p = Drawer.rename(DrawerPrefs(), "games", "Fun")
        p = Drawer.toggleFavourite(p, "chat")
        p = Drawer.opened(Drawer.opened(p, "camera"), "chat")
        assertEquals("Fun", Drawer.entries(apps, p, open, "launch").first { it.app.id == "games" }.app.label)
        assertEquals(listOf("chat"), Drawer.favourites(apps, p, open).map { it.app.id })
        assertEquals(listOf("chat", "camera"), Drawer.recents(apps, p, open).map { it.app.id })
        p = Drawer.move(p, apps.map { it.id }, "homework", "games")
        assertEquals("homework", Drawer.entries(apps, p, open, "launch").first().app.id)
    }

    @Test fun foldersGiveTheSameAnswerAsTheList() {
        var p = Drawer.newFolder(DrawerPrefs(), "f1", "Play")
        p = Drawer.addToFolder(p, "f1", "browser")
        val inFolder = Drawer.folder(p.folders.single(), apps, p, ::decide).single()
        assertTrue("a folder cannot open what the list cannot", inFolder.locked)
    }

    @Test fun theModelAsksOneGateForEveryDoorAndWorksOffline() {
        val store = MemoryLauncherStore()
        val snap = Snapshot(
            "g", "d", "Casey tablet", true, "UTC", "launch", policy, 1, Facts(), emptyList(), emptyMap(), 0, at,
        )
        store.save(snap)
        store.choose("g", "d")
        val model = LauncherModel({ null }, store, CoroutineScope(Dispatchers.Unconfined), { at })
        model.refresh(apps)
        assertFalse("blocked from the held rules with no server", model.gate("browser").allowed)
        assertTrue(model.gate("games").allowed)
        assertTrue(model.gate("org.famlogic.v1.launcher.foss.dev").allowed)
        assertTrue(model.state.value.stale)
    }

    @Test fun anUnmanagedDeviceIsNeverRestricted() {
        val store = MemoryLauncherStore()
        store.save(Snapshot("g", "d", "Robin phone", false, "UTC", "launch", policy, 1, Facts(), emptyList(), emptyMap(), 0, at))
        store.choose("g", "d")
        val model = LauncherModel({ null }, store, CoroutineScope(Dispatchers.Unconfined), { at })
        assertTrue(model.gate("browser").allowed)
    }

    @Test fun minutesCountedHereTightenAnAllowanceWithoutDoubleCounting() {
        val p = Policy(dailyMinutes = 30)
        val store = MemoryLauncherStore()
        store.save(Snapshot("g", "d", "Casey tablet", true, "UTC", "launch", p, 1, Facts(), emptyList(), mapOf("games" to 20), 20, at))
        store.choose("g", "d")
        val model = LauncherModel({ null }, store, CoroutineScope(Dispatchers.Unconfined), { at })
        model.refresh(apps)
        assertEquals(10, model.gate("games").remainingMinutes)
        model.used("games", 15) // this device counted 15 today; the server's 20 stays the larger
        assertEquals(10, model.gate("games").remainingMinutes)
        model.used("games", 10) // 25 now
        assertEquals(5, model.gate("games").remainingMinutes)
        model.used("games", 10) // 35
        assertFalse(model.gate("games").allowed)
    }
}

class FolderTileTest {
    private val apps = listOf(AppInfo("games", "Games"), AppInfo("chat", "Chat"), AppInfo("browser", "Browser"))
    private val policy = Policy(apps = listOf(AppRule("browser", access = Access.BLOCKED)))
    private fun decide(id: String) = AccessRules.decide(policy, id, Inputs(Instant.parse("2026-12-26T10:00:00Z"), ZoneId.of("UTC")))

    @Test fun theSettingKeepsOrderAndDropsRepeatsAndBlanks() {
        assertEquals(listOf("chat", "games"), FolderTile.ids(" chat, ,games,chat"))
        assertEquals(emptyList<String>(), FolderTile.ids(null))
    }

    @Test fun toggleAddsAtTheEndOrTakesOut() {
        assertEquals("chat,games", FolderTile.toggle("chat", "games"))
        assertEquals("games", FolderTile.toggle("chat,games", "chat"))
    }

    @Test fun anEmptyNameIsFolder() {
        assertEquals("Folder", FolderTile.name("  "))
        assertEquals("Play", FolderTile.name("Play"))
    }

    @Test fun uninstalledAndHiddenAppsLeaveTheFolder() {
        val e = FolderTile.entries("games,gone,chat", apps, DrawerPrefs(hidden = setOf("chat")), ::decide, "launch")
        assertEquals(listOf("games"), e.map { it.app.id })
    }

    @Test fun aClosedAppStaysClosedInsideAFolderAndHidesWhereOnlyHidingIsPossible() {
        val inFolder = FolderTile.entries("browser,games", apps, DrawerPrefs(), ::decide, "launch")
        assertTrue(inFolder.first { it.app.id == "browser" }.locked)
        assertEquals(listOf("games"), FolderTile.entries("browser,games", apps, DrawerPrefs(), ::decide, "hide").map { it.app.id })
    }
}

package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LauncherModesTest {
    @Test fun tvSuggestsTv() {
        assertEquals(LauncherMode.Tv, LauncherMode.suggest(isTv = true, hasTouch = false, smallestWidthDp = 540))
        // A TV with a touch panel is still a TV.
        assertEquals(LauncherMode.Tv, LauncherMode.suggest(isTv = true, hasTouch = true, smallestWidthDp = 900))
    }

    @Test fun tabletAsks() {
        assertEquals(LauncherMode.Tablet, LauncherMode.suggest(false, true, 600))
        assertTrue(LauncherMode.isTablet(false, true, 800))
        assertEquals(LauncherMode.Tablet, LauncherMode.offered(LauncherMode.Tablet).first())
        assertTrue(LauncherMode.Display in LauncherMode.offered(LauncherMode.Tablet).take(3))
        assertTrue(LauncherMode.Kids in LauncherMode.offered(LauncherMode.Tablet).take(3))
    }

    @Test fun phonesAndKeyDevices() {
        assertEquals(LauncherMode.Phone, LauncherMode.suggest(false, true, 411))
        assertFalse(LauncherMode.isTablet(false, true, 411))
        assertEquals(LauncherMode.Phone, LauncherMode.suggest(false, false, 700)) // keys only, not a TV
    }

    @Test fun everyModeOfferedOnce() {
        for (m in LauncherMode.entries) assertEquals(LauncherMode.entries.toSet(), LauncherMode.offered(m).toSet())
        for (m in LauncherMode.entries) assertEquals(m, LauncherMode.of(m.id))
        assertNull(LauncherMode.of("fire"))
    }

    @Test fun personModesAreReadyAndArePeople() {
        for (m in LauncherMode.entries) assertTrue("${m.id} can be chosen", m.ready)
        assertFalse(LauncherMode.Phone.display)
        assertFalse(LauncherMode.Tablet.display)
        assertTrue(LauncherMode.Kids.display && LauncherMode.Tv.display && LauncherMode.Display.display)
    }

    @Test fun appTilesNameTheirPackage() {
        val id = LauncherPerson.PREFIX + "org.example.notes"
        assertTrue(LauncherPerson.isAppTile(id))
        assertEquals("org.example.notes", LauncherPerson.pkg(id))
        assertFalse(LauncherPerson.isAppTile("checklist.abc"))
        // A tile id with a package survives the layout's "id:size" encoding.
        val t = HomeTile(id, "2x1")
        assertEquals(t, parseTiles(listOf(t.encode())).single())
    }
}

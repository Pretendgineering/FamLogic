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

    @Test fun aTabletIsAskedAboutNotGuessed() {
        assertNull(LauncherMode.suggest(false, true, 600))
        assertEquals(listOf(LauncherMode.Kids, LauncherMode.Display, LauncherMode.Tv), LauncherMode.offered(null).take(3))
    }

    @Test fun phonesAndKeyDevices() {
        assertEquals(LauncherMode.Phone, LauncherMode.suggest(false, true, 411))
        assertEquals(LauncherMode.Phone, LauncherMode.suggest(false, false, 700)) // keys only, not a TV
    }

    @Test fun everyModeOfferedOnce() {
        for (m in LauncherMode.entries + null) {
            assertEquals(LauncherMode.entries.size, LauncherMode.offered(m).size)
            assertEquals(LauncherMode.entries.toSet(), LauncherMode.offered(m).toSet())
            if (m != null) assertEquals(m, LauncherMode.offered(m).first())
        }
        for (m in LauncherMode.entries) assertEquals(m, LauncherMode.of(m.id))
        assertNull(LauncherMode.of("fire"))
    }

    @Test fun onlyATvStaysWide() {
        for (m in LauncherMode.entries) assertEquals(m.id, m != LauncherMode.Tv, LauncherMode.turns(m, isTv = false))
        // Before anyone has chosen, by what the device is.
        assertTrue(LauncherMode.turns(null, isTv = false))
        assertFalse(LauncherMode.turns(null, isTv = true))
    }

    @Test fun sharedDevicesAndPeople() {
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

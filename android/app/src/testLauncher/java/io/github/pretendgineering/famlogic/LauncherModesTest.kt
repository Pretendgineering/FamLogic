package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LauncherModesTest {
    @Test fun onlyATvIsSuggested() {
        assertEquals(LauncherMode.Tv, LauncherMode.suggest(isTv = true))
        assertNull(LauncherMode.suggest(isTv = false))
    }

    @Test fun everyModeOfferedOnceTheSuggestedFirst() {
        assertEquals(listOf(LauncherMode.Kids, LauncherMode.Display, LauncherMode.Tv), LauncherMode.offered(null))
        for (m in LauncherMode.entries) {
            assertEquals(m, LauncherMode.offered(m).first())
            assertEquals(LauncherMode.entries.size, LauncherMode.offered(m).size)
            assertEquals(LauncherMode.entries.toSet(), LauncherMode.offered(m).toSet())
            assertEquals(m, LauncherMode.of(m.id))
        }
        assertNull(LauncherMode.of("phone"))
    }

    @Test fun onlyATvStaysWide() {
        for (m in LauncherMode.entries) assertEquals(m.id, m != LauncherMode.Tv, LauncherMode.turns(m, isTv = false))
        // Before anyone has chosen, by what the device is.
        assertTrue(LauncherMode.turns(null, isTv = false))
        assertFalse(LauncherMode.turns(null, isTv = true))
    }
}

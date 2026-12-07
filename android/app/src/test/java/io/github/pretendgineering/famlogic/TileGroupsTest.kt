package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Test

/** The tile drawer goes module by module: each module's tiles together, glance tiles after,
 *  coming-soon ones last; every tile belongs to some group. */
class TileGroupsTest {
    @Test fun byModule() {
        val got = TileGroups.order(listOf("weather", "fuel", "todos", "map", "progress", "chores", "maintenance", "outings", "homestead", "today"))
        assertEquals(listOf("map", "chores", "todos", "today", "maintenance", "homestead", "fuel", "progress", "weather", "outings"), got)
    }

    @Test fun everyTileHasAGroup() {
        ALL_TILES.forEach { assert(TileGroups.groupOf(it).isNotEmpty()) }
        assertEquals("Tools", TileGroups.groupOf("meetings"))
        assertEquals("Glance", TileGroups.groupOf("clock"))
        assertEquals("Coming", TileGroups.groupOf("pets"))
    }

    @Test fun chatShortcutsSitWithChat() =
        assertEquals(listOf("chat", "convo:abc", "calendar"), TileGroups.order(listOf("calendar", "convo:abc", "chat")))
}

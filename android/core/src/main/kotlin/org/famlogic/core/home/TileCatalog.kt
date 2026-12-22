// Generated from contracts/tiles.yaml. Do not edit.
package org.famlogic.core.home

/** [sizes] are columns x rows, such as "2x1", largest last as in the catalog. */
data class TileInfo(val id: String, val label: String, val empty: String, val sizes: List<String>)

object TileCatalog {
    val tiles: List<TileInfo> = listOf(
        TileInfo("clock", "Clock", "Shows the time on this device", listOf("1x1", "2x1", "2x2")),
        TileInfo("group.summary", "This group", "You are not in a usable group yet", listOf("2x1", "2x2")),
        TileInfo("tasks.mine", "My tasks", "Nothing to do right now", listOf("2x1", "2x2", "4x2")),
        TileInfo("calendar", "Upcoming events", "No events coming up", listOf("2x1", "2x2", "4x2")),
        TileInfo("chores", "My chores", "No chores to do right now", listOf("2x1", "2x2", "4x2")),
        TileInfo("rewards", "My stars", "No stars yet", listOf("2x1", "2x2")),
        TileInfo("meals", "Meals today", "Nothing planned for today", listOf("2x1", "2x2")),
        TileInfo("routines", "My routines", "No routines for you", listOf("2x1", "2x2")),
        TileInfo("checklists", "Checklists", "No open checklists", listOf("2x1", "2x2")),
        TileInfo("shopping", "Shopping list", "Nothing to buy", listOf("2x2", "4x2")),
        TileInfo("server.health", "This server", "The server's state is not available right now", listOf("2x1", "2x2")),
        TileInfo("board", "Bulletin Board", "No notices right now", listOf("2x2", "4x2")),
        TileInfo("feed", "Family Feed", "No posts yet", listOf("2x2", "4x2")),
        TileInfo("note", "Note", "Tap to write a note", listOf("2x1", "2x2", "4x2"))
    )

    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }
}

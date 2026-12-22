// Generated from contracts/tiles.yaml. Do not edit.
package org.famlogic.core.home

/** One setting a tile instance may carry: [type] is string, boolean, integer or choice; [options] pair a stored value with its label. */
data class TileSetting(val key: String, val label: String, val type: String, val default: String, val options: List<Pair<String, String>> = emptyList())

/** [sizes] are columns x rows, such as "2x1", largest last as in the catalog. [source] says the tile offers the Data source setting. */
data class TileInfo(val id: String, val label: String, val empty: String, val sizes: List<String>, val settings: List<TileSetting> = emptyList(), val source: Boolean = false)

object TileCatalog {
    val tiles: List<TileInfo> = listOf(
        TileInfo("clock", "Clock", "Shows the time on this device", listOf("1x1", "2x1", "2x2"), listOf(TileSetting("hour24", "24-hour time", "boolean", "false"))),
        TileInfo("group.summary", "This group", "You are not in a usable group yet", listOf("2x1", "2x2")),
        TileInfo("tasks.mine", "My tasks", "Nothing to do right now", listOf("2x1", "2x2", "4x2"), source = true),
        TileInfo("calendar", "Upcoming events", "No events coming up", listOf("2x1", "2x2", "4x2"), listOf(TileSetting("days", "Look ahead", "choice", "14", listOf("7" to "A week", "14" to "Two weeks", "30" to "A month"))), source = true),
        TileInfo("chores", "My chores", "No chores to do right now", listOf("2x1", "2x2", "4x2"), source = true),
        TileInfo("rewards", "My stars", "No stars yet", listOf("2x1", "2x2"), source = true),
        TileInfo("meals", "Meals today", "Nothing planned for today", listOf("2x1", "2x2")),
        TileInfo("routines", "My routines", "No routines for you", listOf("2x1", "2x2"), source = true),
        TileInfo("checklists", "Checklists", "No open checklists", listOf("2x1", "2x2"), source = true),
        TileInfo("shopping", "Shopping list", "Nothing to buy", listOf("2x2", "4x2"), listOf(TileSetting("list", "Checklist", "string", ""))),
        TileInfo("maintenance", "Maintenance due", "Nothing due", listOf("2x1", "2x2"), source = true),
        TileInfo("family_members", "Family members", "No one to show", listOf("2x1", "2x2", "4x2"), source = true),
        TileInfo("wake_up_clock", "Wake Up Clock", "No wake-up schedule", listOf("2x1", "2x2")),
        TileInfo("server.health", "This server", "The server's state is not available right now", listOf("2x1", "2x2")),
        TileInfo("board", "Bulletin Board", "No notices right now", listOf("2x2", "4x2"), listOf(TileSetting("board", "Board", "string", "")), source = true),
        TileInfo("feed", "Family Feed", "No posts yet", listOf("2x2", "4x2"), source = true),
        TileInfo("note", "Note", "Tap to write a note", listOf("2x1", "2x2", "4x2"), listOf(TileSetting("text", "Note text", "string", "")))
    )

    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }
}

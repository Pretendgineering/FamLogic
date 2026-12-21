// Generated from contracts/tiles.yaml. Do not edit.
package org.famlogic.core.home

data class TileInfo(val id: String, val label: String, val empty: String)

object TileCatalog {
    val tiles: List<TileInfo> = listOf(
        TileInfo("clock", "Clock", "Shows the time on this device"),
        TileInfo("group.summary", "This group", "You are not in a usable group yet"),
        TileInfo("tasks.mine", "My tasks", "Nothing to do right now"),
        TileInfo("note", "Note", "Tap to write a note")
    )

    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }
}

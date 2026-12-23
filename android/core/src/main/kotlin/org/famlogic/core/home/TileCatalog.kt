// Generated from contracts/tiles.yaml. Do not edit.
package org.famlogic.core.home

/** One setting a tile instance may carry: [type] is string, boolean, integer or choice; [options] pair a stored value with its label. */
data class TileSetting(val key: String, val label: String, val type: String, val default: String, val options: List<Pair<String, String>> = emptyList())

/** [sizes] are columns x rows, such as "2x1", largest last as in the catalog. [source] says the tile offers the Data source setting. [essential] says, per size, what the tile shows there. */
data class TileInfo(val id: String, val label: String, val empty: String, val sizes: List<String>, val settings: List<TileSetting> = emptyList(), val source: Boolean = false, val essential: Map<String, String> = emptyMap())

object TileCatalog {
    val tiles: List<TileInfo> = listOf(
        TileInfo("clock", "Clock", "Shows the time on this device", listOf("1x1", "2x1", "2x2"), listOf(TileSetting("hour24", "24-hour time", "boolean", "false")), essential = mapOf("1x1" to "The time", "2x1" to "The time and the date", "2x2" to "The time, the date and the day of the week")),
        TileInfo("group.summary", "This group", "You are not in a usable group yet", listOf("2x1", "2x2"), essential = mapOf("2x1" to "The group name and who you are in it", "2x2" to "The group name, who you are in it and unread messages")),
        TileInfo("tasks.mine", "My tasks", "Nothing to do right now", listOf("2x1", "2x2", "4x2"), source = true, essential = mapOf("2x1" to "How many tasks are open for you and the first one", "2x2" to "Up to four open tasks for you", "4x2" to "Up to four open tasks for you, with due times")),
        TileInfo("calendar", "Upcoming events", "No events coming up", listOf("2x1", "2x2", "4x2"), listOf(TileSetting("days", "Look ahead", "choice", "14", listOf("7" to "A week", "14" to "Two weeks", "30" to "A month"))), source = true, essential = mapOf("2x1" to "The next event and when it starts", "2x2" to "The next three events with their days and times", "4x2" to "The next five events with their days and times")),
        TileInfo("countdown", "Countdown", "No events to count down to", listOf("2x1", "2x2", "4x2"), listOf(TileSetting("unit", "Count in", "choice", "days", listOf("days" to "Days", "sleeps" to "Sleeps"))), source = true, essential = mapOf("2x1" to "Days until the next event", "2x2" to "Days until each of the next three events", "4x2" to "Days until each of the next five events")),
        TileInfo("next_meeting", "Next family meeting", "No family meeting planned", listOf("2x1", "2x2"), source = true, essential = mapOf("2x1" to "When the next family meeting is", "2x2" to "When the next family meeting is, who chairs it and its agenda items")),
        TileInfo("chores", "My chores", "No chores to do right now", listOf("2x1", "2x2", "4x2"), source = true, essential = mapOf("2x1" to "How many chores are open for you and the first one", "2x2" to "Up to four open chores for you, with their stars", "4x2" to "Up to four open chores for you, with their stars")),
        TileInfo("rewards", "My stars", "No stars yet", listOf("2x1", "2x2"), source = true, essential = mapOf("2x1" to "How many stars you have", "2x2" to "How many stars you have and the latest change")),
        TileInfo("meals", "Meals today", "Nothing planned for today", listOf("2x1", "2x2"), essential = mapOf("2x1" to "The first meal planned for today", "2x2" to "Today's meals by slot")),
        TileInfo("routines", "My routines", "No routines for you", listOf("2x1", "2x2"), source = true, essential = mapOf("2x1" to "The first routine that is yours", "2x2" to "Up to four routines that are yours, with when they start")),
        TileInfo("checklists", "Checklists", "No open checklists", listOf("2x1", "2x2"), source = true, essential = mapOf("2x1" to "How many checklist lines are still open", "2x2" to "Each open checklist with its open lines")),
        TileInfo("shopping", "Shopping list", "Nothing to buy", listOf("2x2", "4x2"), listOf(TileSetting("list", "Checklist", "string", "")), essential = mapOf("2x2" to "The first open lines of the shopping checklist", "4x2" to "The first open lines, in two columns")),
        TileInfo("maintenance", "Maintenance due", "Nothing due", listOf("2x1", "2x2"), source = true, essential = mapOf("2x1" to "The most urgent job", "2x2" to "Up to four jobs, overdue first")),
        TileInfo("family_members", "Family members", "No one to show", listOf("2x1", "2x2", "4x2"), source = true, essential = mapOf("2x1" to "The people in the group, as small badges", "2x2" to "Each person with their name", "4x2" to "Each person with their name, in rows")),
        TileInfo("wake_up_clock", "Wake Up Clock", "No wake-up schedule", listOf("2x1", "2x2"), essential = mapOf("2x1" to "What the clock says now, in words and a shape", "2x2" to "The clock for each schedule you can see")),
        TileInfo("picture_frame", "Picture frame", "No pictures to show", listOf("2x2", "4x2", "4x4"), listOf(TileSetting("seconds", "Show each picture for", "choice", "15", listOf("8" to "8 seconds", "15" to "15 seconds", "30" to "30 seconds", "60" to "A minute")), TileSetting("fit", "Fit", "choice", "cover", listOf("cover" to "Fill the tile", "contain" to "Show the whole picture")), TileSetting("order", "Order", "choice", "sequential", listOf("sequential" to "In order", "shuffle" to "Shuffled"))), essential = mapOf("2x2" to "One picture from the albums this screen may show", "4x2" to "One picture, filling the tile", "4x4" to "One picture, filling the tile")),
        TileInfo("server.health", "This server", "The server's state is not available right now", listOf("2x1", "2x2"), essential = mapOf("2x1" to "Whether the server is fine or something needs attention", "2x2" to "Whether the server is fine or how many things need attention, and when the newest backup was made")),
        TileInfo("search", "Search", "Search everything you can open", listOf("2x1", "2x2", "4x2"), essential = mapOf("2x1" to "A search box", "2x2" to "A search box and your latest searches", "4x2" to "A search box and your latest searches")),
        TileInfo("board", "Bulletin Board", "No notices right now", listOf("2x2", "4x2"), listOf(TileSetting("board", "Board", "string", "")), source = true, essential = mapOf("2x2" to "The most important notice", "4x2" to "The most important two notices")),
        TileInfo("feed", "Family Feed", "No posts yet", listOf("2x2", "4x2"), source = true, essential = mapOf("2x2" to "The newest post and who wrote it", "4x2" to "The newest two posts")),
        TileInfo("note", "Note", "Tap to write a note", listOf("2x1", "2x2", "4x2"), listOf(TileSetting("text", "Note text", "string", ""), TileSetting("notice", "Board note", "string", "")), essential = mapOf("2x1" to "The first line of the note", "2x2" to "The note, up to the tile's height", "4x2" to "The whole note, wrapped"))
    )

    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }
}

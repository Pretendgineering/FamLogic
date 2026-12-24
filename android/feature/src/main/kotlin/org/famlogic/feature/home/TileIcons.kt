package org.famlogic.feature.home

/** The icon each tile shows in its header: the one its place uses in the navigation, so a tile and what it opens look related. */
internal object TileIcons {
    private val paths = mapOf(
        "calendar" to "M3 5h18v16H3zM3 10h18M8 3v4M16 3v4",
        "meals" to "M7 3v8M5 3v5a2 2 0 0 0 4 0V3M7 11v10M17 3c-2 2-3 5-3 8h3v10M17 3v8",
        "maintenance" to "M14.7 6.3a4 4 0 0 0-5 5L3 18l3 3 6.7-6.7a4 4 0 0 0 5-5l-2.4 2.4-2.6-.6-.6-2.6 2.6-2.2z",
        "feed" to "M4 5h16v11H9l-5 4V5z",
        "board" to "M5 4h14v16H5zM8 9h8M8 13h5",
        "chores" to "M6 4h10a2 2 0 0 1 2 2v12a2 2 0 0 0 2 2H8a2 2 0 0 1-2-2V4zM9 9h6M9 13h6",
        "rewards" to "M12 3l2.6 5.5 6 .8-4.4 4.2 1.1 6L12 16.5 6.7 19.5l1.1-6L3.4 9.3l6-.8L12 3z",
        "countdown" to "M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 8v5l3 2M9 2h6",
        "next_meeting" to "M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5",
        "routines" to "M4 12a8 8 0 0 1 14-5l2-2v6h-6l2.3-2.3A5 5 0 1 0 17 14",
        "checklists" to "M9 6h11M9 12h11M9 18h11M3.5 6l1 1 2-2M3.5 12l1 1 2-2M3.5 18l1 1 2-2",
        "shopping" to "M3 4h2l2.5 11h10L20 7H6M9 20h.01M17 20h.01",
        "family_members" to "M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5",
        "wake_up_clock" to "M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 8v5l3 2M4 5l3-2M20 5l-3-2",
        "folder" to "M3 7a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7z",
        "map" to "M12 21s7-6 7-11a7 7 0 0 0-14 0c0 5 7 11 7 11zM12 12a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z",
        "locations" to "M12 21s7-6 7-11a7 7 0 0 0-14 0c0 5 7 11 7 11zM12 12a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z",
        "today" to "M5 5h14v15H5zM5 10h14M9 3v4M15 3v4",
        "tasks.mine" to "M5 13l4 4L19 7",
    )
    private const val GRID = "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z"
    fun path(id: String): String = paths[id] ?: GRID
}

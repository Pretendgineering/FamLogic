package org.famlogic.core.home

import org.famlogic.core.design.Tokens

/** Which kind of screen Home is drawn for. The same three as the server and the web client. */
enum class Surface(val id: String) {
    Phone("phone"),
    Tablet("tablet"),
    Desktop("desktop");

    /** Columns and rows per page of the Home grid on this surface. */
    val columns: Int get() = when (this) { Phone -> 4; Tablet -> 6; Desktop -> 8 }
    val pageRows: Int get() = when (this) { Phone -> 6; Tablet -> 5; Desktop -> 4 }

    companion object {
        /** Same breakpoints as the design tokens: narrow below 600 dp, medium to 959, wide from 960. */
        fun forWidthDp(widthDp: Int): Surface = when {
            widthDp < Tokens.MEDIUM_BREAKPOINT -> Phone
            widthDp < Tokens.WIDE_BREAKPOINT -> Tablet
            else -> Desktop
        }
    }
}

/** One tile on the Home grid. Columns and rows count from zero. */
/** [settings] are this tile's own settings (as the catalog declares them); kept as they are so a client never drops what another set. */
data class TileItem(val id: String, val tile: String, val w: Int, val h: Int, val col: Int, val row: Int, val settings: Map<String, Any> = emptyMap())

data class HomeGrid(val columns: Int, val pageRows: Int, val items: List<TileItem>) {
    /** Pages that hold a tile (at least one). */
    val pages: Int get() = items.fold(1) { m, i -> maxOf(m, (i.row + i.h - 1) / pageRows + 1) }

    companion object {
        /**
         * The Home a person sees before saving one: a clock and this group, side by side.
         * A starting point only, so an intentionally blank saved Home is never mistaken for it.
         */
        fun starting(surface: Surface) = HomeGrid(
            surface.columns, surface.pageRows,
            listOf(TileItem("clock-1", "clock", 2, 1, 0, 0), TileItem("group-1", "group.summary", 2, 1, 2, 0)),
        )
    }
}

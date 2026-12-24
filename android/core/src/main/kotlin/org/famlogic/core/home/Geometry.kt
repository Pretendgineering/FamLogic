package org.famlogic.core.home

import org.famlogic.core.design.Tokens

/** Which kind of screen Home is drawn for. The same three as the server and the web client. */
enum class Surface(val id: String) {
    Phone("phone"),
    Tablet("tablet"),
    Desktop("desktop");

    /** Columns and rows per page of a new Home on this surface. A starter's tiles are two columns wide, so a phone shows one tile per row and a tablet two across. A saved Home keeps the grid it was saved with. */
    val columns: Int get() = when (this) { Phone -> 2; Tablet -> 4; Desktop -> 4 }
    val pageRows: Int get() = when (this) { Phone -> 8; Tablet -> 6; Desktop -> 6 }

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

data class HomeGrid(val columns: Int, val pageRows: Int, val items: List<TileItem>, val pageNames: List<String> = emptyList(), val pageRules: PageRules? = null) {
    /** A page's own name, or "Page N" when it has none. */
    fun pageLabel(page: Int): String = pageNames.getOrNull(page)?.trim().orEmpty().ifEmpty { "Page ${page + 1}" }

    /** This Home with one page renamed; a blank name makes it unnamed again. Pages past the limit stay unnamed. */
    fun withPageName(page: Int, name: String): HomeGrid {
        if (page < 0 || page >= MAX_PAGE_NAMES) return this
        val next = pageNames.toMutableList()
        while (next.size <= page) next += ""
        next[page] = name.trim().codePoints().limit(MAX_PAGE_NAME.toLong()).toArray().let { String(it, 0, it.size) }
        while (next.isNotEmpty() && next.last().isEmpty()) next.removeAt(next.size - 1)
        return copy(pageNames = next)
    }

    /** Pages that hold a tile (at least one). */
    val pages: Int get() = items.fold(1) { m, i -> maxOf(m, (i.row + i.h - 1) / pageRows + 1) }

    companion object {
        const val MAX_PAGE_NAME = 40
        const val MAX_PAGE_NAMES = 20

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

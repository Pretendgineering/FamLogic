package org.famlogic.core.home

import org.junit.Assert.assertEquals
import org.junit.Test

class GeometryTest {
    @Test fun surfacesFollowTheDesignBreakpoints() {
        assertEquals(Surface.Phone, Surface.forWidthDp(599))
        assertEquals(Surface.Tablet, Surface.forWidthDp(600))
        assertEquals(Surface.Tablet, Surface.forWidthDp(959))
        assertEquals(Surface.Desktop, Surface.forWidthDp(960))
    }

    @Test fun gridSizesMatchTheWebClient() {
        assertEquals(4 to 6, Surface.Phone.columns to Surface.Phone.pageRows)
        assertEquals(6 to 5, Surface.Tablet.columns to Surface.Tablet.pageRows)
        assertEquals(8 to 4, Surface.Desktop.columns to Surface.Desktop.pageRows)
    }

    @Test fun pagesCountTilesPastTheFirstPage() {
        val g = HomeGrid(4, 6, listOf(TileItem("a", "clock", 1, 1, 0, 0), TileItem("b", "clock", 1, 1, 0, 6)))
        assertEquals(2, g.pages)
        assertEquals(1, HomeGrid(4, 6, emptyList()).pages)
    }

    @Test fun everyTileInTheCatalogHasWordsForWhenItIsEmpty() {
        for (t in TileCatalog.tiles) assert(t.label.isNotBlank() && t.empty.isNotBlank())
    }

    @Test fun `a page reads Page N until it is named, and a blank name unnames it`() {
        val g = HomeGrid(4, 4, emptyList())
        assertEquals("Page 2", g.pageLabel(1))
        val named = g.withPageName(1, "  Evenings ")
        assertEquals(listOf("", "Evenings"), named.pageNames)
        assertEquals("Evenings", named.pageLabel(1))
        assertEquals("Page 1", named.pageLabel(0))
        assertEquals(emptyList<String>(), named.withPageName(1, " ").pageNames)
        assertEquals("a".repeat(HomeGrid.MAX_PAGE_NAME), g.withPageName(0, "a".repeat(60)).pageNames.single())
        assertEquals(g, g.withPageName(HomeGrid.MAX_PAGE_NAMES, "x"))
    }
}
